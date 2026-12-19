package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func TestPrepareTaskWorkspace(t *testing.T) {
	base := t.TempDir()
	dir, err := prepareTaskWorkspace(base, 7, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "tasks", "7", "i3")
	if dir != want {
		t.Fatalf("workspace dir = %q, want %q", dir, want)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("workspace missing: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Fatalf("workspace mode = %o, want 0700", info.Mode().Perm())
	}
	if again, err := prepareTaskWorkspace(base, 7, 3); err != nil || again != dir {
		t.Fatalf("idempotent workspace = %q, %v", again, err)
	}
	for _, tc := range []struct {
		taskID, intentID int64
	}{{0, 1}, {-1, 1}, {7, -1}} {
		if _, err := prepareTaskWorkspace(base, tc.taskID, tc.intentID); err == nil {
			t.Fatalf("invalid ids (%d,%d) should fail", tc.taskID, tc.intentID)
		}
	}
}

func TestPrepareTaskWorkspaceRejectsLinksAndFiles(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "tasks"), []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareTaskWorkspace(base, 1, 1); err == nil {
		t.Fatal("regular file at tasks component should be rejected")
	}

	base2 := t.TempDir()
	evil := t.TempDir()
	if err := os.Symlink(evil, filepath.Join(base2, "tasks")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink unavailable on this Windows account: %v", err)
		}
		t.Fatal(err)
	}
	if _, err := prepareTaskWorkspace(base2, 1, 1); err == nil {
		t.Fatal("symlink workspace component should be rejected")
	}
}

func TestPrepareTaskWorkspaceConcurrent(t *testing.T) {
	base := t.TempDir()
	const n = 32
	var wg sync.WaitGroup
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := prepareTaskWorkspace(base, int64(100+i%2), int64(i%3)); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}
