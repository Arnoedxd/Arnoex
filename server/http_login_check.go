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

type httpLoginAttempt struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type httpLoginCheckRequest struct {
	URL             string             `json:"url"`
	Method          string             `json:"method"`
	UsernameField   string             `json:"username_field"`
	PasswordField   string             `json:"password_field"`
	Attempts        []httpLoginAttempt `json:"attempts"`
	ExtraFields     map[string]string  `json:"extra_fields"`
	Headers         map[string]string  `json:"headers"`
	ContentType     string             `json:"content_type"`
	SuccessStatuses []int              `json:"success_statuses"`
	SuccessKeywords []string           `json:"success_keywords"`
	FailureKeywords []string           `json:"failure_keywords"`
	LockoutKeywords []string           `json:"lockout_keywords"`
	DelayMS         int                `json:"delay_ms"`
}

type httpLoginCheckResult struct {
	Index          int      `json:"index"`
	Username       string   `json:"username"`
	Status         int      `json:"status,omitempty"`
	Size           int      `json:"size,omitempty"`
	SHA256         string   `json:"sha256,omitempty"`
	Classification string   `json:"classification"`
	SuccessMatches []string `json:"success_matches,omitempty"`
	FailureMatches []string `json:"failure_matches,omitempty"`
	LockoutSignal  bool     `json:"lockout_signal,omitempty"`
	Error          string   `json:"error,omitempty"`
}

func containsAnyFold(body string, keywords []string) []string {
	low := strings.ToLower(body)
	var out []string
	seen := map[string]bool{}
	for _, kw := range keywords {
		k := strings.TrimSpace(kw)
		if k == "" {
			continue
		}
		lowK := strings.ToLower(k)
		if strings.Contains(low, lowK) && !seen[lowK] {
			seen[lowK] = true
			out = append(out, k)
		}
	}
	return out
}

func statusIn(status int, list []int) bool {
	for _, s := range list {
		if status == s {
			return true
		}
	}
	return false
}

