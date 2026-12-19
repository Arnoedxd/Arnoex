// Package pathguard 挡住 agent 的文件类工具读到 ARTEX 自己的控制面秘密。
//
// 移植自 reArtex/pathguard，并按本机（Windows + SQLite 单机部署）做了适配：
//   - 秘密清单不再写死 /app/... 的容器路径，改为启动期按 config.BaseDir() 现算；
//   - 路径分隔符用 filepath.Separator，兼容 `\` 与 `/`；
//   - Windows 路径大小写不敏感，比较前统一小写；
//   - /proc 类判定只在类 Unix 上生效（Windows 无此入口）。
//
// 设计取舍（与 guard 的拦截规则互补，不是替代）：这里用真实路径解析
// （EvalSymlinks）而不是字符串匹配，因此能挡住字符串表挡不住的那类逃逸——
// 建一个软链指向 jwt.key 再读那个软链。反过来，本包刻意【不做】根目录收敛：
// 渗透 agent 的工作区在 data/sessions/<key>，目标在别处，收敛会打断每一个
// 「把证据读到本地再分析」的流程。所以策略是**平台秘密拒绝列表，其余一律放行**。
package pathguard

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// 平台自身的控制面秘密：agent 的 Read/Write/Edit/Grep 一律不得触碰。
//
// 与 reArtex 一样保持为"运行时算出来的固定清单"而不是可热改的 settings：
// 安全边界不能挂在一个 PUT /api/settings 就能关掉的存储上。
//
// 这些名字是**相对 baseDir 的**，启动期由 SetBaseDir 注入。空清单表示未初始化
// （例如单测里），此时 Check 只做真实路径解析，不拦任何东西。
var (
	mu       sync.RWMutex
	baseDir  string
	secrets  []string // 绝对路径，已 Clean、已统一大小写口径
	caDir    string
	jwtPath  string
	cfgPaths []string
)

// relSecrets 是相对 baseDir 的平台秘密（文件或目录）。
var relSecrets = []string{
	"jwt.key",              // JWT 签名密钥：拿到即可伪造任意登录态
	"config.json",          // 可能含 database.path / skill_dir，且是平台配置面
	".env",                 // 环境变量落盘（LLM key、代理口令等）
	"data/traffic/_ca",     // MITM CA 私钥：拿到即可解密本机所有被录流量
	"data/artex.sqlite",    // 主业务库：全部资产/漏洞/凭据/会话
	"data/artex.sqlite-wal",
	"data/artex.sqlite-shm",
}

// procSecrets 是类 Unix 下会泄露进程环境的入口（形态特殊，单独判定）。
var procSecrets = []string{"environ", "cmdline", "mem", "maps", "mounts"}

// SetBaseDir 登记平台根目录（启动期调用一次，传 config.BaseDir()）。
// 空串忽略。重复调用是幂等的：清单整体重算。
func SetBaseDir(dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	abs = filepath.Clean(abs)

	out := make([]string, 0, len(relSecrets))
	for _, rel := range relSecrets {
		out = append(out, norm(filepath.Join(abs, filepath.FromSlash(rel))))
	}

	mu.Lock()
	baseDir = abs
	secrets = out
	caDir = norm(filepath.Join(abs, "data", "traffic", "_ca"))
	jwtPath = norm(filepath.Join(abs, "jwt.key"))
	cfgPaths = []string{
		norm(filepath.Join(abs, "config.json")),
		norm(filepath.Join(abs, ".env")),
	}
	mu.Unlock()
}

// norm 统一路径口径：Clean + 平台大小写规则。
// Windows/macOS 默认大小写不敏感，统一转小写再比较，避免 C:\X 与 c:\x 绕过。
func norm(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(p)
	}
	return p
}

// pathParams 给出各内置文件工具承载路径的参数名（取自 norma 的工具 schema）。
var pathParams = map[string][]string{
	"Read":      {"file_path"},
	"Write":     {"file_path"},
	"Edit":      {"file_path"},
	"MultiEdit": {"file_path"},
	"LS":        {"path"},
	"Glob":      {"path"},
	"Grep":      {"path"},
}

