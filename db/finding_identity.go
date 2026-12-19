package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Finding identity constants. Public IDs are stable, human-readable handles
// (e.g. ARNOEX-F-000001 / CYB-F-000045); the integer findings.id stays the
// internal primary key used by existing foreign keys and tools.
const (
	FindingSourceARNOEX = "ARNOEX"
	FindingSourceCYB    = "CYB"

	findingSeqKeyPrefix = "finding_seq:"
)

// FindingSourceFromOrigin maps an exploration node origin onto its finding
// producer. Native Arnoex nodes use worker/human origins; CYB mirrors use "cyb".
func FindingSourceFromOrigin(origin string) string {
	if strings.EqualFold(strings.TrimSpace(origin), "cyb") {
		return FindingSourceCYB
	}
	return FindingSourceARNOEX
}

func normalizeFindingSource(source string) string {
	if strings.EqualFold(strings.TrimSpace(source), FindingSourceCYB) {
		return FindingSourceCYB
	}
	return FindingSourceARNOEX
}

// FindingPublicID formats the source-scoped public finding number.
func FindingPublicID(source string, seq int64) string {
	if seq <= 0 {
		return ""
	}
	return fmt.Sprintf("%s-F-%06d", normalizeFindingSource(source), seq)
}

func findingSeqKey(source string) string {
	return findingSeqKeyPrefix + normalizeFindingSource(source)
}

// allocateFindingSeqTx increments the per-source sequence stored in the
// existing settings table. SQLite serializes writers, so a read-then-write
// inside this transaction is safe and never reuses a previously issued number.
func allocateFindingSeqTx(tx *sql.Tx, source string) (int64, error) {
	source = normalizeFindingSource(source)
	key := findingSeqKey(source)
	var raw string
	err := tx.QueryRow(`SELECT value FROM settings WHERE key=$1`, key).Scan(&raw)
	var seq int64
	switch {
	case err == sql.ErrNoRows:
		seq = 1
		if _, err = tx.Exec(`INSERT INTO settings(key,value) VALUES($1,$2)`, key, strconv.FormatInt(seq, 10)); err != nil {
			return 0, err
		}
	case err != nil:
		return 0, err
	default:
		seq, _ = strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if seq < 0 {
			seq = 0
		}
		seq++
		if _, err = tx.Exec(`UPDATE settings SET value=$2, updated_at=now() WHERE key=$1`, key, strconv.FormatInt(seq, 10)); err != nil {
			return 0, err
		}
	}
	return seq, nil
}

// raiseFindingSeqFloorTx makes sure a source counter is at least floor so that
// numbers assigned during migration/backfill are never handed out twice.
func raiseFindingSeqFloorTx(tx *sql.Tx, source string, floor int64) error {
	if floor < 0 {
		floor = 0
	}
	key := findingSeqKey(source)
	_, err := tx.Exec(`INSERT INTO settings(key,value) VALUES($1,$2)
		ON CONFLICT(key) DO UPDATE SET
			value = CASE WHEN CAST(settings.value AS INTEGER) < CAST(excluded.value AS INTEGER) THEN excluded.value ELSE settings.value END,
			updated_at = CASE WHEN CAST(settings.value AS INTEGER) < CAST(excluded.value AS INTEGER) THEN now() ELSE settings.updated_at END`,
		key, strconv.FormatInt(floor, 10))
	return err
}

