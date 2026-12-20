package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

const TaskModePolicyVersion = 1

// TaskPolicySnapshot records the immutable mode policy pinned to a task at
// creation time. It is stored separately from tasks so it survives policy
// changes and can be exposed alongside the audit trace.
type TaskPolicySnapshot struct {
	TaskID              int64           `json:"task_id"`
	PolicyVersion       int             `json:"policy_version"`
	Mode                string          `json:"mode"`
	IntranetContent     bool            `json:"intranet_content"`
	ExternalWebAttack   bool            `json:"external_web_attack"`
	PersistentSession   bool            `json:"persistent_session"`
	TunnelLateralDomain bool            `json:"tunnel_lateral_domain"`
	Policy              json.RawMessage `json:"policy"`
	CreatedAt           time.Time       `json:"created_at"`
}

func taskPolicySnapshotBytes(mode string) ([]byte, error) {
	unrestricted := mode == TaskModeShell
	return json.Marshal(map[string]any{
		"policy_version":        TaskModePolicyVersion,
		"mode":                  mode,
		"display_mode":          map[bool]string{true: "unrestricted", false: "standard"}[unrestricted],
		"intranet_content":      unrestricted,
		"external_web_attack":   true,
		"persistent_session":    unrestricted,
		"tunnel_lateral_domain": unrestricted,
	})
}

func insertTaskPolicySnapshotTx(ctx context.Context, tx *sql.Tx, taskID int64, mode string) error {
	raw, err := taskPolicySnapshotBytes(mode)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `
INSERT INTO task_policy_snapshots(task_id, policy_version, mode, policy_json)
VALUES ($1,$2,$3,$4)`, taskID, TaskModePolicyVersion, mode, string(raw)); err != nil {
		return fmt.Errorf("insert task policy snapshot: %w", err)
	}
	return nil
}

func (d *DB) GetTaskPolicySnapshot(taskID int64) (*TaskPolicySnapshot, error) {
	if d == nil || taskID <= 0 {
		return nil, nil
	}
	var s TaskPolicySnapshot
	var policyJSON string
	err := d.QueryRow(`
SELECT task_id, policy_version, mode, policy_json, created_at
FROM task_policy_snapshots WHERE task_id=$1`, taskID).
		Scan(&s.TaskID, &s.PolicyVersion, &s.Mode, &policyJSON, &s.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.Policy = json.RawMessage(policyJSON)
	var decoded struct {
		IntranetContent     bool `json:"intranet_content"`
		ExternalWebAttack   bool `json:"external_web_attack"`
		PersistentSession   bool `json:"persistent_session"`
		TunnelLateralDomain bool `json:"tunnel_lateral_domain"`
	}
	if json.Unmarshal([]byte(policyJSON), &decoded) == nil {
		s.IntranetContent = decoded.IntranetContent
		s.ExternalWebAttack = decoded.ExternalWebAttack
		s.PersistentSession = decoded.PersistentSession
		s.TunnelLateralDomain = decoded.TunnelLateralDomain
	} else {
		unrestricted := s.Mode == TaskModeShell
		s.IntranetContent = unrestricted
		s.ExternalWebAttack = true
		s.PersistentSession = unrestricted
		s.TunnelLateralDomain = unrestricted
	}
	return &s, nil
}

// BackfillTaskPolicySnapshots pins a policy snapshot for tasks created before
// schema v18. It is idempotent: existing snapshots are left untouched and
// existing rows are never overwritten (the table is guarded by a trigger).
func (d *DB) BackfillTaskPolicySnapshots(ctx context.Context) (int64, error) {
	if d == nil {
		return 0, fmt.Errorf("database is nil")
	}
	rows, err := d.QueryContext(ctx, `
SELECT t.id, COALESCE(NULLIF(t.mode,''),'pentest')
FROM tasks t LEFT JOIN task_policy_snapshots s ON s.task_id=t.id
WHERE s.task_id IS NULL AND t.deleted_at IS NULL ORDER BY t.id`)
	if err != nil {
		return 0, err
	}
	type pending struct {
		id   int64
		mode string
	}
	var list []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.mode); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, p)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if len(list) == 0 {
		return 0, nil
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, p := range list {
		if _, err := tx.ExecContext(ctx, `
INSERT OR IGNORE INTO task_policy_snapshots(task_id, policy_version, mode, policy_json)
VALUES ($1,$2,$3,$4)`, p.id, TaskModePolicyVersion, p.mode, mustTaskPolicySnapshotJSON(p.mode)); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int64(len(list)), nil
}

func mustTaskPolicySnapshotJSON(mode string) string {
	raw, _ := taskPolicySnapshotBytes(mode)
	return string(raw)
}