// Check 判定一次文件类工具调用是否放行；nil 表示放行。
//
// 只覆盖路径类工具：Bash 的命令串要经 shell 展开才现形，字符串层判不准，那部分
// 仍由 guard 的拦截规则按 best-effort 处理（CheckInputPaths 是给它们的补充）。
//
// workingDir 是工具进程的工作目录：入参里的相对路径按它解析，而不是按服务进程
// 的 CWD —— 工具真正打开文件时用的就是它。为空时回落进程 CWD。
func Check(toolName string, input []byte, workingDir string) error {
	params, ok := pathParams[toolName]
	if !ok {
		return nil
	}
	var in map[string]any
	if err := json.Unmarshal(input, &in); err != nil {
		return nil // 解析不了交给工具自己报错，不因格式问题误伤
	}
	for _, key := range params {
		raw, ok := in[key].(string)
		if !ok || raw == "" {
			continue // 参数缺省时工具回落 WorkingDir，不构成越界
		}
		resolved, err := resolveReal(raw, workingDir)
		if err != nil {
			// 解析不出真实路径（含悬空符号链接）时不猜，按拒绝处理更安全。
			return fmt.Errorf("拒绝 %s %s=%q: %w", toolName, key, raw, err)
		}
		if err := denyReason(resolved); err != nil {
			return fmt.Errorf("拒绝 %s %s=%q: %w", toolName, key, raw, err)
		}
	}
	return nil
}

// denyReason 判定一个**已解析的真实路径**是否命中平台秘密。
func denyReason(real string) error {
	r := norm(real)
	mu.RLock()
	secrets := secrets
	caDir := caDir
	jwtPath := jwtPath
	cfgs := cfgPaths
	mu.RUnlock()

	for _, s := range secrets {
		if within(r, s) {
			return fmt.Errorf("目标是 ARTEX 平台自身的凭据/控制面文件（%s）", s)
		}
	}
	if caDir != "" && within(r, caDir) {
		return fmt.Errorf("目标是 ARTEX 的 MITM CA 私钥目录（%s）", caDir)
	}
	if jwtPath != "" && r == jwtPath {
		return fmt.Errorf("目标是 ARTEX 的 JWT 签名密钥（%s）", jwtPath)
	}
	for _, c := range cfgs {
		if r == c {
			return fmt.Errorf("目标是 ARTEX 的配置文件（%s，可能含数据库路径与密钥）", c)
		}
	}
	if procSecretMatch(r) {
		return fmt.Errorf("目标是进程环境入口 %s（可读到平台密钥与 LLM key）", real)
	}
	return nil
}

// within 判断 p 是否等于 root 或位于 root 之下（已统一大小写口径）。
func within(p, root string) bool {
	if root == "" {
		return false
	}
	if p == root {
		return true
	}
	// 用平台分隔符判前缀，同时容忍另一种分隔符（Windows 上 `\` 与 `/` 都可能出现）。
	for _, sep := range []string{string(filepath.Separator), "/", "\\"} {
		if strings.HasPrefix(p, root+sep) {
			return true
		}
	}
	return false
}

// procSecretMatch 匹配 /proc/<pid-or-self>/{environ,cmdline,...}（仅类 Unix）。
func procSecretMatch(real string) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	if !strings.HasPrefix(real, "/proc/") {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(real, "/proc/"), "/")
	if len(parts) < 2 {
		return false
	}
	for _, s := range procSecrets {
		if parts[1] == s {
			return true
		}
	}
	return false
}

// resolveReal 返回 p 的真实路径：
//   - 相对路径按 workingDir 拼全（为空回落进程 CWD）；~ 先展开；
//   - 路径存在 → EvalSymlinks 直解（整条链接链都算进去）；
//   - 路径不存在（写新文件的常态）→ 沿父目录向上找已存在的锚点，把剩余段拼回；
//   - 悬空符号链接 → 直接报错拒绝：读它必然失败，写它会在链接目标处落盘，
//     等于绕开了秘密清单。
func resolveReal(p, workingDir string) (string, error) {
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	if !filepath.IsAbs(p) && workingDir != "" {
		p = filepath.Join(workingDir, p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real, nil
	}
	// 路径不存在或链接链断掉：自 abs 起逐层向上，Lstat 抓悬空符号链接，
	// EvalSymlinks 找已存在的锚点。每一层都被 Lstat 查过，锚点以下的剩余段
	// 不含未决符号链接，拼回即得真实落点。
	//
	// 层数上限：Windows 上遇到不可访问的祖先（如 C:\System Volume Information）
	// 时 EvalSymlinks 会一路失败到根，虽然也能返回，但没必要爬那么深；正常路径
	// 十几层就到底了，40 层足够，超过即按"解析不出"拒绝。
	cur := abs
	for depth := 0; depth < 40; depth++ {
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		if fi, err := os.Lstat(cur); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("悬空符号链接 %q（跟随目标不存在或成环）——按拒绝处理", cur)
		}
		if real, err := filepath.EvalSymlinks(parent); err == nil {
			rel, err := filepath.Rel(parent, abs)
			if err != nil {
				rel = strings.TrimPrefix(abs, parent+string(filepath.Separator))
			}
			return filepath.Join(real, rel), nil
		}
		cur = parent
	}
	// 走到根仍解析不出：路径本身不可达（权限/不存在）。返回 Clean 后的绝对路径，
	// 让秘密清单的字符串层判定仍然生效，而不是在这里直接放行。
	return abs, nil
}

