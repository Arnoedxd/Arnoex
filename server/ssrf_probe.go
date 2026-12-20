package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	einotool "github.com/cloudwego/eino/components/tool"
)

type ssrfProbeRequest struct {
	URL        string            `json:"url"`
	Method     string            `json:"method"`
	Param      string            `json:"param"`
	Baseline   string            `json:"baseline_value"`
	Headers    map[string]string `json:"headers"`
	MaxTargets int               `json:"max_targets"`
}

type ssrfProbeResult struct {
	Name         string   `json:"name"`
	Target       string   `json:"target"`
	Status       int      `json:"status"`
	Size         int      `json:"size"`
	SHA256       string   `json:"sha256"`
	Changed      bool     `json:"changed_from_baseline"`
	Signal       bool     `json:"signal"`
	SignalReason string   `json:"signal_reason,omitempty"`
	Markers      []string `json:"markers,omitempty"`
	Error        string   `json:"error,omitempty"`
	BodyPreview  string   `json:"body_preview,omitempty"`
}

type ssrfProbeCandidate struct {
	Name   string
	Target string
}

var ssrfProbeCandidates = []ssrfProbeCandidate{
	{Name: "loopback_v4", Target: "http://127.0.0.1/"},
	{Name: "loopback_v6", Target: "http://[::1]/"},
	{Name: "cloud_metadata", Target: "http://169.254.169.254/latest/meta-data/"},
	{Name: "cloud_metadata_credentials", Target: "http://169.254.169.254/latest/meta-data/iam/security-credentials/"},
	{Name: "private_10", Target: "http://10.0.0.1/"},
	{Name: "private_172", Target: "http://172.16.0.1/"},
	{Name: "private_192", Target: "http://192.168.0.1/"},
	{Name: "file_scheme", Target: "file:///etc/passwd"},
}

func ssrfProbeMarkers(body string) []string {
	low := strings.ToLower(body)
	var out []string
	for _, m := range []string{
		"ami-id", "iam/security-credentials", "instance-identity", "instance-id",
		"root:x:0:0", "localhost", "169.254.169.254", "metadata",
	} {
		if strings.Contains(low, m) {
			out = append(out, m)
		}
	}
	return out
}

func ssrfProbeSend(ctx context.Context, req ssrfProbeRequest, method, param, target string, client *http.Client) (ssrfProbeResult, error) {
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ssrfProbeResult{}, fmt.Errorf("url 必须是带 http/https 的完整 URL")
	}
	var body string
	if method == http.MethodGet || method == http.MethodHead {
		q := u.Query()
		q.Set(param, target)
		u.RawQuery = q.Encode()
	} else {
		body = url.Values{param: {target}}.Encode()
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, u.String(), strings.NewReader(body))
	if err != nil {
		return ssrfProbeResult{}, err
	}
	for k, v := range req.Headers {
		if strings.TrimSpace(k) != "" {
			httpReq.Header.Set(k, v)
		}
	}
	if httpReq.Header.Get("User-Agent") == "" {
		httpReq.Header.Set("User-Agent", "ARNOEX-SSRF-Probe/1.0 (authorized external surface verification)")
	}
	if body != "" && httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return ssrfProbeResult{Target: target, Error: err.Error()}, nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	sum := sha256.Sum256(raw)
	out := ssrfProbeResult{
		Target: target, Status: resp.StatusCode, Size: len(raw),
		SHA256: hex.EncodeToString(sum[:]), Markers: ssrfProbeMarkers(string(raw)),
	}
	preview := strings.TrimSpace(string(raw))
	if len(preview) > 300 {
		preview = preview[:300] + "…"
	}
	out.BodyPreview = preview
	return out, nil
}

