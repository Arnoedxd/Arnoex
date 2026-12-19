package db

import (
	"context"
	"strings"
	"testing"
)

func TestToolJournalLifecycleAndRecoveryQueries(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatalf("SQLite unavailable (%v)", err)
	}
	defer d.Close()

	if ToolMayHaveSideEffects("list_assets") || ToolMayHaveSideEffects("Read") || ToolMayHaveSideEffects("graph_overview") {
		t.Fatal("read-only tools misclassified as side-effecting")
	}
	if !ToolMayHaveSideEffects("Bash") || !ToolMayHaveSideEffects("mcp__browser") || !ToolMayHaveSideEffects("record_fact") || !ToolMayHaveSideEffects("unknown_tool") {
		t.Fatal("side-effecting/unknown tools misclassified as read-only")
	}

	expID, err := d.CreateExploration("journal test", "goal")
	if err != nil {
		t.Fatal(err)
	}
	store := d.Exploration(expID)
	intentID, err := store.AddIntent(map[string]any{"description": "journal intent"}, 0, nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	rec := store.ToolJournal(42, intentID, "run-1", "work#1")
	jid1 := rec.ToolCallStarted(context.Background(), "call-1", "list_assets", `{"limit":10}`)
	if jid1 <= 0 {
		t.Fatal("started row id <= 0")
	}
	rec.ToolCallFinished(context.Background(), jid1, ToolJournalCompleted, "[]", false)
	jid2 := rec.ToolCallStarted(context.Background(), "call-2", "Bash", `{"command":"curl -X POST http://203.0.113.10/x"}`)
	if jid2 <= jid1 || rec.StartedCount() != 2 {
		t.Fatalf("started rows not recorded: jid1=%d jid2=%d count=%d", jid1, jid2, rec.StartedCount())
	}

	entries, err := store.IntentJournalEntries(intentID)
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries=%d err=%v", len(entries), err)
	}
	if entries[0].Status != ToolJournalCompleted || entries[0].SideEffect || entries[0].IsError || len(entries[0].ArgsHash) != 64 {
		t.Fatalf("entry0 = %+v", entries[0])
	}
	if entries[0].TaskID != 42 || entries[0].IntentID != intentID || entries[0].RunID != "run-1" || entries[0].CallID != "call-1" {
		t.Fatalf("entry0 metadata = %+v", entries[0])
	}
	if entries[1].Status != ToolJournalStarted || !entries[1].SideEffect || entries[1].FinishedAt != nil {
		t.Fatalf("entry1 = %+v", entries[1])
	}
	if !strings.Contains(entries[1].ArgsPreview, "curl") {
		t.Fatalf("args preview = %q", entries[1].ArgsPreview)
	}

	unresolved, err := d.UnresolvedJournal(10)
	if err != nil || len(unresolved) != 1 || unresolved[0].ID != jid2 {
		t.Fatalf("unresolved = %+v err=%v", unresolved, err)
	}

	n, err := store.MarkRunJournal("run-1", []string{ToolJournalStarted}, ToolJournalUnknown)
	if err != nil || n != 1 {
		t.Fatalf("MarkRunJournal n=%d err=%v", n, err)
	}
	entries, _ = store.IntentJournalEntries(intentID)
	if entries[1].Status != ToolJournalUnknown || entries[1].RecoveredAt == nil {
		t.Fatalf("unknown transition = %+v", entries[1])
	}

	n, err = store.ReconcileJournalForIntent(intentID)
	if err != nil || n != 1 {
		t.Fatalf("ReconcileJournalForIntent n=%d err=%v", n, err)
	}
	entries, _ = store.IntentJournalEntries(intentID)
	if entries[1].Status != ToolJournalReconciled {
		t.Fatalf("reconciled transition = %+v", entries[1])
	}
	unresolved, _ = d.UnresolvedJournal(10)
	if len(unresolved) != 0 {
		t.Fatalf("unresolved after reconcile = %+v", unresolved)
	}
}
