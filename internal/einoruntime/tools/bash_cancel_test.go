//go:build !windows

package tools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestBashForegroundCancelKillsProcessGroup(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	bash := NewBashTool(Config{WorkingDir: dir, OutputDir: filepath.Join(dir, "out")})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	args, _ := json.Marshal(map[string]any{"command": "sleep 30 & echo $! > child.pid; wait"})
	done := make(chan error, 1)
	go func() {
		_, err := bash.InvokableRun(ctx, string(args))
		done <- err
	}()

	pidFile := filepath.Join(dir, "child.pid")
	var pid int
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidFile); err == nil {
			if n, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil && n > 0 {
				pid = n
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("child pid was not written")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("foreground Bash did not return after cancel")
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child pid %d survived foreground cancel", pid)
}

func TestBashBackgroundKillKillsProcessGroup(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	tm := NewTaskManager(context.Background(), filepath.Join(dir, "out"), 0)
	defer tm.Close()
	bash := NewBashTool(Config{WorkingDir: dir, OutputDir: filepath.Join(dir, "out"), Tasks: tm})
	args, _ := json.Marshal(map[string]any{
		"command":           "sleep 30 & echo $! > child.pid; wait",
		"run_in_background": true,
	})
	out, err := bash.InvokableRun(context.Background(), string(args))
	if err != nil || !strings.Contains(out, "Started background task") {
		t.Fatalf("background start failed: out=%q err=%v", out, err)
	}
	tasks := tm.List()
	if len(tasks) != 1 {
		t.Fatalf("expected one background task, got %d", len(tasks))
	}
	pidFile := filepath.Join(dir, "child.pid")
	var pid int
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidFile); err == nil {
			if n, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil && n > 0 {
				pid = n
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("background child pid was not written")
	}
	if !tm.Kill(tasks[0].ID) {
		t.Fatal("TaskManager.Kill returned false")
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child pid %d survived background kill", pid)
}
