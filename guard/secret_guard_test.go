package guard

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/jaykwok/artex/pathguard"
)

// 集成验证：Guard 的 preToolUse 必须真的挡住"agent 读平台密钥"。
//
// 这是移植 pathguard 之后最关键的一条安全检查——单测只证明 pathguard 包本身能判，
// 这里证明它确实挂在工具调用链路上（Guard.preToolUse → checkPlatformSecrets）。
func TestGuardBlocksPlatformSecrets(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "data", "sessions", "conv-1")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "jwt.key"), []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "evidence.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	pathguard.SetBaseDir(base)
	t.Cleanup(func() { pathguard.SetBaseDir("") })

	g := New() // 无 interceptor：证明拦截来自 pathguard，而不是用户规则
	call := func(tool string, in map[string]any) bool {
		t.Helper()
		raw, _ := json.Marshal(in)
		verdict := g.PreToolUse(context.Background(), tool, raw)
		return verdict.Action == "deny"
	}

	// 1) 读平台密钥：必须被拦
	if !call("Read", map[string]any{"file_path": filepath.Join(base, "jwt.key")}) {
		t.Fatal("Read jwt.key 应被 Guard 拦下")
	}
	// 2) 读 MITM CA 私钥目录：必须被拦
	if !call("Grep", map[string]any{"path": filepath.Join(base, "data", "traffic", "_ca")}) {
		t.Fatal("Grep CA 目录应被 Guard 拦下")
	}
	// 3) 命令串里 cat 密钥：必须被拦
	if !call("Bash", map[string]any{"command": "cat " + filepath.Join(base, "jwt.key")}) {
		t.Fatal("Bash cat jwt.key 应被 Guard 拦下")
	}
	// 4) 正常工作区文件：必须放行（不能误伤渗透流程）
	if call("Read", map[string]any{"file_path": filepath.Join(work, "evidence.txt")}) {
		t.Fatal("读工作区普通文件不应被拦")
	}
	// 5) 普通侦察命令：必须放行
	if call("Bash", map[string]any{"command": "nmap -sV 127.0.0.1"}) {
		t.Fatal("普通侦察命令不应被拦")
	}

	// 审计日志里要留下 block 记录，便于事后追溯。
	var blockedSeen bool
	for _, e := range g.Audit() {
		if e.Action == "block" {
			blockedSeen = true
			break
		}
	}
	if !blockedSeen {
		t.Error("审计日志里应有 block 记录")
	}
}
