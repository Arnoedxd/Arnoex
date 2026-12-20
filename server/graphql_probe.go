package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	einotool "github.com/cloudwego/eino/components/tool"
)

type graphqlProbeResult struct {
	Status   int    `json:"status,omitempty"`
	Size     int    `json:"size,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	HasData  bool   `json:"has_data,omitempty"`
	HasError bool   `json:"has_errors,omitempty"`
	Error    string `json:"error,omitempty"`
}

func (s *Server) graphqlProbeTool() einotool.BaseTool {
	return wrTool(
		"graphql_probe",
		"常规任务专用的有界 GraphQL 校验探针：向单个外部授权 URL 发送 POST JSON，先探测 { __typename }，再发送带类型的 __schema 内省查询；比较状态、长度、响应哈希并报告是否暴露 introspection 与类型数量。不执行 mutation、不包含内网能力。",
		objSchema(map[string]any{
			"url":     strParam("必填：GraphQL 端点 URL（http/https）"),
			"headers": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加请求头"},
		}, "url"),
		func(ctx context.Context, in json.RawMessage) (string, error) {
			var req struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			}
			if err := json.Unmarshal(in, &req); err != nil {
				return toolErr("参数 JSON 无效: " + err.Error())
			}
			u, err := url.Parse(strings.TrimSpace(req.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return toolErr("url 必须是带 http/https 的完整 URL")
			}
			client := &http.Client{
				Timeout: 8 * time.Second,
				Transport: &http.Transport{
					Proxy: nil, DisableKeepAlives: true,
					TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
				},
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			}
			send := func(query string) (graphqlProbeResult, map[string]any, error) {
				body, _ := json.Marshal(map[string]any{"query": query})
				hr, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(string(body)))
				if err != nil {
					return graphqlProbeResult{}, nil, err
				}
				hr.Header.Set("Content-Type", "application/json")
				for k, v := range req.Headers {
					if strings.TrimSpace(k) != "" {
						hr.Header.Set(k, v)
					}
				}
				if hr.Header.Get("User-Agent") == "" {
					hr.Header.Set("User-Agent", "ARNOEX-GraphQL-Probe/1.0 (authorized external surface verification)")
				}
				resp, err := client.Do(hr)
				if err != nil {
					return graphqlProbeResult{}, nil, err
				}
				defer resp.Body.Close()
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
				sum := sha256.Sum256(raw)
				res := graphqlProbeResult{Status: resp.StatusCode, Size: len(raw), SHA256: hex.EncodeToString(sum[:])}
				var decoded map[string]any
				if json.Unmarshal(raw, &decoded) == nil {
					if _, ok := decoded["data"]; ok {
						res.HasData = true
					}
					if e, ok := decoded["errors"].([]any); ok && len(e) > 0 {
						res.HasError = true
					}
					return res, decoded, nil
				}
				return res, nil, nil
			}
			base, _, err := send("{ __typename }")
			if err != nil {
				return toolErr("typename 基线请求失败: " + err.Error())
			}
			introspectionQuery := `{ __schema { queryType { name } mutationType { name } types { name kind } } }`
			intro, decoded, err := send(introspectionQuery)
			if err != nil {
				return toolErr("introspection 请求失败: " + err.Error())
			}
			exposed := false
			typeCount := 0
			if decoded != nil {
				if data, ok := decoded["data"].(map[string]any); ok {
					if schema, ok := data["__schema"].(map[string]any); ok && schema != nil {
						exposed = true
						if types, ok := schema["types"].([]any); ok {
							typeCount = len(types)
						}
					}
				}
			}
			graphqlReasons := []string{}
			if exposed {
				graphqlReasons = append(graphqlReasons, "introspection_exposed")
			}
			return jsonResult(map[string]any{
				"tool": "graphql_probe", "url": req.URL,
				"typename_baseline": base, "introspection": intro,
				"introspection_exposed": exposed, "type_count": typeCount,
				"signal":       exposed,
				"risk_summary": probeRiskSummary(exposed, "medium", graphqlReasons),
				"notes":        "仅发送 __typename 与只读 introspection 查询，未执行 mutation 或数据修改；introspection_exposed 仅表示响应含 data.__schema。",
			})
		},
	)
}
