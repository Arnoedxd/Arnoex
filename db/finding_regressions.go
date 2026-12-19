package db

// 确定性回归库（移植自 Pojun/db/finding_regressions.go，适配本地 SQLite 结构）。
//
// 要解决的问题：漏洞报完之后，"还能不能复现"完全靠人重跑整个任务。一条 finding
// 一旦复现不了，就既无法交付、也无法判断是修了还是当初就报错了。
//
// 做法：从这条 finding 已经绑定的 proof 流量里，自动抽出一条**可判定断言**的 spec
// （状态码 / 响应体 token / 与 baseline 的差异），之后重放同一请求即可给出
// reproduced / fixed / inconclusive 的确定结论。
//
// 安全取舍：
//   - 请求头与正文**不落库**（可能含 Cookie、Authorization、凭据），只存
//     snapshot_id 与断言；重放时从 traffic_evidence_snapshots 取原文；
//   - 流量被清理后返回 not_replayable，绝不用过期配置猜结论；
//   - 没有 proof 流量就不生成 spec，不造假条目。

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
)

// FindingRegression 是一条漏洞的确定性回归 spec。
type FindingRegression struct {
	ID               int64      `json:"id,string"`
	FindingID        int64      `json:"finding_id,string"`
	TaskID           int64      `json:"task_id,string,omitempty"`
	VulnClass        string     `json:"vulnclass"`
	BaselineSnapshot string     `json:"baseline_snapshot_id,omitempty"`
	ProofSnapshot    string     `json:"proof_snapshot_id"`
	Method           string     `json:"method"`
	URL              string     `json:"url"`
	Assertion        string     `json:"assertion"`
	ExpectedStatus   int        `json:"expected_status"`
	Token            string     `json:"token,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	LastCheckedAt    *time.Time `json:"last_checked_at,omitempty"`
	LastVerdict      string     `json:"last_verdict,omitempty"`
	LastNote         string     `json:"last_note,omitempty"`
}

// regressionTokenRe 从 evidence 里识别显式断言：`validate:<token>:pass`。
// 让 agent 能主动指定"重放时响应体必须出现这个 token"，比只看状态码可靠得多。
var regressionTokenRe = regexp.MustCompile(`validate:([A-Za-z0-9_-]{8,128}):pass`)

// 断言类型。
const (
	RegressionAssertStatus = "status"
	RegressionAssertToken  = "token"
	RegressionAssertDiff   = "diff"
)

// 判定结论。
const (
	RegressionReproduced    = "reproduced"
	RegressionFixed         = "fixed"
	RegressionInconclusive  = "inconclusive"
	RegressionNotReplayable = "not_replayable"
)

// UpsertFindingRegressionTx 在同一条事务里为 finding 建立/刷新回归 spec。
// 与漏洞、流量绑定同事务提交，保证"已入库的漏洞如果有可回放的 proof，就一定有 spec"。
func UpsertFindingRegressionTx(tx *sql.Tx, findingID int64, in RecordFindingInput, prepared []PreparedTrafficEvidence) error {
	if tx == nil || findingID <= 0 || len(prepared) == 0 {
		return nil
	}
	var baseline, proof *PreparedTrafficEvidence
	for i := range prepared {
		switch prepared[i].Ref.Role {
		case "proof", "verification":
			if proof == nil {
				proof = &prepared[i]
			}
		case "baseline":
			if baseline == nil {
				baseline = &prepared[i]
			}
		}
	}
	// 没有可回放的 proof 流量：不生成 spec（宁缺勿假）。
	if proof == nil || strings.TrimSpace(proof.Snapshot.URL) == "" {
		return nil
	}

	assertion, token := RegressionAssertStatus, ""
	if m := regressionTokenRe.FindStringSubmatch(in.Evidence); len(m) == 2 {
		assertion, token = RegressionAssertToken, m[1]
	} else if baseline != nil {
		// 有 baseline 就说明这是一次对照实验（越权/双身份/差异型），用 diff 更有判别力。
		assertion = RegressionAssertDiff
	}

	method := strings.ToUpper(strings.TrimSpace(proof.Snapshot.Method))
	if method == "" {
		method = "GET"
	}
	baselineID := ""
	if baseline != nil {
		baselineID = baseline.Snapshot.ID
	}
	_, err := tx.Exec(`
INSERT INTO finding_regressions(
  finding_id, task_id, vulnclass, baseline_snapshot_id, proof_snapshot_id,
  method, url, assertion, expected_status, token)
VALUES($1,NULLIF($2,0),$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT(finding_id) DO UPDATE SET
  task_id=EXCLUDED.task_id, vulnclass=EXCLUDED.vulnclass,
  baseline_snapshot_id=EXCLUDED.baseline_snapshot_id,
  proof_snapshot_id=EXCLUDED.proof_snapshot_id,
  method=EXCLUDED.method, url=EXCLUDED.url, assertion=EXCLUDED.assertion,
  expected_status=EXCLUDED.expected_status, token=EXCLUDED.token,
  created_at=strftime('%Y-%m-%d %H:%M:%f','now') || '000000+00:00',
  last_checked_at=NULL, last_verdict='', last_note=''`,
		findingID, in.TaskID, in.VulnClass, baselineID, proof.Snapshot.ID,
		method, strings.TrimSpace(proof.Snapshot.URL), assertion, proof.Snapshot.Status, token)
	return err
}

const findingRegressionCols = `id, finding_id, COALESCE(task_id,0), vulnclass,
baseline_snapshot_id, proof_snapshot_id, method, url, assertion, expected_status, token,
created_at, last_checked_at, last_verdict, last_note`

func scanFindingRegression(row interface{ Scan(...any) error }) (*FindingRegression, error) {
	var r FindingRegression
	var checked sql.NullTime
	if err := row.Scan(&r.ID, &r.FindingID, &r.TaskID, &r.VulnClass,
		&r.BaselineSnapshot, &r.ProofSnapshot, &r.Method, &r.URL, &r.Assertion,
		&r.ExpectedStatus, &r.Token, &r.CreatedAt, &checked, &r.LastVerdict, &r.LastNote); err != nil {
		return nil, err
	}
	if checked.Valid {
		t := checked.Time
		r.LastCheckedAt = &t
	}
	return &r, nil
}

// GetFindingRegression 返回该漏洞的 spec；没有 spec 时返回 nil, nil。
func (d *DB) GetFindingRegression(findingID int64) (*FindingRegression, error) {
	r, err := scanFindingRegression(d.QueryRow(
		`SELECT `+findingRegressionCols+` FROM finding_regressions WHERE finding_id=$1`, findingID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

// ListFindingRegressions 给任务级页面/报告用。
func (d *DB) ListFindingRegressions(taskID int64, limit int) ([]*FindingRegression, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := d.Query(`SELECT `+findingRegressionCols+` FROM finding_regressions
WHERE task_id=$1 ORDER BY id DESC LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*FindingRegression{}
	for rows.Next() {
		r, err := scanFindingRegression(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// BackfillFindingRegressions 为**已存在**的漏洞补建回归 spec。
//
// 为什么需要：spec 是在 RecordFindingTx 里随漏洞一起生成的，所以升级前入库的漏洞
// 一条 spec 都没有——但它们绑定的 proof 流量还在库里，完全可回放。升级后跑一次
// 就能把这些历史漏洞纳入确定性回归，而不是只对新漏洞生效。
//
// 幂等：已存在 spec 的 finding 直接跳过（不覆盖人工调过的断言）。返回新建条数。
func (d *DB) BackfillFindingRegressions() (int, error) {
	rows, err := d.Query(`
SELECT f.id, COALESCE(f.task_id,0), f.vulnclass, f.evidence
FROM findings f
WHERE EXISTS (
    SELECT 1 FROM finding_traffic_bindings b
    WHERE b.finding_id = f.id AND b.role IN ('proof','verification')
)
AND NOT EXISTS (SELECT 1 FROM finding_regressions r WHERE r.finding_id = f.id)`)
	if err != nil {
		return 0, err
	}
	type row struct {
		id, taskID      int64
		vulnclass, evid string
	}
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.taskID, &r.vulnclass, &r.evid); err != nil {
			rows.Close()
			return 0, err
		}
		pending = append(pending, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	created := 0
	for _, r := range pending {
		prepared, err := d.preparedEvidenceForFinding(r.id)
		if err != nil {
			return created, err
		}
		if len(prepared) == 0 {
			continue
		}
		var made bool
		err = d.WithEvidenceTx(context.Background(), func(tx *sql.Tx) error {
			before, err := d.GetFindingRegression(r.id)
			if err != nil {
				return err
			}
			if before != nil {
				return nil
			}
			in := RecordFindingInput{TaskID: r.taskID, VulnClass: r.vulnclass, Evidence: r.evid}
			if err := UpsertFindingRegressionTx(tx, r.id, in, prepared); err != nil {
				return err
			}
			made = true
			return nil
		})
		if err != nil {
			return created, err
		}
		if made {
			created++
		}
	}
	return created, nil
}

// preparedEvidenceForFinding 把一条漏洞已绑定的流量还原成 PreparedTrafficEvidence，
// 供 BackfillFindingRegressions 复用同一套断言抽取逻辑（快照正文按需从
// traffic_evidence_snapshots 读）。
func (d *DB) preparedEvidenceForFinding(findingID int64) ([]PreparedTrafficEvidence, error) {
	rows, err := d.Query(`
SELECT b.role, b.note, s.id, s.url, s.method, s.status
FROM finding_traffic_bindings b
JOIN traffic_evidence_snapshots s ON s.id = b.snapshot_id
WHERE b.finding_id = $1
ORDER BY b.position`, findingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PreparedTrafficEvidence{}
	for rows.Next() {
		var role, note string
		var snap TrafficEvidenceSnapshot
		if err := rows.Scan(&role, &note, &snap.ID, &snap.URL, &snap.Method, &snap.Status); err != nil {
			return nil, err
		}
		out = append(out, PreparedTrafficEvidence{
			Ref:      TrafficRef{TrafficID: snap.SourceTrafficID, Role: role, Note: note},
			Snapshot: snap,
		})
	}
	return out, rows.Err()
}

// RecordFindingRegressionResult 保存最近一次重放的判定。
func (d *DB) RecordFindingRegressionResult(findingID int64, verdict, note string) error {
	_, err := d.Exec(`UPDATE finding_regressions
SET last_checked_at=strftime('%Y-%m-%d %H:%M:%f','now') || '000000+00:00', last_verdict=$2, last_note=$3
WHERE finding_id=$1`, findingID, verdict, note)
	return err
}

// MarkFindingRegressionNotReplayable 记录"当前无法回放"及其原因（例如流量被清理）。
// 它绝不伪造判定结论。
func MarkFindingRegressionNotReplayable(ctx context.Context, tx *sql.Tx, findingID int64, note string) error {
	if tx == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE finding_regressions
SET last_checked_at=strftime('%Y-%m-%d %H:%M:%f','now') || '000000+00:00',
last_verdict='`+RegressionNotReplayable+`', last_note=$2 WHERE finding_id=$1`, findingID, note)
	return err
}