func (s *Server) ssrfProbeTool() einotool.BaseTool {
	return wrTool(
		"ssrf_probe",
		"对外部授权 Web/API 的参数做 SSRF 差分验证（常规任务专用）：将同一端点参数分别设置为一组受限的回环/云元数据/私网目标，与基线目标响应做状态码、长度、正文哈希和特征词比较。差分只作为调查线索，不代表漏洞已确认。",
		objSchema(map[string]any{
			"url":            strParam("必填：接收 URL 参数的外部授权端点（完整 http/https URL）"),
			"method":         strParam("HTTP 方法，默认 GET；PUT/POST 作为表单提交"),
			"param":          strParam("承载目标的参数名，默认 url"),
			"baseline_value": strParam("基线目标值，默认 http://example.invalid/"),
			"headers":        map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加请求头"},
			"max_targets":    map[string]any{"type": "integer", "description": "最多测试的目标数量，默认 6，最大 8", "minimum": 1, "maximum": 8},
		}, "url"),
		func(ctx context.Context, in json.RawMessage) (string, error) {
			var req ssrfProbeRequest
			if err := json.Unmarshal(in, &req); err != nil {
				return toolErr("参数 JSON 无效: " + err.Error())
			}
			if strings.TrimSpace(req.URL) == "" {
				return toolErr("url 为必填")
			}
			req.Method = strings.ToUpper(strings.TrimSpace(req.Method))
			if req.Method == "" {
				req.Method = http.MethodGet
			}
			if req.Param = strings.TrimSpace(req.Param); req.Param == "" {
				req.Param = "url"
			}
			if req.Baseline = strings.TrimSpace(req.Baseline); req.Baseline == "" {
				req.Baseline = "http://example.invalid/"
			}
			if req.MaxTargets <= 0 {
				req.MaxTargets = 6
			}
			if req.MaxTargets > len(ssrfProbeCandidates) {
				req.MaxTargets = len(ssrfProbeCandidates)
			}
			client := &http.Client{
				Timeout: 8 * time.Second,
				Transport: &http.Transport{
					Proxy:                 nil,
					DisableKeepAlives:     true,
					TLSHandshakeTimeout:   5 * time.Second,
					ResponseHeaderTimeout: 5 * time.Second,
				},
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			}
			baseline, err := ssrfProbeSend(ctx, req, req.Method, req.Param, req.Baseline, client)
			if err != nil {
				return toolErr(err.Error())
			}
			results := make([]ssrfProbeResult, 0, req.MaxTargets)
			attempts := 1
			for _, cand := range ssrfProbeCandidates {
				if len(results) >= req.MaxTargets {
					break
				}
				attempts++
				res, sendErr := ssrfProbeSend(ctx, req, req.Method, req.Param, cand.Target, client)
				if sendErr != nil {
					return toolErr(sendErr.Error())
				}
				res.Name = cand.Name
				res.Changed = res.Error == "" && (res.Status != baseline.Status || res.Size != baseline.Size || res.SHA256 != baseline.SHA256)
				if res.Changed {
					switch {
					case len(res.Markers) > 0:
						res.Signal = true
						res.SignalReason = "响应包含受限目标特征词: " + strings.Join(res.Markers, ",")
					case res.Status >= 200 && res.Status < 400 && baseline.Status >= 400:
						res.Signal = true
						res.SignalReason = "基线被拒绝而候选目标返回成功状态"
					}
				}
				results = append(results, res)
			}
			baseline.Name = "baseline"
			ssrfSignal := false
			ssrfReasons := []string{}
			for _, r := range results {
				if r.Signal {
					ssrfSignal = true
					ssrfReasons = append(ssrfReasons, r.Name+":"+r.SignalReason)
				}
			}
			return jsonResult(map[string]any{
				"tool": "ssrf_probe", "method": req.Method, "url": req.URL, "param": req.Param,
				"attempts": attempts, "baseline": baseline, "candidates": results,
				"risk_summary": probeRiskSummary(ssrfSignal, "high", ssrfReasons),
				"notes":        "所有候选请求只发往授权端点；差分与特征词命中只能作为调查线索，需结合服务端行为和人工复核确认。",
			})
		},
	)
}
