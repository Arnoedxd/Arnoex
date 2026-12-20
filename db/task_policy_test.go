package db

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskPolicySnapshotPinnedAtCreation(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "task-policy.sqlite"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	standard, err := d.CreateTaskWithOptions("standard policy", "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatalf("create standard task: %v", err)
	}
	lab, err := d.CreateTaskWithOptions("lab policy", "goal", TaskCreateOptions{Mode: "unrestricted"})
	if err != nil {
		t.Fatalf("create lab task: %v", err)
	}
	snap, err := d.GetTaskPolicySnapshot(standard.ID)
	if err != nil || snap == nil {
		t.Fatalf("standard snapshot=%+v err=%v", snap, err)
	}
	if snap.PolicyVersion != TaskModePolicyVersion || snap.Mode != TaskModePentest || snap.IntranetContent || snap.TunnelLateralDomain || !snap.ExternalWebAttack || snap.PersistentSession {
		t.Fatalf("standard snapshot = %+v", snap)
	}
	labSnap, err := d.GetTaskPolicySnapshot(lab.ID)
	if err != nil || labSnap == nil {
		t.Fatalf("lab snapshot=%+v err=%v", labSnap, err)
	}
	if !labSnap.IntranetContent || !labSnap.PersistentSession || !labSnap.TunnelLateralDomain {
		t.Fatalf("lab snapshot = %+v", labSnap)
	}
	if _, err := d.Exec(`UPDATE task_policy_snapshots SET mode='shell' WHERE task_id=$1`, standard.ID); err == nil || !strings.Contains(strings.ToLower(err.Error()), "immutable") {
		t.Fatalf("snapshot update should be rejected, got err=%v", err)
	}
	// Context-aware read used by trace APIs returns the same pinned document.
	ctxSnap, err := d.GetTaskPolicySnapshot(standard.ID)
	if err != nil || ctxSnap == nil || ctxSnap.Mode != TaskModePentest {
		t.Fatalf("ctx get snapshot=%+v err=%v", ctxSnap, err)
	}
	// Simulate a legacy task row without a snapshot and verify migration backfill.
	if _, err := d.Exec(`DELETE FROM task_policy_snapshots WHERE task_id=$1`, lab.ID); err != nil {
		t.Fatalf("delete snapshot for backfill test: %v", err)
	}
	n, err := d.BackfillTaskPolicySnapshots(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("backfill n=%d err=%v", n, err)
	}
	restored, err := d.GetTaskPolicySnapshot(lab.ID)
	if err != nil || restored == nil || restored.Mode != TaskModeShell || !restored.IntranetContent {
		t.Fatalf("backfilled snapshot=%+v err=%v", restored, err)
	}
	if n2, err := d.BackfillTaskPolicySnapshots(context.Background()); err != nil || n2 != 0 {
		t.Fatalf("second backfill n=%d err=%v", n2, err)
	}
}
