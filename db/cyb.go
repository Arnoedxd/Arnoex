package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// CYBOverview is a read-only snapshot of records that the CYB bridge mirrored
// into ARTEX. Querying it never contacts CYB/Kali and never reads credentials.
type CYBOverview struct {
	Counts       CYBCounts       `json:"counts"`
	RemoteCounts map[string]int  `json:"remote_counts,omitempty"`
	LastSyncedAt *time.Time      `json:"last_synced_at,omitempty"`
	Recent       []CYBRecentItem `json:"recent"`
}

// CYBCounts groups mirrored CYB records by the ARTEX table that received them.
type CYBCounts struct {
	Facts    int `json:"facts"`
	Hints    int `json:"hints"`
	Findings int `json:"findings"`
	Assets   int `json:"assets"`
}

// CYBRecentItem is one mirrored CYB node. TaskID is the ARTEX task that owns the
// exploration; older bridge rows may not have a tasks row, so ExplorationID is
// used as the fallback identifier.
type CYBRecentItem struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	TaskName  string    `json:"task_name,omitempty"`
	Kind      string    `json:"kind"`
	State     string    `json:"state"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CYBOverview returns mirrored CYB facts, hints, findings and assets. limit
// bounds the recent list; values <= 0 default to 8 and values > 50 are capped.
func (d *DB) CYBOverview(ctx context.Context, limit int) (*CYBOverview, error) {
	if limit <= 0 {
		limit = 8
	}
	if limit > 50 {
		limit = 50
	}
	out := &CYBOverview{Recent: []CYBRecentItem{}}
	out.RemoteCounts = map[string]int{}

	rows, err := d.QueryContext(ctx, `
		SELECT kind, COUNT(*)
		  FROM exploration_nodes
		 WHERE origin = 'cyb'
		 GROUP BY kind`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var kind string
		var n int
		if err := rows.Scan(&kind, &n); err != nil {
			_ = rows.Close()
			return nil, err
		}
		switch kind {
		case "fact":
			out.Counts.Facts = n
		case "hint":
			out.Counts.Hints = n
		case "finding":
			out.Counts.Findings = n
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	if err := d.QueryRowContext(ctx, `
		SELECT COUNT(*)
		  FROM assets
		 WHERE json_valid(extra)
		   AND json_extract(extra, '$.source') = 'cyb'`).Scan(&out.Counts.Assets); err != nil {
		return nil, err
	}

	remoteRows, err := d.QueryContext(ctx, `SELECT kind, COUNT(*) FROM cyb_objects GROUP BY kind`)
	if err != nil {
		return nil, err
	}
	for remoteRows.Next() {
		var kind string
		var n int
		if err := remoteRows.Scan(&kind, &n); err != nil {
			_ = remoteRows.Close()
			return nil, err
		}
		out.RemoteCounts[kind] = n
	}
	if err := remoteRows.Err(); err != nil {
		_ = remoteRows.Close()
		return nil, err
	}
	_ = remoteRows.Close()

	out.LastSyncedAt, err = d.latestCYBUpdatedAt(ctx)
	if err != nil {
		return nil, err
	}

	recent, err := d.QueryContext(ctx, `
		SELECT n.id,
		       COALESCE(t.id, n.exploration_id),
		       COALESCE(NULLIF(TRIM(t.name), ''), SUBSTR(COALESCE(t.description, ''), 1, 80), ''),
		       n.kind,
		       n.state,
		       COALESCE(
		         NULLIF(TRIM(CAST(json_extract(n.payload, '$.name') AS TEXT)), ''),
		         NULLIF(TRIM(CAST(json_extract(n.payload, '$.title') AS TEXT)), ''),
		         NULLIF(TRIM(CAST(json_extract(n.payload, '$.summary') AS TEXT)), ''),
		         NULLIF(TRIM(CAST(json_extract(n.payload, '$.text') AS TEXT)), ''),
		         ''
		       ),
		       COALESCE(
		         NULLIF(TRIM(CAST(json_extract(n.payload, '$.summary') AS TEXT)), ''),
		         NULLIF(TRIM(CAST(json_extract(n.payload, '$.detail') AS TEXT)), ''),
		         ''
		       ),
		       n.updated_at
		  FROM exploration_nodes n
		  LEFT JOIN tasks t ON t.exploration_id = n.exploration_id
		 WHERE n.origin = 'cyb'
		 ORDER BY n.updated_at DESC, n.id DESC
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer recent.Close()
	for recent.Next() {
		var item CYBRecentItem
		if err := recent.Scan(&item.ID, &item.TaskID, &item.TaskName, &item.Kind, &item.State, &item.Title, &item.Summary, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.Title = clipText(item.Title, 160)
		item.Summary = clipText(item.Summary, 320)
		item.TaskName = clipText(item.TaskName, 80)
		out.Recent = append(out.Recent, item)
	}
	if err := recent.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (d *DB) latestCYBUpdatedAt(ctx context.Context) (*time.Time, error) {
	var latest *time.Time
	for _, query := range []string{
		`SELECT updated_at FROM exploration_nodes WHERE origin = 'cyb' ORDER BY updated_at DESC LIMIT 1`,
		`SELECT updated_at FROM assets WHERE json_valid(extra) AND json_extract(extra, '$.source') = 'cyb' ORDER BY updated_at DESC LIMIT 1`,
	} {
		var t time.Time
		err := d.QueryRowContext(ctx, query).Scan(&t)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if latest == nil || t.After(*latest) {
			value := t
			latest = &value
		}
	}
	return latest, nil
}

func clipText(s string, limit int) string {
	s = strings.TrimSpace(s)
	if limit <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "…"
}
