package db

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func openAuditTestDB(t *testing.T) *DB {
	t.Helper()
	d, err := Open(filepath.Join(t.TempDir(), "audit.sqlite"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestAuditLedgerTaskCreationAndVerification(t *testing.T) {
	d := openAuditTestDB(t)
	ctx := context.Background()
	normal, err := d.CreateTaskWithOptions("normal audit", "goal", TaskCreateOptions{Name: "normal-audit"})
	if err != nil {
		t.Fatalf("create normal task: %v", err)
	}
	if normal.Mode != TaskModePentest {
		t.Fatalf("normal mode = %q", normal.Mode)
	}
	unrestricted, err := d.CreateTaskWithOptions("lab audit", "goal", TaskCreateOptions{Name: "lab-audit", Mode: "unrestricted"})
	if err != nil {
		t.Fatalf("create unrestricted task: %v", err)
	}
	if unrestricted.Mode != TaskModeShell {
		t.Fatalf("unrestricted mode = %q", unrestricted.Mode)
	}
	events, err := d.ListTaskAuditEvents(ctx, normal.ID, 0, 50)
	if err != nil {
		t.Fatalf("list normal events: %v", err)
	}
	if len(events) != 1 || events[0].EventType != "task.created" || events[0].TaskMode != TaskModePentest {
		t.Fatalf("normal events = %+v", events)
	}
	if events[0].PrevHash != auditGenesisHash || events[0].EventHash == "" {
		t.Fatalf("bad chain fields: %+v", events[0])
	}
	labEvents, err := d.ListTaskAuditEvents(ctx, unrestricted.ID, 0, 50)
	if err != nil || len(labEvents) != 1 || labEvents[0].TaskMode != TaskModeShell {
		t.Fatalf("lab events = %+v err=%v", labEvents, err)
	}
	report, err := d.VerifyAuditChain(ctx)
	if err != nil || !report.Verified || report.Events != 2 {
		t.Fatalf("verify = %+v err=%v", report, err)
	}
	if report.FirstID != events[0].ID || report.LastID != labEvents[0].ID {
		t.Fatalf("verify ids = %+v", report)
	}
	// A later event for a task can be fetched after the first event id.
	if _, err := d.AppendAuditEvent(ctx, AuditEventInput{
		TaskID: normal.ID, EventType: "task.note", Actor: "operator", Status: "ok",
		Payload: map[string]any{"note": "retest scheduled"},
	}); err != nil {
		t.Fatalf("append note: %v", err)
	}
	after, err := d.ListTaskAuditEvents(ctx, normal.ID, events[0].ID, 50)
	if err != nil || len(after) != 1 || after[0].EventType != "task.note" {
		t.Fatalf("after cursor = %+v err=%v", after, err)
	}
}

func TestToolJournalWritesAuditEvents(t *testing.T) {
	d := openAuditTestDB(t)
	ctx := context.Background()
	task, err := d.CreateTaskWithOptions("journal audit", "goal", TaskCreateOptions{Mode: "unrestricted"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	rec := d.Exploration(task.ExplorationID).ToolJournal(task.ID, 77, "run-audit-1", "worker")
	id := rec.ToolCallStarted(ctx, "call-1", "waf_probe", `{"url":"https://target.example"}`)
	if id <= 0 {
		t.Fatal("journal row was not created")
	}
	rec.ToolCallFinished(ctx, id, ToolJournalCompleted, "ok result", false)
	journalRows, err := d.TaskJournalEntries(task.ID, 10)
	if err != nil || len(journalRows) != 1 || journalRows[0].ToolName != "waf_probe" {
		t.Fatalf("TaskJournalEntries = %+v err=%v", journalRows, err)
	}
	events, err := d.ListTaskAuditEvents(ctx, task.ID, 0, 50)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	var started, completed *AuditEvent
	for _, e := range events {
		switch e.EventType {
		case "tool.started":
			started = e
		case "tool.completed":
			completed = e
		}
	}
	if started == nil || completed == nil {
		t.Fatalf("missing tool audit events: %+v", events)
	}
	if started.TaskMode != TaskModeShell || started.ToolName != "waf_probe" || started.ToolCallID != "call-1" || started.IntentID != 77 {
		t.Fatalf("started event provenance = %+v", started)
	}
	if completed.Status != ToolJournalCompleted || !strings.Contains(string(completed.Payload), "output_sha256") {
		t.Fatalf("completed event = %+v", completed)
	}
	report, err := d.VerifyAuditChain(ctx)
	if err != nil || !report.Verified || report.Events != 3 {
		t.Fatalf("verify chain after tool journal = %+v err=%v", report, err)
	}
}

func TestAuditChainDetectsTamper(t *testing.T) {
	d := openAuditTestDB(t)
	ctx := context.Background()
	task, err := d.CreateTaskWithOptions("tamper audit", "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	events, _ := d.ListTaskAuditEvents(ctx, task.ID, 0, 10)
	if len(events) != 1 {
		t.Fatalf("events = %+v", events)
	}
	if _, err := d.Exec(`UPDATE audit_events SET payload_json='{"tampered":true}' WHERE id=$1`, events[0].ID); err != nil {
		t.Fatalf("tamper update: %v", err)
	}
	report, err := d.VerifyAuditChain(ctx)
	if err != nil {
		t.Fatalf("verify tampered: %v", err)
	}
	if report.Verified || report.BrokenAtID != events[0].ID || report.Reason == "" {
		t.Fatalf("tamper not detected: %+v", report)
	}
}

func TestApprovalAuditEvents(t *testing.T) {
	d := openAuditTestDB(t)
	ctx := context.Background()
	task, err := d.CreateTaskWithOptions("approval audit", "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	taskIDStr := strconv.FormatInt(task.ID, 10)
	pendingID, err := d.CreateInterceptPending(0, 0, taskIDStr, "worker", "Bash", []byte(`{"command":"id"}`), "ask rule")
	if err != nil || pendingID <= 0 {
		t.Fatalf("CreateInterceptPending = %d err=%v", pendingID, err)
	}
	decidedID, err := d.CreateDecidedIntercept(0, 0, taskIDStr, "worker", "Bash", []byte(`{"command":"id"}`), "allowed", "auto allow")
	if err != nil || decidedID <= 0 {
		t.Fatalf("CreateDecidedIntercept = %d err=%v", decidedID, err)
	}
	events, err := d.ListTaskAuditEvents(ctx, task.ID, 0, 50)
	if err != nil {
		t.Fatalf("list audit events: %v", err)
	}
	var requested, auto *AuditEvent
	for _, e := range events {
		switch e.EventType {
		case "approval.requested":
			requested = e
		case "approval.auto_decided":
			auto = e
		}
	}
	if requested == nil || requested.ToolName != "Bash" || requested.Status != "pending" {
		t.Fatalf("approval.requested = %+v (events=%+v)", requested, events)
	}
	if auto == nil || auto.Status != "allowed" {
		t.Fatalf("approval.auto_decided = %+v", auto)
	}
	report, err := d.VerifyAuditChain(ctx)
	if err != nil || !report.Verified {
		t.Fatalf("verify audit chain = %+v err=%v", report, err)
	}
}

func TestAuditChainConcurrentAppends(t *testing.T) {
	d := openAuditTestDB(t)
	task, err := d.CreateTaskWithOptions("audit concurrency", "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	const workers = 16
	errCh := make(chan error, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			<-start
			_, aerr := d.AppendAuditEvent(context.Background(), AuditEventInput{
				TaskID: task.ID, EventType: "audit.concurrent", Actor: "test",
				Payload: map[string]any{"worker": n},
			})
			if aerr != nil {
				errCh <- aerr
			}
		}(i)
	}
	close(start)
	wg.Wait()
	close(errCh)
	for aerr := range errCh {
		t.Fatalf("concurrent append: %v", aerr)
	}
	events, err := d.ListTaskAuditEvents(context.Background(), task.ID, 0, 1000)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(events) != workers+1 {
		t.Fatalf("events=%d want=%d", len(events), workers+1)
	}
	report, err := d.VerifyAuditChain(context.Background())
	if err != nil || !report.Verified {
		t.Fatalf("verify chain=%+v err=%v", report, err)
	}
}
