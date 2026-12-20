package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	einotool "github.com/cloudwego/eino/components/tool"
)

type openRedirectVariant struct {
	Label        string   `json:"label"`
	Value        string   `json:"value"`
	Status       int      `json:"status,omitempty"`
	Location     string   `json:"location,omitempty"`
	ResolvedHost string   `json:"resolved_host,omitempty"`
	BodySize     int      `json:"body_size,omitempty"`
	Signal       bool     `json:"signal,omitempty"`
	Reasons      []string `json:"reasons,omitempty"`
	Error        string   `json:"error,omitempty"`
}

func hostWithoutDefaultPort(u *url.URL) string {
	if u == nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	return h
}

func (s *Server) openRedirectProbeTool() einotool.BaseTool {
	return wrTool(
		"open_redirect_probe",
		"常规任务专用的有界开放重定向探针：向单个外部授权 URL 的指定参数依次注入基线 /、绝对攻击者 URL、协议相对 // 形式和 URL 编码形式，不跟随重定向，比较 Location 目标主机与响应正文是否指向攻击者域名；不包含内网能力。",
		objSchema(map[string]any{
			"url":          strParam("必填：带重定向参数的完整 URL"),
			"param":        strParam("必填：重定向参数名，例如 next / redirect / url"),
			"attacker_url": strParam("测试目标 URL，默认 https://example.invalid/redirect-probe"),
			"method":       strParam("GET 或 POST，默认 GET；POST 使用 form 表单"),
			"headers":      map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加请求头"},
		}, "url", "param"),
		func(ctx context.Context, in json.RawMessage) (string, error) {
			var req struct {
				URL         string            `json:"url"`
				Param       string            `json:"param"`
				AttackerURL string            `json:"attacker_url"`
				Method      string            `json:"method"`
				Headers     map[string]string `json:"headers"`
			}
			if err := json.Unmarshal(in, &req); err != nil {
				return toolErr("参数 JSON 无效: " + err.Error())
			}
			base, err := url.Parse(strings.TrimSpace(req.URL))
			if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
				return toolErr("url 必须是带 http/https 的完整 URL")
			}
			req.Param = strings.TrimSpace(req.Param)
			if req.Param == "" {
				return toolErr("param 不能为空")
			}
			req.AttackerURL = strings.TrimSpace(req.AttackerURL)
			if req.AttackerURL == "" {
				req.AttackerURL = "https://example.invalid/redirect-probe"
			}
			attacker, err := url.Parse(req.AttackerURL)
			if err != nil || attacker.Host == "" || (attacker.Scheme != "http" && attacker.Scheme != "https") {
				return toolErr("attacker_url 必须是带主机名的 http/https URL")
			}
			attackerHost := hostWithoutDefaultPort(attacker)
			attackerPath := attacker.EscapedPath()
			if attackerPath == "" {
				attackerPath = "/"
			}
			req.Method = strings.ToUpper(strings.TrimSpace(req.Method))
			if req.Method == "" {
				req.Method = http.MethodGet
			}
			if req.Method != http.MethodGet && req.Method != http.MethodPost {
				return toolErr("method 只支持 GET 或 POST")
			}
			protoRelative := "//" + attacker.Host + attackerPath
			variants := []openRedirectVariant{
				{Label: "baseline", Value: "/"},
				{Label: "direct", Value: req.AttackerURL},
				{Label: "protocol_relative", Value: protoRelative},
				{Label: "encoded", Value: url.QueryEscape(req.AttackerURL)},
			}
			client := &http.Client{
				Timeout: 8 * time.Second,
				Transport: &http.Transport{
					Proxy: nil, DisableKeepAlives: true,
					TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
				},
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			}
			out := make([]openRedirectVariant, 0, len(variants))
			anySignal := false
			for _, v := range variants {
				target := *base
				var body string
				if req.Method == http.MethodGet {
					q := target.Query()
					q.Set(req.Param, v.Value)
					target.RawQuery = q.Encode()
				} else {
					q := url.Values{}
					q.Set(req.Param, v.Value)
					body = q.Encode()
				}
				hr, rerr := http.NewRequestWithContext(ctx, req.Method, target.String(), strings.NewReader(body))
				if rerr != nil {
					v.Error = rerr.Error()
					out = append(out, v)
					continue
				}
				if req.Method == http.MethodPost {
					hr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				}
				for k, val := range req.Headers {
					if strings.TrimSpace(k) != "" {
						hr.Header.Set(k, val)
					}
				}
				if hr.Header.Get("User-Agent") == "" {
					hr.Header.Set("User-Agent", "ARNOEX-OpenRedirect-Probe/1.0 (authorized external surface verification)")
				}
				resp, rerr := client.Do(hr)
				if rerr != nil {
					v.Error = rerr.Error()
					out = append(out, v)
					continue
				}
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
				resp.Body.Close()
				v.Status = resp.StatusCode
				v.BodySize = len(raw)
				loc := strings.TrimSpace(resp.Header.Get("Location"))
				v.Location = loc
				if loc != "" {
					if lu, lerr := url.Parse(loc); lerr == nil {
						resolved := base.ResolveReference(lu)
						v.ResolvedHost = hostWithoutDefaultPort(resolved)
						if v.Label != "baseline" && v.ResolvedHost == attackerHost {
							v.Reasons = append(v.Reasons, "redirect_host_matches_attacker")
						}
					}
				}
				if v.Label != "baseline" && strings.Contains(string(raw), attackerHost) {
					v.Reasons = append(v.Reasons, "body_contains_attacker_host")
				}
				if len(v.Reasons) > 0 {
					v.Signal = true
					anySignal = true
				}
				out = append(out, v)
			}
			redirectReasons := []string{}
			if anySignal {
				redirectReasons = append(redirectReasons, "external_redirect_signal")
			}
			return jsonResult(map[string]any{
				"tool": "open_redirect_probe", "url": req.URL, "param": req.Param,
				"attacker_url": req.AttackerURL, "attacker_host": attackerHost,
				"method": req.Method, "attempted": len(out), "variants": out,
				"signal":       anySignal,
				"risk_summary": probeRiskSummary(anySignal, "medium", redirectReasons),
				"notes":        "基线 / 仅作对照；重定向主机匹配攻击者主机或响应正文含攻击者主机时标记 signal，需人工复核该跳转是否受信任白名单约束。",
			})
		},
	)
}
