package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// AuditCheckpoint is a signed anchor for the global audit hash chain.
type AuditCheckpoint struct {
	ID          int64  `json:"id"`
	Timestamp   string `json:"ts"`
	LastEventID int64  `json:"last_event_id"`
	EventCount  int64  `json:"event_count"`
	HeadHash    string `json:"head_hash"`
	KeyID       string `json:"key_id"`
	Version     int    `json:"version"`
	Signature   string `json:"signature"`
}

func (d *DB) InsertAuditCheckpoint(ctx context.Context, cp *AuditCheckpoint) (*AuditCheckpoint, error) {
	if d == nil || cp == nil {
		return nil, fmt.Errorf("invalid audit checkpoint")
	}
	if cp.Version <= 0 {
		cp.Version = 1
	}
	if err := d.QueryRowContext(ctx, `
INSERT INTO audit_checkpoints(ts, last_event_id, event_count, head_hash, key_id, version, signature)
VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		cp.Timestamp, cp.LastEventID, cp.EventCount, cp.HeadHash, cp.KeyID, cp.Version, cp.Signature).Scan(&cp.ID); err != nil {
		return nil, err
	}
	return cp, nil
}

func scanAuditCheckpoint(s auditScanner) (*AuditCheckpoint, error) {
	var cp AuditCheckpoint
	if err := s.Scan(&cp.ID, &cp.Timestamp, &cp.LastEventID, &cp.EventCount, &cp.HeadHash, &cp.KeyID, &cp.Version, &cp.Signature); err != nil {
		return nil, err
	}
	return &cp, nil
}

const auditCheckpointCols = `id, ts, last_event_id, event_count, head_hash, key_id, version, signature`

func (d *DB) LatestAuditCheckpoint(ctx context.Context) (*AuditCheckpoint, error) {
	if d == nil {
		return nil, fmt.Errorf("audit database is nil")
	}
	row := d.QueryRowContext(ctx, `SELECT `+auditCheckpointCols+` FROM audit_checkpoints ORDER BY id DESC LIMIT 1`)
	cp, err := scanAuditCheckpoint(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return cp, err
}

func (d *DB) ListAuditCheckpoints(ctx context.Context, limit int) ([]*AuditCheckpoint, error) {
	return d.ListAuditCheckpointsAfter(ctx, 0, limit)
}

// ListAuditCheckpointsAfter returns checkpoints with id > afterID in ascending
// order. A non-positive limit uses the default page size.
func (d *DB) ListAuditCheckpointsAfter(ctx context.Context, afterID int64, limit int) ([]*AuditCheckpoint, error) {
	return d.ListAuditCheckpointsFiltered(ctx, afterID, limit, "", "")
}

// ListAuditCheckpointsFiltered adds optional inclusive RFC3339 ts bounds to
// cursor pagination.
func (d *DB) ListAuditCheckpointsFiltered(ctx context.Context, afterID int64, limit int, since, until string) ([]*AuditCheckpoint, error) {
	if d == nil {
		return nil, fmt.Errorf("audit database is nil")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	q := `SELECT ` + auditCheckpointCols + ` FROM audit_checkpoints WHERE id>$1`
	args := []any{afterID}
	if strings.TrimSpace(since) != "" {
		args = append(args, strings.TrimSpace(since))
		q += fmt.Sprintf(" AND ts>=$%d", len(args))
	}
	if strings.TrimSpace(until) != "" {
		args = append(args, strings.TrimSpace(until))
		q += fmt.Sprintf(" AND ts<=$%d", len(args))
	}
	args = append(args, limit)
	q += fmt.Sprintf(" ORDER BY id ASC LIMIT $%d", len(args))
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*AuditCheckpoint, 0)
	for rows.Next() {
		cp, err := scanAuditCheckpoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cp)
	}
	return out, rows.Err()
}

// AuditEventAt returns the stored event hash and number of events up to id.
func (d *DB) AuditEventAt(ctx context.Context, id int64) (hash string, countToID int64, err error) {
	if d == nil || id <= 0 {
		return "", 0, fmt.Errorf("invalid audit event id")
	}
	if err = d.QueryRowContext(ctx, `SELECT event_hash FROM audit_events WHERE id=$1`, id).Scan(&hash); err != nil {
		return "", 0, err
	}
	if err = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE id<=$1`, id).Scan(&countToID); err != nil {
		return "", 0, err
	}
	return hash, countToID, nil
}
