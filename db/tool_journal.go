package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"
)

// Journal row statuses.
const (
	ToolJournalStarted     = "started"
	ToolJournalCompleted   = "completed"
	ToolJournalFailed      = "failed"
	ToolJournalInterrupted = "interrupted"
	ToolJournalUnknown     = "unknown"
	ToolJournalAbandoned   = "abandoned"
	ToolJournalReconciled  = "reconciled"
)

// IntentBlockedRecoveryReconcile marks an intent that was interrupted mid-run
// with side-effecting tool activity and needs an operator reconcile before it is
// automatically re-queued.
const IntentBlockedRecoveryReconcile = "recovery_needs_reconcile"

// ToolJournalEntry is one durable tool-call record.
type ToolJournalEntry struct {
	ID            int64      `json:"id"`
	TaskID        int64      `json:"task_id"`
	IntentID      int64      `json:"intent_id"`
	RunID         string     `json:"run_id"`
	CallID        string     `json:"call_id"`
	ToolName      string     `json:"tool_name"`
	ArgsHash      string     `json:"args_hash"`
	ArgsPreview   string     `json:"args_preview"`
	OutputPreview string     `json:"output_preview"`
	SideEffect    bool       `json:"side_effect"`
	Status        string     `json:"status"`
	IsError       bool       `json:"is_error"`
	Worker        string     `json:"worker"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	RecoveredAt   *time.Time `json:"recovered_at,omitempty"`
}

// Tools that are known to be read-only can be safely dropped/retried after a
// crash. Anything not clearly read-only is treated as potentially side-effecting.
func ToolMayHaveSideEffects(toolName string) bool {
	n := strings.ToLower(strings.TrimSpace(toolName))
	if n == "" {
		return true
	}
	switch n {
	case "read", "read_file", "glob", "grep", "ls", "list_dir", "websearch", "web_search", "skill":
		return false
	}
	for _, p := range []string{
		"list_", "get_", "read_", "search_", "show_", "view_", "find_", "query_",
		"graph_overview", "node_detail", "traffic_search", "traffic_get", "inspect_", "describe_",
	} {
		if strings.HasPrefix(n, p) {
			return false
		}
	}
	return true
}

func clipJournalPreview(s string, limit int) string {
	s = strings.TrimSpace(s)
	if limit <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit]) + "…"
}

func journalArgsHash(args string) string {
	sum := sha256.Sum256([]byte(args))
	return hex.EncodeToString(sum[:])
}

func journalTextHash(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

// ToolJournalRecorder is the per-worker-run adapter satisfying the runtime
// middleware.ToolJournalRecorder interface. Writes use their own short-lived
// context so cancellation of the run never loses the started/finished record.
type ToolJournalRecorder struct {
	store    *ExplorationStore
	taskID   int64
	intentID int64
	runID    string
	worker   string
	started  int64
}

// ToolJournal returns a recorder bound to one worker execution run.
func (s *ExplorationStore) ToolJournal(taskID, intentID int64, runID, worker string) *ToolJournalRecorder {
	return &ToolJournalRecorder{store: s, taskID: taskID, intentID: intentID, runID: strings.TrimSpace(runID), worker: worker}
}

func (r *ToolJournalRecorder) ToolCallStarted(_ context.Context, callID, toolName, args string) int64 {
	if r == nil || r.store == nil || r.store.db == nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	argsHash := journalArgsHash(args)
	sideEffect := ToolMayHaveSideEffects(toolName)
	res, err := r.store.db.ExecContext(ctx, `
INSERT INTO task_tool_journal(task_id, intent_id, run_id, call_id, tool_name, args_hash, args_preview, side_effect, status, worker)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		r.taskID, r.intentID, r.runID, callID, toolName, argsHash, clipJournalPreview(args, 400), sideEffect, ToolJournalStarted, r.worker)
	if err != nil {
		log.Printf("[journal] start %s (task=%d intent=%d): %v", toolName, r.taskID, r.intentID, err)
		return 0
	}
	id, _ := res.LastInsertId()
	if id > 0 {
		r.started++
		if _, aerr := r.store.db.AppendAuditEvent(context.Background(), AuditEventInput{
			TaskID:     r.taskID,
			EventType:  "tool.started",
			Actor:      r.worker,
			IntentID:   r.intentID,
			RunID:      r.runID,
			ToolCallID: callID,
			ToolName:   toolName,
			Status:     ToolJournalStarted,
			Payload: map[string]any{
				"journal_id":   id,
				"args_sha256":  argsHash,
				"side_effect":  sideEffect,
				"worker":       r.worker,
				"run_id":       r.runID,
				"tool_call_id": callID,
			},
		}); aerr != nil {
			log.Printf("[audit] tool.started %s id=%d: %v", toolName, id, aerr)
		}
	}
	return id
}

