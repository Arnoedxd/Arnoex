//go:build windows

package tools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func windowsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	_ = windows.CloseHandle(h)
	return true
}

func waitWindowsPIDFile(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(path); err == nil {
			if n, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil && n > 0 {
				return n
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("child pid was not written")
	return 0
}

func TestBashForegroundCancelKillsProcessTreeWindows(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	bash := NewBashTool(Config{WorkingDir: dir, OutputDir: filepath.Join(dir, "out")})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	args, _ := json.Marshal(map[string]any{"command": "ping -n 30 127.0.0.1 >/dev/null & echo $! > child.pid; wait"})
	done := make(chan error, 1)
	go func() {
		_, err := bash.InvokableRun(ctx, string(args))
		done <- err
	}()
	pid := waitWindowsPIDFile(t, filepath.Join(dir, "child.pid"))
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("foreground Bash did not return after cancel")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !windowsProcessAlive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child pid %d survived foreground cancel", pid)
}

func TestBashBackgroundKillKillsProcessTreeWindows(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	tm := NewTaskManager(context.Background(), filepath.Join(dir, "out"), 0)
	defer tm.Close()
	bash := NewBashTool(Config{WorkingDir: dir, OutputDir: filepath.Join(dir, "out"), Tasks: tm})
	args, _ := json.Marshal(map[string]any{
		"command":           "ping -n 30 127.0.0.1 >/dev/null & echo $! > child.pid; wait",
		"run_in_background": true,
	})
	out, err := bash.InvokableRun(context.Background(), string(args))
	if err != nil || !strings.Contains(out, "Started background task") {
		t.Fatalf("background start failed: out=%q err=%v", out, err)
	}
	tasks := tm.List()
	if len(tasks) != 1 {
		t.Fatalf("expected one task, got %d", len(tasks))
	}
	pid := waitWindowsPIDFile(t, filepath.Join(dir, "child.pid"))
	if !tm.Kill(tasks[0].ID) {
		t.Fatal("TaskManager.Kill returned false")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !windowsProcessAlive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child pid %d survived background kill", pid)
}

func TestBashBackgroundCloseKillsProcessTreeWindows(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	tm := NewTaskManager(context.Background(), filepath.Join(dir, "out"), 0)
	bash := NewBashTool(Config{WorkingDir: dir, OutputDir: filepath.Join(dir, "out"), Tasks: tm})
	args, _ := json.Marshal(map[string]any{
		"command":           "ping -n 30 127.0.0.1 >/dev/null & echo $! > child.pid; wait",
		"run_in_background": true,
	})
	out, err := bash.InvokableRun(context.Background(), string(args))
	if err != nil || !strings.Contains(out, "Started background task") {
		t.Fatalf("background start failed: out=%q err=%v", out, err)
	}
	pid := waitWindowsPIDFile(t, filepath.Join(dir, "child.pid"))
	tm.Close()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !windowsProcessAlive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child pid %d survived TaskManager.Close", pid)
}

func TestBashForegroundTimeoutKillsProcessTreeWindows(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	bash := NewBashTool(Config{WorkingDir: dir, OutputDir: filepath.Join(dir, "out")})
	args, _ := json.Marshal(map[string]any{
		"command":    "ping -n 30 127.0.0.1 >/dev/null & echo $! > child.pid; wait",
		"timeout_ms": 500,
	})
	started := time.Now()
	out, err := bash.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("Bash returned error: %v", err)
	}
	if time.Since(started) > 8*time.Second {
		t.Fatalf("Bash timeout path took too long: %s", time.Since(started))
	}
	if !strings.Contains(out, "command timed out") {
		t.Fatalf("expected timeout marker, got: %q", out)
	}
	pid := waitWindowsPIDFile(t, filepath.Join(dir, "child.pid"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !windowsProcessAlive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child pid %d survived foreground timeout", pid)
}