func (s *Server) httpLoginCheckTool() einotool.BaseTool {
	return wrTool(
		"http_login_check",
		"对外部授权登录接口做有限次数的凭据验证（常规任务专用）。必须提供成功判据（success_statuses 或 success_keywords）；支持失败/锁定关键词识别，命中成功或锁定信号立即停止，attempts 最多 5 组；输出不会回显密码。",
		objSchema(map[string]any{
			"url":              strParam("必填：登录提交地址（完整 http/https URL）"),
			"method":           strParam("HTTP 方法，默认 POST"),
			"username_field":   strParam("用户名字段名，默认 username"),
			"password_field":   strParam("密码字段名，默认 password"),
			"attempts":         map[string]any{"type": "array", "description": "待验证的用户名/密码列表，最多 5 组", "items": map[string]any{"type": "object", "properties": map[string]any{"username": strParam("用户名"), "password": strParam("密码")}, "required": []string{"username", "password"}}},
			"extra_fields":     map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加表单字段"},
			"headers":          map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加请求头"},
			"content_type":     strParam("请求体格式：form（默认）或 json；GET 始终使用 query 表单"),
			"success_statuses": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "成功判据：HTTP 状态码列表，例如 [302,303]"},
			"success_keywords": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "成功判据：响应正文关键词列表"},
			"failure_keywords": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "失败关键词，可选"},
			"lockout_keywords": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "锁定/限速关键词，可选；默认包含 locked / too many attempts / 锁定 / 尝试次数过多"},
			"delay_ms":         map[string]any{"type": "integer", "description": "两次尝试之间的最小间隔毫秒，默认 300，范围 0-2000", "minimum": 0, "maximum": 2000},
		}, "url", "attempts"),
		func(ctx context.Context, in json.RawMessage) (string, error) {
			var req httpLoginCheckRequest
			if err := json.Unmarshal(in, &req); err != nil {
				return toolErr("参数 JSON 无效: " + err.Error())
			}
			if strings.TrimSpace(req.URL) == "" {
				return toolErr("url 为必填")
			}
			u, err := url.Parse(strings.TrimSpace(req.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return toolErr("url 必须是带 http/https 的完整 URL")
			}
			if len(req.Attempts) == 0 || len(req.Attempts) > 5 {
				return toolErr("attempts 必须包含 1-5 组凭据")
			}
			req.Method = strings.ToUpper(strings.TrimSpace(req.Method))
			if req.Method == "" {
				req.Method = http.MethodPost
			}
			if req.UsernameField = strings.TrimSpace(req.UsernameField); req.UsernameField == "" {
				req.UsernameField = "username"
			}
			if req.PasswordField = strings.TrimSpace(req.PasswordField); req.PasswordField == "" {
				req.PasswordField = "password"
			}
			req.ContentType = strings.ToLower(strings.TrimSpace(req.ContentType))
			if req.ContentType == "" {
				req.ContentType = "form"
			}
			if req.ContentType != "form" && req.ContentType != "json" {
				return toolErr("content_type 只支持 form 或 json")
			}
			if len(req.SuccessStatuses) == 0 && len(req.SuccessKeywords) == 0 {
				return toolErr("必须提供 success_statuses 或 success_keywords 之一作为成功判据")
			}
			if req.DelayMS < 0 {
				req.DelayMS = 0
			}
			if req.DelayMS > 2000 {
				req.DelayMS = 2000
			}
			if len(req.LockoutKeywords) == 0 {
				req.LockoutKeywords = []string{"locked", "lockout", "too many attempts", "rate limit", "锁定", "尝试次数过多"}
			}
			client := &http.Client{
				Timeout: 8 * time.Second,
				Transport: &http.Transport{
					Proxy: nil, DisableKeepAlives: true,
					TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
				},
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			}
			results := make([]httpLoginCheckResult, 0, len(req.Attempts))
			stoppedReason := ""
			for i, attempt := range req.Attempts {
				if i > 0 && req.DelayMS > 0 {
					select {
					case <-ctx.Done():
						stoppedReason = "context_cancelled"
						break
					case <-time.After(time.Duration(req.DelayMS) * time.Millisecond):
					}
					if stoppedReason != "" {
						break
					}
				}
				target := u.String()
				body := ""
				if req.Method != http.MethodGet && req.ContentType == "json" {
					obj := map[string]string{}
					for k, v := range req.ExtraFields {
						obj[k] = v
					}
					obj[req.UsernameField] = attempt.Username
					obj[req.PasswordField] = attempt.Password
					rawJSON, jerr := json.Marshal(obj)
					if jerr != nil {
						return toolErr("构造 JSON 请求失败: " + jerr.Error())
					}
					body = string(rawJSON)
				} else {
					form := url.Values{}
					for k, v := range req.ExtraFields {
						form.Set(k, v)
					}
					form.Set(req.UsernameField, attempt.Username)
					form.Set(req.PasswordField, attempt.Password)
					body = form.Encode()
					if req.Method == http.MethodGet {
						if strings.Contains(target, "?") {
							target += "&" + body
						} else {
							target += "?" + body
						}
						body = ""
					}
				}
				hr, err := http.NewRequestWithContext(ctx, req.Method, target, strings.NewReader(body))
				if err != nil {
					return toolErr("构造请求失败: " + err.Error())
				}
				for k, v := range req.Headers {
					if strings.TrimSpace(k) != "" {
						hr.Header.Set(k, v)
					}
				}
				if hr.Header.Get("User-Agent") == "" {
					hr.Header.Set("User-Agent", "ARNOEX-Login-Check/1.0 (authorized external surface verification)")
				}
				if req.Method != http.MethodGet {
					if req.ContentType == "json" {
						hr.Header.Set("Content-Type", "application/json")
					} else {
						hr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					}
				}
				res := httpLoginCheckResult{Index: i, Username: attempt.Username}
				resp, reqErr := client.Do(hr)
				if reqErr != nil {
					res.Classification = "error"
					res.Error = reqErr.Error()
					results = append(results, res)
					stoppedReason = "request_error"
					break
				}
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
				resp.Body.Close()
				sum := sha256.Sum256(raw)
				res.Status = resp.StatusCode
				res.Size = len(raw)
				res.SHA256 = hex.EncodeToString(sum[:])
				bodyText := string(raw)
				successF := containsAnyFold(bodyText, req.SuccessKeywords)
				failureF := containsAnyFold(bodyText, req.FailureKeywords)
				statusOK := statusIn(resp.StatusCode, req.SuccessStatuses)
				lockF := containsAnyFold(bodyText, req.LockoutKeywords)
				if resp.StatusCode == http.StatusTooManyRequests {
					res.LockoutSignal = true
				}
				if len(lockF) > 0 {
					res.LockoutSignal = true
					res.FailureMatches = append(res.FailureMatches, lockF...)
				}
				if statusOK {
					res.SuccessMatches = append(res.SuccessMatches, fmt.Sprintf("status:%d", resp.StatusCode))
				}
				if len(successF) > 0 {
					res.SuccessMatches = append(res.SuccessMatches, successF...)
				}
				if len(failureF) > 0 {
					res.FailureMatches = append(res.FailureMatches, failureF...)
				}
				switch {
				case res.LockoutSignal:
					res.Classification = "lockout"
					stoppedReason = "lockout_signal"
				case len(res.SuccessMatches) > 0 && len(res.FailureMatches) == 0:
					res.Classification = "success"
					stoppedReason = "success"
				case len(res.FailureMatches) > 0 && len(res.SuccessMatches) == 0:
					res.Classification = "failure"
				case len(res.SuccessMatches) > 0 && len(res.FailureMatches) > 0:
					res.Classification = "inconclusive"
				default:
					res.Classification = "inconclusive"
				}
				results = append(results, res)
				if stoppedReason != "" {
					break
				}
			}
			loginSignal := false
			loginReasons := []string{}
			for _, r := range results {
				if r.Classification == "success" {
					loginSignal = true
					loginReasons = append(loginReasons, fmt.Sprintf("attempt_%d_success", r.Index))
				}
			}
			return jsonResult(map[string]any{
				"tool": "http_login_check", "url": req.URL, "method": req.Method,
				"content_type": req.ContentType,
				"attempted":    len(results), "planned": len(req.Attempts),
				"stopped_reason": stoppedReason, "results": results,
				"risk_summary": probeRiskSummary(loginSignal, "high", loginReasons),
				"notes":        "结果只反映给定判据下的响应差异；密码不会出现在输出中。遇到锁定/限速信号会立即停止后续尝试。",
			})
		},
	)
}
