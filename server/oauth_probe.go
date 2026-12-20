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

type oauthProbeVariant struct {
	Label        string   `json:"label"`
	RedirectURI  string   `json:"redirect_uri"`
	Status       int      `json:"status,omitempty"`
	Location     string   `json:"location,omitempty"`
	ResolvedHost string   `json:"resolved_host,omitempty"`
	BodySize     int      `json:"body_size,omitempty"`
	Signal       bool     `json:"signal,omitempty"`
	Reasons      []string `json:"reasons,omitempty"`
	Error        string   `json:"error,omitempty"`
}

func (s *Server) oauthProbeTool() einotool.BaseTool {
	return wrTool(
		"oauth_probe",
		"常规任务专用的有界 OAuth 授权端点探测：构造 response_type/client_id/scope/state 与 attacker redirect_uri，分别测试直接值与追加查询参数值，不跟随重定向，比较 Location 目标主机与响应正文是否指向攻击者域名；不包含内网能力。",
		objSchema(map[string]any{
			"url":           strParam("必填：OAuth 授权端点 URL（http/https）"),
			"client_id":     strParam("可选：client_id"),
			"redirect_uri":  strParam("测试 redirect_uri，默认 https://example.invalid/callback"),
			"response_type": strParam("response_type，默认 code"),
			"scope":         strParam("可选：scope"),
			"state":         strParam("可选：state"),
			"headers":       map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加请求头"},
		}, "url"),
		func(ctx context.Context, in json.RawMessage) (string, error) {
			var req struct {
				URL          string            `json:"url"`
				ClientID     string            `json:"client_id"`
				RedirectURI  string            `json:"redirect_uri"`
				ResponseType string            `json:"response_type"`
				Scope        string            `json:"scope"`
				State        string            `json:"state"`
				Headers      map[string]string `json:"headers"`
			}
			if err := json.Unmarshal(in, &req); err != nil {
				return toolErr("参数 JSON 无效: " + err.Error())
			}
			base, err := url.Parse(strings.TrimSpace(req.URL))
			if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
				return toolErr("url 必须是带 http/https 的完整 URL")
			}
			req.RedirectURI = strings.TrimSpace(req.RedirectURI)
			if req.RedirectURI == "" {
				req.RedirectURI = "https://example.invalid/callback"
			}
			attacker, err := url.Parse(req.RedirectURI)
			if err != nil || attacker.Host == "" || (attacker.Scheme != "http" && attacker.Scheme != "https") {
				return toolErr("redirect_uri 必须是带主机名的 http/https URL")
			}
			attackerHost := hostWithoutDefaultPort(attacker)
			req.ResponseType = strings.TrimSpace(req.ResponseType)
			if req.ResponseType == "" {
				req.ResponseType = "code"
			}
			variants := []oauthProbeVariant{
				{Label: "direct", RedirectURI: req.RedirectURI},
				{Label: "redirect_with_query", RedirectURI: req.RedirectURI + "?oauth_probe=1"},
			}
			client := &http.Client{
				Timeout: 8 * time.Second,
				Transport: &http.Transport{
					Proxy: nil, DisableKeepAlives: true,
					TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
				},
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			}
			out := make([]oauthProbeVariant, 0, len(variants))
			anySignal := false
			for _, v := range variants {
				target := *base
				q := target.Query()
				q.Set("response_type", req.ResponseType)
				q.Set("redirect_uri", v.RedirectURI)
				if strings.TrimSpace(req.ClientID) != "" {
					q.Set("client_id", strings.TrimSpace(req.ClientID))
				}
				if strings.TrimSpace(req.Scope) != "" {
					q.Set("scope", strings.TrimSpace(req.Scope))
				}
				if strings.TrimSpace(req.State) != "" {
					q.Set("state", strings.TrimSpace(req.State))
				}
				target.RawQuery = q.Encode()
				hr, rerr := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
				if rerr != nil {
					v.Error = rerr.Error()
					out = append(out, v)
					continue
				}
				for k, val := range req.Headers {
					if strings.TrimSpace(k) != "" {
						hr.Header.Set(k, val)
					}
				}
				if hr.Header.Get("User-Agent") == "" {
					hr.Header.Set("User-Agent", "ARNOEX-OAuth-Probe/1.0 (authorized external surface verification)")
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
						if v.ResolvedHost == attackerHost {
							v.Reasons = append(v.Reasons, "redirect_host_matches_attacker")
						}
					}
				}
				if strings.Contains(string(raw), attackerHost) {
					v.Reasons = append(v.Reasons, "body_contains_attacker_host")
				}
				if len(v.Reasons) > 0 {
					v.Signal = true
					anySignal = true
				}
				out = append(out, v)
			}
			oauthReasons := []string{}
			if anySignal {
				oauthReasons = append(oauthReasons, "oauth_redirect_signal")
			}
			return jsonResult(map[string]any{
				"tool": "oauth_probe", "url": req.URL, "client_id": req.ClientID,
				"redirect_uri": req.RedirectURI, "attacker_host": attackerHost,
				"attempted": len(out), "variants": out, "signal": anySignal,
				"risk_summary": probeRiskSummary(anySignal, "high", oauthReasons),
				"notes":        "仅发送两条 OAuth 授权 GET 请求（不跟随跳转、不提交授权/同意）；重定向到攻击者主机或正文含攻击者主机时标记 signal，需要人工复核 redirect_uri 校验逻辑。",
			})
		},
	)
}
