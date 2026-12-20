package server

import (
	"context"
	"strconv"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func TestRecoverInterruptedTaskWithJournal(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer m.Close()
	task, err := m.CreateTaskWithOptions("recovery task", "goal", db.TaskCreateOptions{})
	if err != nil {
		t.Fatalf("CreateTaskWithOptions: %v", err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	store := task.Store

	mkRunning := func(desc string) int64 {
		id, aerr := store.AddIntent(map[string]any{"description": desc}, 0, nil, "test")
		if aerr != nil {
			t.Fatalf("AddIntent: %v", aerr)
		}
		if ok, cerr := store.ClaimIntent(id, "work#1"); !ok || cerr != nil {
			t.Fatalf("ClaimIntent: ok=%v err=%v", ok, cerr)
		}
		return id
	}

	// A: read-only started, unfinished → safe to abandon + auto re-queue.
	idA := mkRunning("read-only work")
	recA := store.ToolJournal(taskID, idA, "run-a", "work#1")
	jidA := recA.ToolCallStarted(context.Background(), "ca", "Read", `{"file_path":"x"}`)

	// B: side-effecting call completed, then process died → needs reconcile.
	idB := mkRunning("side-effect completed")
	recB := store.ToolJournal(taskID, idB, "run-b", "work#1")
	jidB := recB.ToolCallStarted(context.Background(), "cb", "Bash", `{"command":"curl -X POST"}`)
	recB.ToolCallFinished(context.Background(), jidB, db.ToolJournalCompleted, "200 OK", false)

	// C: side-effecting call started, result unknown → needs reconcile + unknown row.
	idC := mkRunning("side-effect in flight")
	recC := store.ToolJournal(taskID, idC, "run-c", "work#1")
	jidC := recC.ToolCallStarted(context.Background(), "cc", "Bash", `{"command":"curl -X DELETE"}`)

	s := &Server{m: m}
	rep := s.recoverInterruptedTask(task)
	if rep.AutoRecovered != 1 || rep.NeedsReconcile != 2 || rep.ApprovalParked != 0 {
		t.Fatalf("report = %+v", rep)
	}

	nodeA, _ := store.GetNode(idA)
	if nodeA == nil || nodeA.State != "open" {
		t.Fatalf("intent A state = %+v", nodeA)
	}
	nodeB, _ := store.GetNode(idB)
	if nodeB == nil || nodeB.State != "blocked" || nodeB.BlockedReason != db.IntentBlockedRecoveryReconcile {
		t.Fatalf("intent B state = %+v", nodeB)
	}
	nodeC, _ := store.GetNode(idC)
	if nodeC == nil || nodeC.State != "blocked" || nodeC.BlockedReason != db.IntentBlockedRecoveryReconcile {
		t.Fatalf("intent C state = %+v", nodeC)
	}

	entriesA, _ := store.IntentJournalEntries(idA)
	if len(entriesA) != 1 || entriesA[0].Status != db.ToolJournalAbandoned {
		t.Fatalf("journal A = %+v", entriesA)
	}
	entriesB, _ := store.IntentJournalEntries(idB)
	if len(entriesB) != 1 || entriesB[0].Status != db.ToolJournalCompleted {
		t.Fatalf("journal B = %+v", entriesB)
	}
	entriesC, _ := store.IntentJournalEntries(idC)
	if len(entriesC) != 1 || entriesC[0].Status != db.ToolJournalUnknown {
		t.Fatalf("journal C = %+v", entriesC)
	}

	unresolved, err := m.pg.UnresolvedJournal(10)
	if err != nil || len(unresolved) != 1 || unresolved[0].ID != jidC {
		t.Fatalf("unresolved = %+v err=%v", unresolved, err)
	}
	blocked, err := m.pg.RecoveryBlockedIntents(10)
	if err != nil || len(blocked) != 2 {
		t.Fatalf("blocked = %+v err=%v", blocked, err)
	}
	if gotID, terr := m.pg.TaskIDForIntent(idC); terr != nil || gotID != taskID {
		t.Fatalf("TaskIDForIntent = %d err=%v want %d", gotID, terr, taskID)
	}

	// Reconcile C: unknown row becomes reconciled and intent reopens.
	rows, reopened, err := s.reconcileRecoveryIntent(task, idC)
	if err != nil || rows != 1 || !reopened {
		t.Fatalf("reconcile C rows=%d reopened=%v err=%v", rows, reopened, err)
	}
	nodeC, _ = store.GetNode(idC)
	if nodeC == nil || nodeC.State != "open" || nodeC.BlockedReason != "" {
		t.Fatalf("intent C after reconcile = %+v", nodeC)
	}
	entriesC, _ = store.IntentJournalEntries(idC)
	if entriesC[0].Status != db.ToolJournalReconciled {
		t.Fatalf("journal C after reconcile = %+v", entriesC[0])
	}
	if left, _ := m.pg.UnresolvedJournal(10); len(left) != 0 {
		t.Fatalf("unresolved after reconcile = %+v", left)
	}

	// Reconcile B: no unknown rows but blocked intent reopens too.
	rows, reopened, err = s.reconcileRecoveryIntent(task, idB)
	if err != nil || rows != 0 || !reopened {
		t.Fatalf("reconcile B rows=%d reopened=%v err=%v", rows, reopened, err)
	}
	nodeB, _ = store.GetNode(idB)
	if nodeB == nil || nodeB.State != "open" {
		t.Fatalf("intent B after reconcile = %+v", nodeB)
	}
	_ = jidA
	_ = jidB
}
