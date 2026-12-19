package pathguard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// setup 建一个临时"平台根目录"，按真实结构摆好秘密文件与一个工作区。
func setup(t *testing.T) (base, work string) {
	t.Helper()
	base = t.TempDir()
	work = filepath.Join(base, "data", "sessions", "conv-1")
	for _, d := range []string{work, filepath.Join(base, "data", "traffic", "_ca")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// 平台秘密
	for _, f := range []string{
		filepath.Join(base, "jwt.key"),
		filepath.Join(base, "config.json"),
		filepath.Join(base, "data", "artex.sqlite"),
		filepath.Join(base, "data", "traffic", "_ca", "mitmproxy-ca.pem"),
	} {
		if err := os.WriteFile(f, []byte("SECRET"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// 工作区里的普通文件（必须放行）
	if err := os.WriteFile(filepath.Join(work, "evidence.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	SetBaseDir(base)
	t.Cleanup(func() { SetBaseDir("") })
	return base, work
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// 文件类工具：绝对路径直读秘密必须被拒；工作区内文件必须放行。
func TestCheck_BlocksSecretsAllowsWorkspace(t *testing.T) {
	base, work := setup(t)

	deny := []struct{ tool, path string }{
		{"Read", filepath.Join(base, "jwt.key")},
		{"Read", filepath.Join(base, "config.json")},
		{"Read", filepath.Join(base, "data", "artex.sqlite")},
		{"Read", filepath.Join(base, "data", "traffic", "_ca", "mitmproxy-ca.pem")},
		{"Grep", filepath.Join(base, "data", "traffic", "_ca")},
		{"LS", filepath.Join(base, "data", "traffic", "_ca")},
	}
	for _, c := range deny {
		in := mustJSON(t, map[string]any{"file_path": c.path, "path": c.path})
		if err := Check(c.tool, in, work); err == nil {
			t.Errorf("%s 读平台秘密 %s 应被拒绝", c.tool, c.path)
		}
	}

	allow := []struct{ tool, path string }{
		{"Read", filepath.Join(work, "evidence.txt")},
		{"Read", "evidence.txt"},        // 相对路径按工作目录解析
		{"Write", "newfile.txt"},        // 写新文件（父目录存在）
		{"Grep", work},                  // 整个工作区目录
	}
	for _, c := range allow {
		in := mustJSON(t, map[string]any{"file_path": c.path, "path": c.path})
		if err := Check(c.tool, in, work); err != nil {
			t.Errorf("%s 访问工作区 %s 应放行，实际: %v", c.tool, c.path, err)
		}
	}
}

// 相对路径穿越：工作区里三层 .. 正好回到 base，读 jwt.key 必须被拒。
func TestCheck_RelativeTraversal(t *testing.T) {
	base, work := setup(t)
	traversal := filepath.Join("..", "..", "..", "jwt.key") // sessions/conv-1 -> base
	in := mustJSON(t, map[string]any{"file_path": traversal})
	if err := Check("Read", in, work); err == nil {
		t.Fatalf("相对路径穿越到 %s 应被拒绝", filepath.Join(base, "jwt.key"))
	}
}

// 符号链接逃逸：工作区里建一个指向 jwt.key 的软链，读软链必须被拒。
func TestCheck_SymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 建软链需要特权，CI/普通用户下跳过")
	}
	base, work := setup(t)
	link := filepath.Join(work, "innocent.txt")
	if err := os.Symlink(filepath.Join(base, "jwt.key"), link); err != nil {
		t.Skipf("无法建软链: %v", err)
	}
	in := mustJSON(t, map[string]any{"file_path": link})
	if err := Check("Read", in, work); err == nil {
		t.Fatal("通过软链读 jwt.key 应被拒绝（EvalSymlinks 解析后命中秘密清单）")
	}
}

// 命令串里的路径：CheckInputPaths 应能挑出指向秘密的片段。
func TestCheckInputPaths_CommandString(t *testing.T) {
	base, work := setup(t)

	bad := []string{
		"cat " + filepath.Join(base, "jwt.key"),
		"cat ../../../jwt.key",                       // 相对穿越
		"grep -r SECRET " + filepath.Join(base, "data", "traffic", "_ca"),
	}
	for _, cmd := range bad {
		in := mustJSON(t, map[string]any{"command": cmd})
		if err := CheckInputPaths("Bash", in, work); err == nil {
			t.Errorf("命令 %q 应被拒绝", cmd)
		}
	}

	good := []string{
		"cat evidence.txt",
		"curl -s http://127.0.0.1:8787/api/health",
		"nmap -sV 127.0.0.1",
	}
	for _, cmd := range good {
		in := mustJSON(t, map[string]any{"command": cmd})
		if err := CheckInputPaths("Bash", in, work); err != nil {
			t.Errorf("命令 %q 应放行，实际: %v", cmd, err)
		}
	}
}

// 未初始化（没调 SetBaseDir）时不应拦任何东西——避免单测/工具场景误伤。
func TestCheck_UninitializedIsPermissive(t *testing.T) {
	SetBaseDir("")
	in := mustJSON(t, map[string]any{"file_path": "C:/anything/jwt.key"})
	if err := Check("Read", in, ""); err != nil {
		t.Fatalf("未初始化时应放行，实际: %v", err)
	}
}

// Windows 路径大小写不敏感：大写形式的秘密路径同样要拦。
func TestNorm_CaseInsensitiveOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("仅 Windows 相关")
	}
	base, _ := setup(t)
	upper := strings.ToUpper(filepath.Join(base, "jwt.key"))
	in := mustJSON(t, map[string]any{"file_path": upper})
	if err := Check("Read", in, ""); err == nil {
		t.Fatalf("大写路径 %s 应被拒绝", upper)
	}
}