func (r *ToolJournalRecorder) ToolCallFinished(_ context.Context, id int64, status, output string, isErr bool) {
	if r == nil || r.store == nil || r.store.db == nil || id <= 0 {
		return
	}
	if status == "" {
		status = ToolJournalCompleted
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := r.store.db.ExecContext(ctx, `
UPDATE task_tool_journal
SET status=$1, output_preview=$2, is_error=$3, finished_at=now()
WHERE id=$4 AND status=$5`, status, clipJournalPreview(output, 400), isErr, id, ToolJournalStarted); err != nil {
		log.Printf("[journal] finish %s id=%d: %v", status, id, err)
	}
	var taskID, intentID int64
	var runID, callID, toolName, worker string
	if err := r.store.db.QueryRowContext(ctx, `
SELECT task_id, intent_id, run_id, call_id, tool_name, worker FROM task_tool_journal WHERE id=$1`, id).
		Scan(&taskID, &intentID, &runID, &callID, &toolName, &worker); err != nil {
		log.Printf("[audit] read journal %d for finish: %v", id, err)
		return
	}
	eventType := "tool." + status
	if _, aerr := r.store.db.AppendAuditEvent(context.Background(), AuditEventInput{
		TaskID:     taskID,
		EventType:  eventType,
		Actor:      worker,
		IntentID:   intentID,
		RunID:      runID,
		ToolCallID: callID,
		ToolName:   toolName,
		Status:     status,
		Payload: map[string]any{
			"journal_id":    id,
			"output_sha256": journalTextHash(output),
			"is_error":      isErr,
			"worker":        worker,
			"run_id":        runID,
			"tool_call_id":  callID,
		},
	}); aerr != nil {
		log.Printf("[audit] %s %s id=%d: %v", eventType, toolName, id, aerr)
	}
}

// StartedCount reports how many rows this recorder inserted.
func (r *ToolJournalRecorder) StartedCount() int64 {
	if r == nil {
		return 0
	}
	return r.started
}

func scanToolJournalRows(rows *sql.Rows, err error) ([]*ToolJournalEntry, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*ToolJournalEntry, 0)
	for rows.Next() {
		var e ToolJournalEntry
		var finished, recovered sql.NullTime
		if err := rows.Scan(&e.ID, &e.TaskID, &e.IntentID, &e.RunID, &e.CallID, &e.ToolName, &e.ArgsHash,
			&e.ArgsPreview, &e.OutputPreview, &e.SideEffect, &e.Status, &e.IsError, &e.Worker,
			&e.StartedAt, &finished, &recovered); err != nil {
			return nil, err
		}
		if finished.Valid {
			t := finished.Time
			e.FinishedAt = &t
		}
		if recovered.Valid {
			t := recovered.Time
			e.RecoveredAt = &t
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

const toolJournalCols = `id, task_id, intent_id, run_id, call_id, tool_name, args_hash, args_preview, output_preview, side_effect, status, is_error, worker, started_at, finished_at, recovered_at`

// IntentJournalEntries lists journal rows for an intent in insertion order.
func (s *ExplorationStore) IntentJournalEntries(intentID int64) ([]*ToolJournalEntry, error) {
	if s == nil || s.db == nil || intentID <= 0 {
		return nil, nil
	}
	rows, err := s.db.Query(`SELECT `+toolJournalCols+` FROM task_tool_journal WHERE intent_id=$1 ORDER BY id`, intentID)
	return scanToolJournalRows(rows, err)
}

// TaskJournalEntries returns the most recent durable tool-journal rows for a
// task in ascending order. The trace API uses this to expose the durable
// before/after execution evidence alongside the append-only audit ledger.
func (d *DB) TaskJournalEntries(taskID int64, limit int) ([]*ToolJournalEntry, error) {
	if d == nil || taskID <= 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	rows, err := d.Query(`SELECT `+toolJournalCols+` FROM (
  SELECT `+toolJournalCols+` FROM task_tool_journal WHERE task_id=$1 ORDER BY id DESC LIMIT $2
) ORDER BY id ASC`, taskID, limit)
	return scanToolJournalRows(rows, err)
}

// MarkRunJournal moves matching statuses in one run to a new status and stamps
// recovered_at. It returns the number of rows changed.
func (s *ExplorationStore) MarkRunJournal(runID string, from []string, to string) (int64, error) {
	if s == nil || s.db == nil || strings.TrimSpace(runID) == "" || len(from) == 0 {
		return 0, nil
	}
	args := make([]any, 0, len(from)+2)
	args = append(args, to, runID)
	holders := make([]string, len(from))
	for i, st := range from {
		args = append(args, st)
		holders[i] = fmt.Sprintf("$%d", i+3)
	}
	q := fmt.Sprintf(`UPDATE task_tool_journal SET status=$1, recovered_at=now() WHERE run_id=$2 AND status IN (%s)`, strings.Join(holders, ","))
	res, err := s.db.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// RunningIntents returns the currently-running intent nodes for this exploration.
func (s *ExplorationStore) RunningIntents() ([]*Node, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	rows, err := s.db.Query(`SELECT `+nodeCols+` FROM exploration_nodes WHERE exploration_id=$1 AND kind='intent' AND state='running' ORDER BY id`, s.expID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNodes(rows)
}

// ReconcileJournalForIntent marks started/unknown rows of the intent reconciled.
func (s *ExplorationStore) ReconcileJournalForIntent(intentID int64) (int64, error) {
	if s == nil || s.db == nil || intentID <= 0 {
		return 0, nil
	}
	res, err := s.db.Exec(`UPDATE task_tool_journal SET status=$1, recovered_at=now()
WHERE intent_id=$2 AND status IN ($3,$4)`, ToolJournalReconciled, intentID, ToolJournalStarted, ToolJournalUnknown)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// UnresolvedJournal lists started/unknown rows globally for the recovery panel.
func (d *DB) UnresolvedJournal(limit int) ([]*ToolJournalEntry, error) {
	if d == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := d.Query(`SELECT `+toolJournalCols+` FROM task_tool_journal
WHERE status IN ($1,$2) ORDER BY id DESC LIMIT $3`, ToolJournalStarted, ToolJournalUnknown, limit)
	return scanToolJournalRows(rows, err)
}

// RecoveryBlockedIntent is an intent parked by startup recovery awaiting reconcile.
type RecoveryBlockedIntent struct {
	IntentID      int64           `json:"intent_id"`
	TaskID        int64           `json:"task_id"`
	TaskName      string          `json:"task_name"`
	TaskMode      string          `json:"task_mode"`
	Payload       json.RawMessage `json:"payload"`
	BlockedReason string          `json:"blocked_reason"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// RecoveryBlockedIntents lists intents blocked with IntentBlockedRecoveryReconcile.
func (d *DB) RecoveryBlockedIntents(limit int) ([]*RecoveryBlockedIntent, error) {
	if d == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := d.Query(`
SELECT n.id, t.id, COALESCE(t.name,''), t.mode, n.payload, COALESCE(n.blocked_reason,''), n.updated_at
FROM exploration_nodes n JOIN tasks t ON t.exploration_id=n.exploration_id
WHERE n.kind='intent' AND n.state='blocked' AND n.blocked_reason=$1
ORDER BY n.id DESC LIMIT $2`, IntentBlockedRecoveryReconcile, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*RecoveryBlockedIntent, 0)
	for rows.Next() {
		var it RecoveryBlockedIntent
		var payload []byte
		if err := rows.Scan(&it.IntentID, &it.TaskID, &it.TaskName, &it.TaskMode, &payload, &it.BlockedReason, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if len(payload) > 0 {
			it.Payload = append(json.RawMessage(nil), payload...)
		}
		out = append(out, &it)
	}
	return out, rows.Err()
}

// TaskIDForIntent resolves the task owning an intent node.
func (d *DB) TaskIDForIntent(intentID int64) (int64, error) {
	var taskID int64
	err := d.QueryRow(`SELECT t.id FROM exploration_nodes n JOIN tasks t ON t.exploration_id=n.exploration_id
WHERE n.id=$1 AND n.kind='intent'`, intentID).Scan(&taskID)
	return taskID, err
}
