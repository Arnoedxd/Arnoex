package db

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskModeCannotBeChangedInPlace(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "mode-immutable.sqlite"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	task, err := d.CreateTaskWithOptions("immutable mode", "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if task.Mode != TaskModePentest {
		t.Fatalf("initial mode = %q", task.Mode)
	}
	if _, err := d.Exec(`UPDATE tasks SET mode=$2 WHERE id=$1`, task.ID, TaskModeShell); err == nil || !strings.Contains(strings.ToLower(err.Error()), "immutable") {
		t.Fatalf("mode update should be rejected by trigger, got err=%v", err)
	}
	stored, err := d.GetTask(task.ID)
	if err != nil || stored == nil || stored.Mode != TaskModePentest {
		t.Fatalf("stored after rejected update = %+v err=%v", stored, err)
	}
}