// insertFindingRowTx is the single insert path that assigns source identity.
// createdAt is optional; when nil the table default is used.
func insertFindingRowTx(tx *sql.Tx, taskID, nodeID int64, vulnclass, name, severity, summary, evidence, worker string,
	assetIDs []int64, source, status string, createdAt *time.Time) (int64, error) {
	source = normalizeFindingSource(source)
	if status == "" {
		status = FindingPending
	}
	seq, err := allocateFindingSeqTx(tx, source)
	if err != nil {
		return 0, err
	}
	publicID := FindingPublicID(source, seq)
	if assetIDs == nil {
		assetIDs = []int64{}
	}
	aidsJSON, _ := json.Marshal(assetIDs)
	var tid, nid any
	if taskID > 0 {
		tid = taskID
	}
	if nodeID > 0 {
		nid = nodeID
	}
	var id int64
	if createdAt != nil && !createdAt.IsZero() {
		err = tx.QueryRow(`INSERT INTO findings
			(task_id, node_id, vulnclass, name, severity, summary, evidence, worker, asset_ids, status, source, source_seq, public_id, created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id`,
			tid, nid, vulnclass, name, severity, summary, evidence, worker, string(aidsJSON), status, source, seq, publicID, *createdAt,
		).Scan(&id)
	} else {
		err = tx.QueryRow(`INSERT INTO findings
			(task_id, node_id, vulnclass, name, severity, summary, evidence, worker, asset_ids, status, source, source_seq, public_id)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
			tid, nid, vulnclass, name, severity, summary, evidence, worker, string(aidsJSON), status, source, seq, publicID,
		).Scan(&id)
	}
	return id, err
}

// rawFindingEvidence turns a node payload evidence value (string, object, or
// null) into displayable text for the standalone findings row.
func rawFindingEvidence(raw json.RawMessage) string {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var obj struct {
		Detail string `json:"detail"`
		PoC    string `json:"poc"`
		By     string `json:"by"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && (obj.Detail != "" || obj.PoC != "") {
		parts := make([]string, 0, 2)
		if obj.Detail != "" {
			parts = append(parts, obj.Detail)
		}
		if obj.PoC != "" && obj.PoC != obj.Detail {
			parts = append(parts, obj.PoC)
		}
		return strings.Join(parts, "\n")
	}
	return string(raw)
}

// backfillFindingIdentityTx fills missing source identity on existing rows and
// inserts canonical findings rows for CYB mirror nodes that only exist in
// exploration_nodes. It is idempotent and safe to call on every startup.
func backfillFindingIdentityTx(tx *sql.Tx) error {
	// v7 -> v8: the source label for native Arnoex findings is ARNOEX, not
	// ARTEX. Rename previously issued v7 identities in place; sequence numbers
	// and the internal findings.id handles stay unchanged.
	if _, err := tx.Exec(`UPDATE findings SET source=$1, public_id = CASE
		WHEN public_id LIKE 'ARTEX-F-%' THEN $1 || substr(public_id, 6)
		ELSE public_id END
		WHERE UPPER(TRIM(source))='ARTEX'`, FindingSourceARNOEX); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE findings SET public_id=$1 || substr(public_id, 6)
		WHERE public_id LIKE 'ARTEX-F-%'`, FindingSourceARNOEX); err != nil {
		return err
	}
	// Normalize any blank/legacy source value. Existing rows are native unless
	// they were explicitly marked CYB.
	if _, err := tx.Exec(`UPDATE findings SET source=$1 WHERE source IS NULL OR TRIM(source)='' OR UPPER(TRIM(source)) NOT IN ('ARNOEX','CYB')`, FindingSourceARNOEX); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE findings SET source=UPPER(TRIM(source)) WHERE source IS NOT NULL AND source <> UPPER(TRIM(source))`); err != nil {
		return err
	}

	type missingRow struct {
		id  int64
		seq int64
	}
	for _, source := range []string{FindingSourceARNOEX, FindingSourceCYB} {
		rows, err := tx.Query(`SELECT id, COALESCE(source_seq,0) FROM findings
			WHERE source=$1 AND (source_seq IS NULL OR source_seq<=0 OR public_id IS NULL OR public_id='')
			ORDER BY datetime(created_at) ASC, id ASC`, source)
		if err != nil {
			return err
		}
		var missing []missingRow
		for rows.Next() {
			var m missingRow
			if err := rows.Scan(&m.id, &m.seq); err != nil {
				rows.Close()
				return err
			}
			missing = append(missing, m)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		var maxSeq int64
		if err := tx.QueryRow(`SELECT COALESCE(MAX(source_seq),0) FROM findings WHERE source=$1`, source).Scan(&maxSeq); err != nil {
			return err
		}
		for _, m := range missing {
			seq := m.seq
			if seq <= 0 {
				maxSeq++
				seq = maxSeq
			} else if seq > maxSeq {
				maxSeq = seq
			}
			if _, err := tx.Exec(`UPDATE findings SET source_seq=$1, public_id=$2 WHERE id=$3`,
				seq, FindingPublicID(source, seq), m.id); err != nil {
				return err
			}
		}
		if err := raiseFindingSeqFloorTx(tx, source, maxSeq); err != nil {
			return err
		}
	}
	_, _ = tx.Exec(`DELETE FROM settings WHERE key=$1`, findingSeqKeyPrefix+"ARTEX")
	return syncMissingCYBFindingsTx(tx)
}

type cybFindingNode struct {
	id        int64
	expID     int64
	payload   string
	createdAt time.Time
}

// syncMissingCYBFindingsTx creates canonical findings rows for CYB mirror
// exploration nodes. Keeping one row per finding node gives CYB findings the
// same source/public ID, status editing, traffic binding and AI handles as
// native Arnoex findings.
func syncMissingCYBFindingsTx(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT n.id, n.exploration_id, n.payload, n.created_at
		FROM exploration_nodes n
		WHERE n.kind='finding'
		  AND lower(COALESCE(n.origin,''))='cyb'
		  AND NOT EXISTS (SELECT 1 FROM findings f WHERE f.node_id=n.id)
		ORDER BY datetime(n.created_at) ASC, n.id ASC`)
	if err != nil {
		return err
	}
	var nodes []cybFindingNode
	for rows.Next() {
		var c cybFindingNode
		if err := rows.Scan(&c.id, &c.expID, &c.payload, &c.createdAt); err != nil {
			rows.Close()
			return err
		}
		nodes = append(nodes, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(nodes) == 0 {
		return nil
	}

	for _, c := range nodes {
		var p struct {
			VulnClass string          `json:"vulnclass"`
			Name      string          `json:"name"`
			Severity  string          `json:"severity"`
			Summary   string          `json:"summary"`
			Evidence  json.RawMessage `json:"evidence"`
			AssetIDs  []int64         `json:"asset_ids"`
		}
		_ = json.Unmarshal([]byte(c.payload), &p)
		var taskID int64
		if err := tx.QueryRow(`SELECT id FROM tasks WHERE exploration_id=$1 ORDER BY id LIMIT 1`, c.expID).Scan(&taskID); err != nil {
			if err != sql.ErrNoRows {
				return err
			}
			taskID = 0
		}
		aids := append([]int64(nil), p.AssetIDs...)
		if len(aids) == 0 {
			arows, err := tx.Query(`SELECT asset_id FROM exploration_anchors WHERE node_id=$1 ORDER BY asset_id`, c.id)
			if err != nil {
				return err
			}
			for arows.Next() {
				var aid int64
				if err := arows.Scan(&aid); err != nil {
					arows.Close()
					return err
				}
				aids = append(aids, aid)
			}
			if err := arows.Err(); err != nil {
				arows.Close()
				return err
			}
			arows.Close()
		}
		createdAt := c.createdAt
		if _, err := insertFindingRowTx(tx, taskID, c.id, p.VulnClass, p.Name, p.Severity, p.Summary,
			rawFindingEvidence(p.Evidence), "cyb", aids, FindingSourceCYB, FindingPending, &createdAt); err != nil {
			return err
		}
	}
	return nil
}

// EnsureCYBFindings creates missing canonical rows for newly arrived CYB
// mirror nodes. Handlers call it before listing so nodes synced while the server
// is running become first-class findings immediately.
func (d *DB) EnsureCYBFindings() error {
	var need int
	if err := d.QueryRow(`SELECT EXISTS(
		SELECT 1 FROM exploration_nodes n
		WHERE n.kind='finding' AND lower(COALESCE(n.origin,''))='cyb'
		  AND NOT EXISTS (SELECT 1 FROM findings f WHERE f.node_id=n.id))`).Scan(&need); err != nil {
		return err
	}
	if need == 0 {
		return nil
	}
	ctx := context.Background()
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := syncMissingCYBFindingsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// FindingIDByPublicID resolves a human-readable public finding ID to the
// standalone findings.id internal handle (case-insensitive).
func (d *DB) FindingIDByPublicID(publicID string) (int64, error) {
	var id int64
	err := d.QueryRow(`SELECT id FROM findings WHERE public_id=$1 COLLATE NOCASE`, strings.TrimSpace(publicID)).Scan(&id)
	return id, err
}
