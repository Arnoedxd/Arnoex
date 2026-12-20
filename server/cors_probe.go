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

type corsProbeResponse struct {
	Status       int    `json:"status,omitempty"`
	Size         int    `json:"size,omitempty"`
	AllowOrigin  string `json:"allow_origin,omitempty"`
	AllowCred    string `json:"allow_credentials,omitempty"`
	AllowMethods string `json:"allow_methods,omitempty"`
	AllowHeaders string `json:"allow_headers,omitempty"`
	Vary         string `json:"vary,omitempty"`
	Error        string `json:"error,omitempty"`
}

func (s *Server) corsProbeTool() einotool.BaseTool {
	return wrTool(
		"cors_probe",
		"常规任务专用的有界 CORS 配置探针：向单个外部授权 URL 发送带 Origin 的 GET 与 OPTIONS 预检，读取 Access-Control-Allow-Origin/Credentials/Methods/Headers 与 Vary，报告反射 Origin 或通配符/凭据组合信号；不跟随重定向、不包含内网能力。",
		objSchema(map[string]any{
			"url":     strParam("必填：目标 URL（http/https）"),
			"origin":  strParam("测试 Origin，默认 https://example.invalid"),
			"headers": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加请求头"},
		}, "url"),
		func(ctx context.Context, in json.RawMessage) (string, error) {
			var req struct {
				URL     string            `json:"url"`
				Origin  string            `json:"origin"`
				Headers map[string]string `json:"headers"`
			}
			if err := json.Unmarshal(in, &req); err != nil {
				return toolErr("参数 JSON 无效: " + err.Error())
			}
			u, err := url.Parse(strings.TrimSpace(req.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return toolErr("url 必须是带 http/https 的完整 URL")
			}
			req.Origin = strings.TrimSpace(req.Origin)
			if req.Origin == "" {
				req.Origin = "https://example.invalid"
			}
			if _, err := url.ParseRequestURI(req.Origin); err != nil {
				return toolErr("origin 必须是合法 URI")
			}
			client := &http.Client{
				Timeout: 8 * time.Second,
				Transport: &http.Transport{
					Proxy: nil, DisableKeepAlives: true,
					TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
				},
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			}
			send := func(method string, preflight bool) corsProbeResponse {
				hr, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
				if err != nil {
					return corsProbeResponse{Error: err.Error()}
				}
				hr.Header.Set("Origin", req.Origin)
				if preflight {
					hr.Header.Set("Access-Control-Request-Method", http.MethodGet)
					hr.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
				}
				for k, v := range req.Headers {
					if strings.TrimSpace(k) != "" {
						hr.Header.Set(k, v)
					}
				}
				if hr.Header.Get("User-Agent") == "" {
					hr.Header.Set("User-Agent", "ARNOEX-CORS-Probe/1.0 (authorized external surface verification)")
				}
				resp, err := client.Do(hr)
				if err != nil {
					return corsProbeResponse{Error: err.Error()}
				}
				defer resp.Body.Close()
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
				return corsProbeResponse{
					Status: resp.StatusCode, Size: len(raw),
					AllowOrigin:  resp.Header.Get("Access-Control-Allow-Origin"),
					AllowCred:    resp.Header.Get("Access-Control-Allow-Credentials"),
					AllowMethods: resp.Header.Get("Access-Control-Allow-Methods"),
					AllowHeaders: resp.Header.Get("Access-Control-Allow-Headers"),
					Vary:         resp.Header.Get("Vary"),
				}
			}
			simple := send(http.MethodGet, false)
			if simple.Error != "" {
				return toolErr("CORS GET 请求失败: " + simple.Error)
			}
			preflight := send(http.MethodOptions, true)
			if preflight.Error != "" {
				return toolErr("CORS OPTIONS 请求失败: " + preflight.Error)
			}
			reasons := []string{}
			for _, pair := range []struct {
				name string
				res  corsProbeResponse
			}{{"simple", simple}, {"preflight", preflight}} {
				acao := strings.TrimSpace(pair.res.AllowOrigin)
				if acao == "*" {
					reasons = append(reasons, pair.name+":wildcard_origin")
				}
				if acao == req.Origin {
					reasons = append(reasons, pair.name+":reflected_origin")
				}
				if acao != "" && strings.EqualFold(strings.TrimSpace(pair.res.AllowCred), "true") {
					if acao == "*" {
						reasons = append(reasons, pair.name+":credentials_with_wildcard")
					} else if acao == req.Origin {
						reasons = append(reasons, pair.name+":credentials_with_reflected")
					}
				}
			}
			return jsonResult(map[string]any{
				"tool": "cors_probe", "url": req.URL, "origin": req.Origin,
				"simple": simple, "preflight": preflight,
				"signal": len(reasons) > 0, "signal_reasons": reasons,
				"risk_summary": probeRiskSummary(len(reasons) > 0, "medium", reasons),
				"notes":        "仅发送两条带 Origin 的 GET/OPTIONS 请求；反射 Origin 或 *+credentials 组合可能代表宽松 CORS 配置，需要人工复核。",
			})
		},
	)
}
