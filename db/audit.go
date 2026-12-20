package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// AuditEvent is one entry in ARNOEX's append-only audit ledger. The ledger is
// global (one hash chain across the process database) and every event carries
// its task/intent/tool provenance. Business tables keep current state; this
// table preserves the historical "who did what, when, under which mode".
type AuditEvent struct {
	ID            int64           `json:"id"`
	Timestamp     string          `json:"ts"`
	TaskID        int64           `json:"task_id"`
	TaskMode      string          `json:"task_mode"`
	EventType     string          `json:"event_type"`
	Actor         string          `json:"actor"`
	IntentID      int64           `json:"intent_id,omitempty"`
	RunID         string          `json:"run_id,omitempty"`
	ToolCallID    string          `json:"tool_call_id,omitempty"`
	ToolName      string          `json:"tool_name,omitempty"`
	Status        string          `json:"status,omitempty"`
	Payload       json.RawMessage `json:"payload"`
	PayloadSHA256 string          `json:"payload_sha256"`
	PrevHash      string          `json:"prev_hash"`
	EventHash     string          `json:"event_hash"`
}

// AuditEventInput is the write-side representation of an audit event.
type AuditEventInput struct {
	TaskID     int64
	TaskMode   string
	EventType  string
	Actor      string
	IntentID   int64
	RunID      string
	ToolCallID string
	ToolName   string
	Status     string
	Payload    any
}

// AuditVerifyReport is returned by VerifyAuditChain. It is deliberately
// explicit about where an invalid chain breaks: callers should never treat a
// failed verification as an empty or successful result.
type AuditVerifyReport struct {
	Verified   bool   `json:"verified"`
	Events     int64  `json:"events"`
	FirstID    int64  `json:"first_id,omitempty"`
	LastID     int64  `json:"last_id,omitempty"`
	HeadHash   string `json:"head_hash,omitempty"`
	BrokenAtID int64  `json:"broken_at_id,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

const auditGenesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

// AuditGenesisHash is the previous-hash value for the first ledger event.
const AuditGenesisHash = auditGenesisHash

func canonicalAuditPayload(v any) (string, error) {
	if v == nil {
		return "{}", nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(b)) == "null" {
		return "{}", nil
	}
	return string(b), nil
}

func auditEventHash(prev string, e *AuditEvent) string {
	h := sha256.New()
	parts := []string{
		prev,
		e.Timestamp,
		strconv.FormatInt(e.TaskID, 10),
		e.TaskMode,
		e.EventType,
		e.Actor,
		strconv.FormatInt(e.IntentID, 10),
		e.RunID,
		e.ToolCallID,
		e.ToolName,
		e.Status,
		e.PayloadSHA256,
	}
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// AuditEventHash exposes the canonical event hash to independent verifiers.
func AuditEventHash(prev string, e *AuditEvent) string { return auditEventHash(prev, e) }

func (d *DB) appendAuditEventTx(ctx context.Context, tx *sql.Tx, in AuditEventInput) (*AuditEvent, error) {
	if strings.TrimSpace(in.EventType) == "" {
		return nil, fmt.Errorf("audit event_type is required")
	}
	if in.TaskID > 0 && strings.TrimSpace(in.TaskMode) == "" {
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(mode,''),'pentest') FROM tasks WHERE id=$1`, in.TaskID).Scan(&in.TaskMode)
	}
	payload, err := canonicalAuditPayload(in.Payload)
	if err != nil {
		return nil, fmt.Errorf("audit payload: %w", err)
	}
	payloadHash := sha256.Sum256([]byte(payload))
	prev := auditGenesisHash
	if err := tx.QueryRowContext(ctx, `SELECT event_hash FROM audit_events ORDER BY id DESC LIMIT 1`).Scan(&prev); err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("audit head: %w", err)
	}
	e := &AuditEvent{
		Timestamp:     time.Now().UTC().Format(time.RFC3339Nano),
		TaskID:        in.TaskID,
		TaskMode:      in.TaskMode,
		EventType:     in.EventType,
		Actor:         in.Actor,
		IntentID:      in.IntentID,
		RunID:         in.RunID,
		ToolCallID:    in.ToolCallID,
		ToolName:      in.ToolName,
		Status:        in.Status,
		Payload:       json.RawMessage(payload),
		PayloadSHA256: hex.EncodeToString(payloadHash[:]),
		PrevHash:      prev,
	}
	e.EventHash = auditEventHash(prev, e)
	if err := tx.QueryRowContext(ctx, `
INSERT INTO audit_events(ts, task_id, task_mode, event_type, actor, intent_id, run_id, tool_call_id, tool_name, status, payload_json, payload_sha256, prev_hash, event_hash)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
RETURNING id`,
		e.Timestamp, e.TaskID, e.TaskMode, e.EventType, e.Actor, e.IntentID, e.RunID, e.ToolCallID, e.ToolName, e.Status, string(e.Payload), e.PayloadSHA256, e.PrevHash, e.EventHash).Scan(&e.ID); err != nil {
		return nil, err
	}
	return e, nil
}

