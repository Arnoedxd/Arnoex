package server

// 确定性回归的 HTTP 入口（移植自 Pojun 的 finding_regressions 能力）。
//
// 与既有的 finding_retests 的区别：
//   - retests 是"起一个会话让 agent 重新测一遍"，成本高、结论是模型给的；
//   - 回归是"按已登记的 proof 请求重放一次 + 断言比对"，秒级、结论是确定性的。
//
// 两者互补：先用回归快速判定，回归给不出结论（带 body 的请求、目标不可达）时
// 再走人工/agent 复测。

import (
	"net/http"
)

// listFindingRegressions 返回某任务下所有回归 spec。
func (s *Server) listFindingRegressions(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID := int64(queryInt(r, "task_id", 0))
	if taskID <= 0 {
		writeErr(w, 400, "task_id 无效")
		return
	}
	items, err := pg.ListFindingRegressions(taskID, 500)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"regressions": items})
}

// getFindingRegression 返回单条漏洞的回归 spec（没有则 404）。
func (s *Server) getFindingRegression(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad finding id")
		return
	}
	spec, err := pg.GetFindingRegression(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if spec == nil {
		writeErr(w, 404, "该漏洞没有确定性回归 spec（缺少 proof 流量或尚未生成）")
		return
	}
	writeJSON(w, 200, spec)
}

// replayFindingRegression 重放一次并返回判定。
//
// 这是一次真实的出网请求：判定结论（reproduced/fixed/inconclusive/not_replayable）
// 会写回 finding_regressions，页面与报告据此展示"这条漏洞还能不能复现"。
func (s *Server) replayFindingRegression(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad finding id")
		return
	}
	res, err := pg.ReplayFindingRegression(r.Context(), id, nil)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

// replayTaskRegressions 批量重放某任务下所有**可自动重放**的 spec。
//
// 只挑"无请求体"的那些（带 body 的快照存不了请求体，见 db 注释），逐条重放并
// 汇总判定。单条失败不影响其余条目——批量回归最忌讳一条超时把整轮拖死。
func (s *Server) replayTaskRegressions(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID := int64(queryInt(r, "task_id", 0))
	if taskID <= 0 {
		writeErr(w, 400, "task_id 无效")
		return
	}
	specs, err := pg.ListReplayableRegressions(taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	type item struct {
		FindingID int64  `json:"finding_id,string"`
		Verdict   string `json:"verdict"`
		Note      string `json:"note,omitempty"`
		Status    int    `json:"status,omitempty"`
		Error     string `json:"error,omitempty"`
	}
	out := make([]item, 0, len(specs))
	counts := map[string]int{}
	for _, sp := range specs {
		res, err := pg.ReplayFindingRegression(r.Context(), sp.FindingID, nil)
		if err != nil {
			out = append(out, item{FindingID: sp.FindingID, Error: err.Error()})
			counts["error"]++
			continue
		}
		out = append(out, item{FindingID: res.FindingID, Verdict: res.Verdict, Note: res.Note, Status: res.Status})
		counts[res.Verdict]++
	}
	writeJSON(w, 200, map[string]any{
		"task_id":   taskID,
		"total":     len(specs),
		"counts":    counts,
		"regressed": out,
	})
}