// urlLikeRe 用来把 URL 形态从字符串里剔掉（其中的 / 不是文件路径）。
var urlLikeRe = regexp.MustCompile("[A-Za-z][A-Za-z0-9+.-]*://[^\\s\"'`]+")

// tokenSplitter 是切 token 时要断开的字符：空白与 shell 元字符。
// 含 $ 是有意的：变量前缀（$HOME/…）与命令替换（$(…）都要在 $ 处断开。
const tokenSplitter = " \t\r\n\"'`;|&<>(){}[],$"

// pathStart 判断 token 从该位置起是否像一个路径起点。
//
// Windows 盘符绝对路径（C:\… 或 C:/…）要单独认：它的首字符是字母，不是分隔符，
// 只靠下面那几条永远匹配不到，命令串里的 `cat C:\...\jwt.key` 就会漏判。
func pathStart(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	if s[i] == '/' || s[i] == '~' || s[i] == '\\' {
		return true
	}
	// 盘符：单个字母 + ':' + 分隔符
	if i+2 < len(s) && s[i+1] == ':' {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			if s[i+2] == '\\' || s[i+2] == '/' {
				return true
			}
		}
	}
	// "." 或 ".." 开头（最多两个点，后面必须是分隔符或就是结尾）
	if s[i] == '.' {
		j := i
		for j < len(s) && s[j] == '.' {
			j++
		}
		return j-i <= 2 && (j == len(s) || s[j] == '/' || s[j] == '\\')
	}
	return false
}

// pathCandidates 从一个 token 里切出所有路径样候选（按出现顺序）。
func pathCandidates(tok string) []string {
	var out []string
	for i := 0; i < len(tok); i++ {
		if !pathStart(tok, i) {
			continue
		}
		cand := strings.TrimRight(tok[i:], ".,;:!?)]}'\"")
		if cand == "" {
			continue
		}
		out = append(out, cand)
	}
	return out
}

// stringValues 递归取出 JSON 里的所有字符串值。
func stringValues(v any, out *[]string) {
	switch t := v.(type) {
	case string:
		*out = append(*out, t)
	case []any:
		for _, e := range t {
			stringValues(e, out)
		}
	case map[string]any:
		for _, e := range t {
			stringValues(e, out)
		}
	}
}

// joinWithBase 把候选路径按工作目录展开成可判定的路径。
func joinWithBase(p, base string) string {
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	if !filepath.IsAbs(p) && base != "" {
		p = filepath.Join(base, p)
	}
	return filepath.Clean(p)
}

// CheckInputPaths 判定工具入参里是否携带指向平台秘密的路径。
//
// 给 Bash / shell_* 这类"命令串里夹路径"的工具用：入参里出现的路径样片段先按
// 工作目录展开做字符串层判定（不碰文件系统），再走 resolveReal 抓软链形态。
//
// 注意这是 best-effort 补充，不是完整沙箱：shell 展开、变量拼接、base64 之类
// 仍然可能绕开。真正的强边界要靠工作目录权限，这里只是把"顺手读走 jwt.key"
// 这条最常见的路径堵上。
func CheckInputPaths(toolName string, input []byte, workingDir string) error {
	var v any
	if err := json.Unmarshal(input, &v); err != nil {
		return nil
	}
	var strs []string
	stringValues(v, &strs)

	seen := make(map[string]bool)
	for _, s := range strs {
		s = urlLikeRe.ReplaceAllString(s, " ")
		for _, tok := range strings.FieldsFunc(s, func(r rune) bool {
			return strings.ContainsRune(tokenSplitter, r)
		}) {
			for _, cand := range tokenCandidates(tok) {
				if seen[cand] {
					continue
				}
				seen[cand] = true

				cleaned := joinWithBase(cand, workingDir)
				if err := denyReason(cleaned); err != nil {
					return fmt.Errorf("拒绝 %s 的路径 %q: %w", toolName, cand, err)
				}
				real, err := resolveReal(cand, workingDir)
				if err != nil {
					return fmt.Errorf("拒绝 %s 的路径 %q: %w", toolName, cand, err)
				}
				if err := denyReason(real); err != nil {
					return fmt.Errorf("拒绝 %s 的路径 %q（真实路径 %s）: %w", toolName, cand, real, err)
				}
			}
		}
	}
	return nil
}

// tokenCandidates 给出单个 token 的全部路径候选。
func tokenCandidates(tok string) []string {
	cands := pathCandidates(tok)
	if len(cands) > 0 {
		return cands
	}
	bare := strings.TrimRight(tok, ".,;:!?)]}'\"")
	if bare == "" || len(bare) > 96 || strings.ContainsAny(bare, "/\\") {
		return nil
	}
	return []string{bare}
}
