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

type sqliProbeSpec struct {
	Label string
	Value string
}

type sqliProbeResult struct {
	Label         string   `json:"label"`
	Value         string   `json:"value"`
	Status        int      `json:"status,omitempty"`
	Size          int      `json:"size,omitempty"`
	SHA256        string   `json:"sha256,omitempty"`
	StatusChanged bool     `json:"status_changed,omitempty"`
	LengthDelta   int      `json:"length_delta,omitempty"`
	ErrorMarkers  []string `json:"error_markers,omitempty"`
	Error         string   `json:"error,omitempty"`
}

var sqliErrorMarkers = []string{
	"sql syntax", "sqlstate", "mysql", "mariadb", "sqlite", "postgresql", "postgres",
	"ora-", "oracle error", "unclosed quotation", "quoted string not properly terminated",
	"syntax error", "odbc", "jdbc", "sql exception", "数据库错误", "语法错误", "sql 错误",
}

func (s *Server) sqliProbeTool() einotool.BaseTool {
	return wrTool(
		"sqli_probe",
		"常规任务专用的有界 SQL 注入差分探针：对单个外部授权 URL 的指定参数发送基线与最多 8 个常见单引号/双引号/布尔/注释探针，比较状态码、长度、哈希、SQL 错误标记和布尔对差异；不执行数据提取、不写文件、不包含内网目标。",
		objSchema(map[string]any{
			"url":          strParam("必填：目标 URL（http/https）"),
			"method":       strParam("GET 或 POST，默认 GET"),
			"param":        strParam("必填：要测试的查询/表单参数名"),
			"base_value":   strParam("基线参数值，默认 1"),
			"content_type": strParam("POST 请求体格式：form（默认）或 json"),
			"inject_in":    strParam("注入位置：query / form / json / cookie / header；默认 GET=query、POST 按 content_type 选择"),
			"json_path":    strParam("可选：inject_in=json 时的嵌套字段路径，例如 user.id；为空则使用 param 顶层字段"),
			"extra_fields": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "POST 时附加表单字段"},
			"headers":      map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加请求头"},
			"max_payloads": map[string]any{"type": "integer", "description": "最多探针数，1-8，默认 6", "minimum": 1, "maximum": 8},
		}, "url", "param"),
		func(ctx context.Context, in json.RawMessage) (string, error) {
			var req struct {
				URL         string            `json:"url"`
				Method      string            `json:"method"`
				Param       string            `json:"param"`
				BaseValue   string            `json:"base_value"`
				ContentType string            `json:"content_type"`
				InjectIn    string            `json:"inject_in"`
				JSONPath    string            `json:"json_path"`
				ExtraFields map[string]string `json:"extra_fields"`
				Headers     map[string]string `json:"headers"`
				MaxPayloads int               `json:"max_payloads"`
			}
			if err := json.Unmarshal(in, &req); err != nil {
				return toolErr("参数 JSON 无效: " + err.Error())
			}
			req.URL = strings.TrimSpace(req.URL)
			u, err := url.Parse(req.URL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return toolErr("url 必须是带 http/https 的完整 URL")
			}
			req.Param = strings.TrimSpace(req.Param)
			if req.Param == "" {
				return toolErr("param 不能为空")
			}
			req.Method = strings.ToUpper(strings.TrimSpace(req.Method))
			if req.Method == "" {
				req.Method = http.MethodGet
			}
			if req.Method != http.MethodGet && req.Method != http.MethodPost {
				return toolErr("method 只支持 GET 或 POST")
			}
			req.ContentType = strings.ToLower(strings.TrimSpace(req.ContentType))
			if req.ContentType == "" {
				req.ContentType = "form"
			}
			if req.ContentType != "form" && req.ContentType != "json" {
				return toolErr("content_type 只支持 form 或 json")
			}
			req.InjectIn = strings.ToLower(strings.TrimSpace(req.InjectIn))
			if req.InjectIn == "" {
				if req.Method == http.MethodGet {
					req.InjectIn = "query"
				} else if req.ContentType == "json" {
					req.InjectIn = "json"
				} else {
					req.InjectIn = "form"
				}
			}
			switch req.InjectIn {
			case "query", "form", "json", "cookie", "header":
			default:
				return toolErr("inject_in 只支持 query / form / json / cookie / header")
			}
			if (req.InjectIn == "form" || req.InjectIn == "json") && req.Method != http.MethodPost {
				return toolErr("inject_in=" + req.InjectIn + " 需要 method=POST")
			}
			req.JSONPath = strings.TrimSpace(req.JSONPath)
			if req.JSONPath != "" && req.InjectIn != "json" {
				return toolErr("json_path 只在 inject_in=json 时可用")
			}
			if req.BaseValue == "" {
				req.BaseValue = "1"
			}
			if req.MaxPayloads <= 0 {
				req.MaxPayloads = 6
			}
			if req.MaxPayloads > 8 {
				req.MaxPayloads = 8
			}
			specs := []sqliProbeSpec{
				{"single_quote", req.BaseValue + "'"},
				{"double_quote", req.BaseValue + `"`},
				{"boolean_true", req.BaseValue + "' AND '1'='1"},
				{"boolean_false", req.BaseValue + "' AND '1'='2"},
				{"comment_true", req.BaseValue + "' OR '1'='1' -- "},
				{"paren_error", req.BaseValue + ")"},
				{"numeric_true", req.BaseValue + " AND 1=1"},
				{"numeric_false", req.BaseValue + " AND 1=2"},
			}
			if req.MaxPayloads < len(specs) {
				// Keep both boolean pairs when the caller asks for a bounded
				// subset larger than 2; first N preserves the original order.
				specs = specs[:req.MaxPayloads]
			}
			client := &http.Client{
				Timeout: 8 * time.Second,
				Transport: &http.Transport{
					Proxy: nil, DisableKeepAlives: true,
					TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
				},
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			}
			do := func(value string) (int, string, []byte, error) {
				target := *u
				target.Fragment = ""
				var body string
				headerName := ""
				if req.InjectIn == "query" {
					q := target.Query()
					q.Set(req.Param, value)
					target.RawQuery = q.Encode()
				} else if req.InjectIn == "json" {
					obj := map[string]any{}
					for k, v := range req.ExtraFields {
						obj[k] = v
					}
					if req.JSONPath == "" {
						obj[req.Param] = value
					} else {
						segments := strings.Split(req.JSONPath, ".")
						valid := true
						for _, seg := range segments {
							if strings.TrimSpace(seg) == "" {
								valid = false
							}
						}
						if !valid {
							return 0, "", nil, fmt.Errorf("json_path 含空段")
						}
						cur := obj
						for i, seg := range segments {
							if i == len(segments)-1 {
								cur[seg] = value
								break
							}
							next, ok := cur[seg].(map[string]any)
							if !ok {
								next = map[string]any{}
								cur[seg] = next
							}
							cur = next
						}
					}
					rawJSON, jerr := json.Marshal(obj)
					if jerr != nil {
						return 0, "", nil, jerr
					}
					body = string(rawJSON)
				} else if req.InjectIn == "form" {
					form := url.Values{}
					for k, v := range req.ExtraFields {
						form.Set(k, v)
					}
					form.Set(req.Param, value)
					body = form.Encode()
				} else if req.InjectIn == "header" {
					headerName = req.Param
				}
				hr, err := http.NewRequestWithContext(ctx, req.Method, target.String(), strings.NewReader(body))
				if err != nil {
					return 0, "", nil, err
				}
				if req.InjectIn == "json" {
					hr.Header.Set("Content-Type", "application/json")
				} else if req.InjectIn == "form" {
					hr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				}
				for k, v := range req.Headers {
					if strings.TrimSpace(k) != "" {
						hr.Header.Set(k, v)
					}
				}
				if req.InjectIn == "cookie" {
					existing := hr.Header.Get("Cookie")
					pair := req.Param + "=" + url.QueryEscape(value)
					if existing != "" {
						hr.Header.Set("Cookie", existing+"; "+pair)
					} else {
						hr.Header.Set("Cookie", pair)
					}
				} else if req.InjectIn == "header" {
					hr.Header.Set(headerName, value)
				}
				if hr.Header.Get("User-Agent") == "" {
					hr.Header.Set("User-Agent", "ARNOEX-SQLi-Probe/1.0 (authorized external surface verification)")
				}
				resp, err := client.Do(hr)
				if err != nil {
					return 0, "", nil, err
				}
				defer resp.Body.Close()
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
				sum := sha256.Sum256(raw)
				return resp.StatusCode, hex.EncodeToString(sum[:]), raw, nil
			}
			baseStatus, baseHash, baseBody, err := do(req.BaseValue)
			if err != nil {
				return toolErr("基线请求失败: " + err.Error())
			}
			baseLen := len(baseBody)
			results := make([]sqliProbeResult, 0, len(specs))
			errorHit := false
			statusHit := false
			byLabel := map[string]sqliProbeResult{}
			for _, spec := range specs {
				status, hash, body, err := do(spec.Value)
				if err != nil {
					results = append(results, sqliProbeResult{Label: spec.Label, Value: spec.Value, Error: err.Error()})
					continue
				}
				text := string(body)
				markers := []string{}
				low := strings.ToLower(text)
				for _, m := range sqliErrorMarkers {
					if strings.Contains(low, strings.ToLower(m)) {
						markers = append(markers, m)
					}
				}
				res := sqliProbeResult{
					Label: spec.Label, Value: spec.Value, Status: status, Size: len(body), SHA256: hash,
					StatusChanged: status != baseStatus, LengthDelta: len(body) - baseLen,
					ErrorMarkers: markers,
				}
				if len(markers) > 0 {
					errorHit = true
				}
				if status != baseStatus {
					statusHit = true
				}
				results = append(results, res)
				byLabel[spec.Label] = res
			}
			booleanDiffs := []string{}
			for _, pair := range [][2]string{{"boolean_true", "boolean_false"}, {"numeric_true", "numeric_false"}} {
				t, tok := byLabel[pair[0]]
				f, fok := byLabel[pair[1]]
				if tok && fok && t.Error == "" && f.Error == "" && (t.SHA256 != f.SHA256 || t.Status != f.Status) {
					booleanDiffs = append(booleanDiffs, pair[0]+"/"+pair[1])
				}
			}
			reasons := []string{}
			if errorHit {
				reasons = append(reasons, "error_marker")
			}
			if len(booleanDiffs) > 0 {
				reasons = append(reasons, "boolean_difference")
			}
			if statusHit {
				reasons = append(reasons, "status_difference")
			}
			return jsonResult(map[string]any{
				"tool": "sqli_probe", "url": req.URL, "param": req.Param,
				"method": req.Method, "content_type": req.ContentType, "inject_in": req.InjectIn, "json_path": req.JSONPath,
				"baseline": map[string]any{"value": req.BaseValue, "status": baseStatus, "size": baseLen, "sha256": baseHash},
				"results":  results, "attempted": len(results),
				"boolean_differences": booleanDiffs,
				"signal":              len(reasons) > 0, "signal_reasons": reasons,
				"risk_summary": probeRiskSummary(len(reasons) > 0, "high", reasons),
				"notes":        "差分信号仅用于定位候选注入点；需要人工复核并遵守最小化验证原则，不包含自动数据提取。",
			})
		},
	)
}
