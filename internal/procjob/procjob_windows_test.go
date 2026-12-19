//go:build windows

package procjob

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const stillActive = 259

// processAlive reports whether pid is still running.
func processAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}

// TestChildrenDieWithParent is the whole point of this package: a process that
// attached the job spawns a long-lived grandchild, then dies WITHOUT waiting for
// it (os.Exit — the same thing taskkill /F or a crash does). The kernel must take
// the grandchild down with it. If this test ever fails, ARTEX can once again leave
// 3 GB powershell orphans behind.
func TestChildrenDieWithParent(t *testing.T) {
	if os.Getenv("PROCJOB_CHILD") == "1" {
		childMode()
		return
	}

	var out bytes.Buffer
	cmd := exec.Command(os.Args[0], "-test.run=TestChildrenDieWithParent")
	cmd.Env = append(os.Environ(), "PROCJOB_CHILD=1")
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("child exited with %v; output:\n%s", err, out.String())
		}
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("child hung; output so far:\n%s", out.String())
	}

	txt := out.String()
	if strings.Contains(txt, "ATTACH_ERR=") {
		line := txt[strings.Index(txt, "ATTACH_ERR="):]
		if i := strings.IndexByte(line, '\n'); i > 0 {
			line = line[:i]
		}
		// 已经在别的 job 里且不允许嵌套时，attach 失败是环境问题，不是逻辑错。
		t.Skipf("attach unavailable in this environment: %s", line)
	}
	i := strings.Index(txt, "GRANDCHILD=")
	if i < 0 {
		t.Fatalf("child did not report a grandchild pid; output:\n%s", txt)
	}
	rest := txt[i+len("GRANDCHILD="):]
	if j := strings.IndexByte(rest, '\n'); j >= 0 {
		rest = rest[:j]
	}
	pid, err := strconv.Atoi(strings.TrimSpace(rest))
	if err != nil {
		t.Fatalf("bad pid %q: %v", rest, err)
	}
	t.Logf("grandchild pid=%d, parent already exited", pid)

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			t.Logf("grandchild %d was killed by the job (as designed)", pid)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	// 收尸，避免测试把孤儿留在机器上。
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
	t.Fatalf("grandchild %d survived its parent — kill-on-close job is not working", pid)
}

// childMode runs inside the spawned copy: attach, start a 60s powershell, report
// its pid, then exit immediately without waiting for it.
func childMode() {
	msg, err := Attach()
	if err != nil {
		fmt.Println("ATTACH_ERR=" + err.Error())
		os.Exit(0)
	}
	_ = msg
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "Start-Sleep -Seconds 60")
	if err := c.Start(); err != nil {
		fmt.Println("SPAWN_ERR=" + err.Error())
		os.Exit(0)
	}
	fmt.Printf("GRANDCHILD=%d\n", c.Process.Pid)
	os.Exit(0) // 不等它 —— 模拟 ARTEX 被强杀/崩溃
}

func TestAttachIdempotent(t *testing.T) {
	first, err := Attach()
	if err != nil {
		t.Skipf("attach unavailable here: %v", err)
	}
	second, err := Attach()
	if err != nil {
		t.Fatalf("second Attach: %v", err)
	}
	if first != second {
		t.Fatalf("status changed on repeat attach:\n%s\n%s", first, second)
	}
	if !Enabled() {
		t.Fatal("Enabled() must be true after a successful Attach")
	}
	t.Logf("status: %s", second)
}