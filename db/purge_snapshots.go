package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// TaskPurgeSnapshot is the immutable unrestricted-layer directive pinned to one
// task. Editing unrestricted-prompt.md afterwards only affects tasks created (or
// first run) later; existing tasks keep their snapshot revision.
type TaskPurgeSnapshot struct {
	TaskID      int64     `json:"task_id"`
	Revision    string    `json:"revision"`
	Prompt      string    `json:"-"`
	Tail        string    `json:"-"`
	RetryNudges []string  `json:"retry_nudges"`
	CreatedAt   time.Time `json:"created_at"`
}

// GetTaskPurgeSnapshot returns the pinned snapshot or nil when none exists.
func (d *DB) GetTaskPurgeSnapshot(taskID int64) (*TaskPurgeSnapshot, error) {
	var (
		s       TaskPurgeSnapshot
		nudges  []byte
		created time.Time
	)
	err := d.QueryRow(`
SELECT task_id, revision, prompt, tail, retry_nudges, created_at
FROM task_purge_snapshots WHERE task_id=$1`, taskID).Scan(&s.TaskID, &s.Revision, &s.Prompt, &s.Tail, &nudges, &created)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.CreatedAt = created
	if len(nudges) > 0 {
		_ = json.Unmarshal(nudges, &s.RetryNudges)
	}
	if s.RetryNudges == nil {
		s.RetryNudges = []string{}
	}
	return &s, nil
}

// SaveTaskPurgeSnapshot pins the first snapshot for a task. Later calls for the
// same task are no-ops (ON CONFLICT DO NOTHING), keeping the pinned revision.
func (d *DB) SaveTaskPurgeSnapshot(s *TaskPurgeSnapshot) error {
	if s == nil || s.TaskID <= 0 {
		return errors.New("purge snapshot: invalid task_id")
	}
	nudges, err := json.Marshal(s.RetryNudges)
	if err != nil {
		return err
	}
	_, err = d.Exec(`
INSERT INTO task_purge_snapshots(task_id, revision, prompt, tail, retry_nudges)
VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (task_id) DO NOTHING`, s.TaskID, s.Revision, s.Prompt, s.Tail, string(nudges))
	return err
}
