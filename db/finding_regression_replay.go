package db

// 回归 spec 的实际重放（把 finding_regressions 从"一张表"变成"能出结论的东西"）。
//
// 边界说明（重要）：
//   - traffic_evidence_snapshots 只存 req_head（请求头）与长度/哈希，**不存请求体**。
//     所以这里只能重放"无 body 的请求"（GET/HEAD/OPTIONS，或确实没有 body 的 POST）。
//     带 body 的请求返回 not_replayable 并写明原因，绝不用截断的 body 去猜结论。
//   - 判定口径：
//       status → 新响应状态码与 spec.expected_status 一致即 reproduced，否则 fixed；
//       token  → 新响应体里必须出现 spec.token；
//       diff   → 与 baseline 快照的 resp_hash 不同即 reproduced（对照实验仍成立）。
//   - 任何传输失败（DNS/连接/超时）都记 inconclusive，而不是"修好了"——目标不可达
//     不能证明漏洞被修复。

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// RegressionReplayResult 是一次重放的结论。
type RegressionReplayResult struct {
	FindingID int64  `json:"finding_id,string"`
	Verdict   string `json:"verdict"`
	Note      string `json:"note"`
	Status    int    `json:"status,omitempty"`
}

// maxReplayBody 限制重放时读取的响应体（够判 token 即可，不把大文件读进内存）。
const maxReplayBody = 1 << 20

// ReplayFindingRegression 按 spec 重放一次并写回判定。
//
// client 为 nil 时用默认客户端（带 15s 超时）。ctx 用于整体取消。
func (d *DB) ReplayFindingRegression(ctx context.Context, findingID int64, client *http.Client) (*RegressionReplayResult, error) {
	spec, err := d.GetFindingRegression(findingID)
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return nil, fmt.Errorf("漏洞 #%d 没有回归 spec（缺少 proof 流量或尚未生成）", findingID)
	}

	res := &RegressionReplayResult{FindingID: findingID}
	finish := func(verdict, note string) (*RegressionReplayResult, error) {
		res.Verdict, res.Note = verdict, note
		if err := d.RecordFindingRegressionResult(findingID, verdict, note); err != nil {
			return res, err
		}
		return res, nil
	}

	// 取 proof 快照的请求头；没有请求头或带 body 的一律不重放。
	reqHead, reqLen, baselineHash, err := d.snapshotReplayMaterial(spec)
	if err != nil {
		return finish(RegressionNotReplayable, "读取流量快照失败: "+err.Error())
	}
	if strings.TrimSpace(reqHead) == "" {
		return finish(RegressionNotReplayable, "快照里没有请求头原文，无法重建请求")
	}
	if reqLen > 0 && (spec.Method == http.MethodPost || spec.Method == http.MethodPut || spec.Method == http.MethodPatch) {
		return finish(RegressionNotReplayable,
			"该请求带请求体（"+strconv.Itoa(reqLen)+" 字节），快照只保存了请求头，无法原样重放；请在页面手工复测")
	}

	req, err := buildRequestFromHead(spec.Method, spec.URL, reqHead)
	if err != nil {
		return finish(RegressionNotReplayable, "请求头无法解析: "+err.Error())
	}

	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		// 传输失败不能等同于"修好了"。
		return finish(RegressionInconclusive, "重放请求失败（目标不可达或超时），不能据此判断漏洞是否修复: "+err.Error())
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxReplayBody))
	res.Status = resp.StatusCode

	switch spec.Assertion {
	case RegressionAssertToken:
		if spec.Token == "" {
			return finish(RegressionNotReplayable, "spec 断言为 token 但没有记录 token 值")
		}
		if bytes.Contains(body, []byte(spec.Token)) {
			return finish(RegressionReproduced, "响应体仍包含断言 token，漏洞可复现（status="+strconv.Itoa(resp.StatusCode)+"）")
		}
		return finish(RegressionFixed, "响应体已不含断言 token，漏洞疑似已修复（status="+strconv.Itoa(resp.StatusCode)+"）")
	case RegressionAssertDiff:
		sum := sha256.Sum256(body)
		nowHash := hex.EncodeToString(sum[:])
		if baselineHash != "" && nowHash == baselineHash {
			return finish(RegressionFixed, "响应与 baseline 一致（差异已消失），对照型漏洞疑似已修复")
		}
		if baselineHash == "" {
			return finish(RegressionInconclusive, "spec 断言为 diff 但没有 baseline 快照可比对")
		}
		return finish(RegressionReproduced, "响应仍与 baseline 不同，对照型漏洞可复现（status="+strconv.Itoa(resp.StatusCode)+"）")
	default: // status
		if spec.ExpectedStatus != 0 && resp.StatusCode == spec.ExpectedStatus {
			return finish(RegressionReproduced, "状态码仍为 "+strconv.Itoa(resp.StatusCode)+"，与登记时一致，漏洞可复现")
		}
		return finish(RegressionFixed, "状态码已由 "+strconv.Itoa(spec.ExpectedStatus)+" 变为 "+strconv.Itoa(resp.StatusCode)+"，漏洞疑似已修复")
	}
}

// snapshotReplayMaterial 取 proof 快照的请求头、请求体长度，以及 baseline 的响应哈希。
func (d *DB) snapshotReplayMaterial(spec *FindingRegression) (reqHead string, reqLen int, baselineHash string, err error) {
	err = d.QueryRow(`SELECT COALESCE(req_head,''), COALESCE(req_len,0)
FROM traffic_evidence_snapshots WHERE id=$1`, spec.ProofSnapshot).Scan(&reqHead, &reqLen)
	if err != nil {
		return "", 0, "", err
	}
	if spec.BaselineSnapshot != "" {
		_ = d.QueryRow(`SELECT COALESCE(resp_hash,'') FROM traffic_evidence_snapshots WHERE id=$1`,
			spec.BaselineSnapshot).Scan(&baselineHash)
	}
	return reqHead, reqLen, baselineHash, nil
}

// buildRequestFromHead 用快照里的原始请求行 + 头部重建一个 http.Request。
// 目标 URL 以 spec.URL 为准（快照的 Host 可能已被 CDN 改写）。
func buildRequestFromHead(method, rawURL, reqHead string) (*http.Request, error) {
	req, err := http.NewRequest(method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(strings.NewReader(reqHead))
	first := true
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if first { // 请求行，跳过（method/URL 已确定）
			first = false
			continue
		}
		if line == "" {
			break // 头部结束
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch strings.ToLower(k) {
		case "host", "content-length", "connection", "transfer-encoding":
			// Host 由 http.Request 按 URL 决定；长度/连接类头交给 Transport 处理。
			continue
		}
		req.Header.Set(k, v)
	}
	return req, sc.Err()
}

// ListReplayableRegressions 返回某任务下"可以自动重放"的 spec（无请求体的那些），
// 供批量回归入口使用。
func (d *DB) ListReplayableRegressions(taskID int64) ([]*FindingRegression, error) {
	all, err := d.ListFindingRegressions(taskID, 500)
	if err != nil {
		return nil, err
	}
	out := make([]*FindingRegression, 0, len(all))
	for _, r := range all {
		var reqLen int
		if err := d.QueryRow(`SELECT COALESCE(req_len,0) FROM traffic_evidence_snapshots WHERE id=$1`,
			r.ProofSnapshot).Scan(&reqLen); err != nil {
			continue
		}
		if reqLen > 0 && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch) {
			continue // 带 body，无法自动重放
		}
		out = append(out, r)
	}
	return out, nil
}