// AppendAuditEvent appends one event to the global hash chain in its own
// IMMEDIATE transaction. SQLite serializes concurrent writers, so the previous
// hash read and the insert are atomic with respect to other audit writers.
func (d *DB) AppendAuditEvent(ctx context.Context, in AuditEventInput) (*AuditEvent, error) {
	if d == nil {
		return nil, fmt.Errorf("audit database is nil")
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	e, err := d.appendAuditEventTx(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return e, nil
}

// ListTaskAuditEvents returns events for one task in ascending ledger order.
func (d *DB) ListTaskAuditEvents(ctx context.Context, taskID, afterID int64, limit int) ([]*AuditEvent, error) {
	return d.QueryTaskAuditEvents(ctx, taskID, afterID, limit, "", "")
}

// QueryTaskAuditEvents returns task events with optional exact filters on
// event_type and tool_name.
func (d *DB) QueryTaskAuditEvents(ctx context.Context, taskID, afterID int64, limit int, eventType, toolName string) ([]*AuditEvent, error) {
	return d.QueryTaskAuditEventsRange(ctx, taskID, afterID, limit, eventType, toolName, "", "")
}

// QueryTaskAuditEventsRange extends QueryTaskAuditEvents with optional
// RFC3339-compatible inclusive ts bounds; timestamps are stored as sortable
// ISO-8601 text.
func (d *DB) QueryTaskAuditEventsRange(ctx context.Context, taskID, afterID int64, limit int, eventType, toolName, since, until string) ([]*AuditEvent, error) {
	return d.QueryTaskAuditEventsFiltered(ctx, taskID, afterID, limit, eventType, toolName, since, until, "", "")
}

// QueryTaskAuditEventsFiltered adds optional exact actor and status filters.
func (d *DB) QueryTaskAuditEventsFiltered(ctx context.Context, taskID, afterID int64, limit int, eventType, toolName, since, until, actor, status string) ([]*AuditEvent, error) {
	if d == nil {
		return nil, fmt.Errorf("audit database is nil")
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	q := `
SELECT id, ts, task_id, task_mode, event_type, actor, intent_id, run_id, tool_call_id, tool_name, status, payload_json, payload_sha256, prev_hash, event_hash
FROM audit_events WHERE task_id=$1 AND id>$2`
	args := []any{taskID, afterID}
	if strings.TrimSpace(eventType) != "" {
		args = append(args, strings.TrimSpace(eventType))
		q += fmt.Sprintf(" AND event_type=$%d", len(args))
	}
	if strings.TrimSpace(toolName) != "" {
		args = append(args, strings.TrimSpace(toolName))
		q += fmt.Sprintf(" AND tool_name=$%d", len(args))
	}
	if strings.TrimSpace(since) != "" {
		args = append(args, strings.TrimSpace(since))
		q += fmt.Sprintf(" AND ts>=$%d", len(args))
	}
	if strings.TrimSpace(until) != "" {
		args = append(args, strings.TrimSpace(until))
		q += fmt.Sprintf(" AND ts<=$%d", len(args))
	}
	if strings.TrimSpace(actor) != "" {
		args = append(args, strings.TrimSpace(actor))
		q += fmt.Sprintf(" AND actor=$%d", len(args))
	}
	if strings.TrimSpace(status) != "" {
		args = append(args, strings.TrimSpace(status))
		q += fmt.Sprintf(" AND status=$%d", len(args))
	}
	args = append(args, limit)
	q += fmt.Sprintf(" ORDER BY id ASC LIMIT $%d", len(args))
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*AuditEvent, 0)
	for rows.Next() {
		e, err := scanAuditEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListAuditEvents returns ledger events across tasks (taskID==0 means all).
func (d *DB) ListAuditEvents(ctx context.Context, taskID, afterID int64, limit int) ([]*AuditEvent, error) {
	return d.QueryAuditEvents(ctx, taskID, afterID, limit, "", "")
}

// QueryAuditEvents returns global or task-scoped ledger events with optional
// exact event_type and tool_name filters.
func (d *DB) QueryAuditEvents(ctx context.Context, taskID, afterID int64, limit int, eventType, toolName string) ([]*AuditEvent, error) {
	return d.QueryAuditEventsFiltered(ctx, taskID, afterID, limit, eventType, toolName, "", "", "", "")
}

// QueryAuditEventsFiltered adds optional exact actor and status filters.
func (d *DB) QueryAuditEventsFiltered(ctx context.Context, taskID, afterID int64, limit int, eventType, toolName, actor, status, since, until string) ([]*AuditEvent, error) {
	if d == nil {
		return nil, fmt.Errorf("audit database is nil")
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	q := `SELECT id, ts, task_id, task_mode, event_type, actor, intent_id, run_id, tool_call_id, tool_name, status, payload_json, payload_sha256, prev_hash, event_hash FROM audit_events WHERE id>$1`
	args := []any{afterID}
	if taskID > 0 {
		args = append(args, taskID)
		q += fmt.Sprintf(` AND task_id=$%d`, len(args))
	}
	if strings.TrimSpace(eventType) != "" {
		args = append(args, strings.TrimSpace(eventType))
		q += fmt.Sprintf(` AND event_type=$%d`, len(args))
	}
	if strings.TrimSpace(toolName) != "" {
		args = append(args, strings.TrimSpace(toolName))
		q += fmt.Sprintf(` AND tool_name=$%d`, len(args))
	}
	if strings.TrimSpace(actor) != "" {
		args = append(args, strings.TrimSpace(actor))
		q += fmt.Sprintf(` AND actor=$%d`, len(args))
	}
	if strings.TrimSpace(status) != "" {
		args = append(args, strings.TrimSpace(status))
		q += fmt.Sprintf(` AND status=$%d`, len(args))
	}
	if strings.TrimSpace(since) != "" {
		args = append(args, strings.TrimSpace(since))
		q += fmt.Sprintf(` AND ts>=$%d`, len(args))
	}
	if strings.TrimSpace(until) != "" {
		args = append(args, strings.TrimSpace(until))
		q += fmt.Sprintf(` AND ts<=$%d`, len(args))
	}
	q += fmt.Sprintf(` ORDER BY id ASC LIMIT $%d`, len(args)+1)
	args = append(args, limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*AuditEvent, 0)
	for rows.Next() {
		e, err := scanAuditEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type auditScanner interface {
	Scan(dest ...any) error
}

func scanAuditEvent(s auditScanner) (*AuditEvent, error) {
	var e AuditEvent
	var payload string
	if err := s.Scan(&e.ID, &e.Timestamp, &e.TaskID, &e.TaskMode, &e.EventType, &e.Actor, &e.IntentID, &e.RunID,
		&e.ToolCallID, &e.ToolName, &e.Status, &payload, &e.PayloadSHA256, &e.PrevHash, &e.EventHash); err != nil {
		return nil, err
	}
	e.Payload = json.RawMessage(payload)
	return &e, nil
}

// VerifyAuditChain walks the whole ledger, checks payload hashes, previous
// links and event hashes. It returns the first broken row id instead of
// silently skipping malformed rows.
func (d *DB) VerifyAuditChain(ctx context.Context) (*AuditVerifyReport, error) {
	if d == nil {
		return nil, fmt.Errorf("audit database is nil")
	}
	rows, err := d.QueryContext(ctx, `
SELECT id, ts, task_id, task_mode, event_type, actor, intent_id, run_id, tool_call_id, tool_name, status, payload_json, payload_sha256, prev_hash, event_hash
FROM audit_events ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	prev := auditGenesisHash
	report := &AuditVerifyReport{Verified: true}
	for rows.Next() {
		e, err := scanAuditEvent(rows)
		if err != nil {
			return nil, err
		}
		report.Events++
		if report.FirstID == 0 {
			report.FirstID = e.ID
		}
		report.LastID = e.ID
		payloadSum := sha256.Sum256([]byte(e.Payload))
		payloadHash := hex.EncodeToString(payloadSum[:])
		reason := ""
		if payloadHash != e.PayloadSHA256 {
			reason = "payload_sha256 mismatch"
		} else if e.PrevHash != prev {
			reason = "prev_hash mismatch"
		} else if want := auditEventHash(prev, e); want != e.EventHash {
			reason = "event_hash mismatch"
		}
		if reason != "" {
			report.Verified = false
			report.BrokenAtID = e.ID
			report.Reason = reason
			// Still return the head hash observed so operators can preserve the
			// damaged ledger for investigation.
			report.HeadHash = e.EventHash
			return report, nil
		}
		prev = e.EventHash
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	report.HeadHash = prev
	return report, nil
}
