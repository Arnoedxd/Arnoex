package server

import (
	"bytes"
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

	"github.com/Arnoedxd/Arnoex/db"
	"github.com/Arnoedxd/Arnoex/internal/toolregistry"
	einotool "github.com/cloudwego/eino/components/tool"
)

// standardAttackTools returns external-surface verification tools that are
// attached only to regular (pentest) tasks. They do not create persistent
// sessions, touch internal networks or carry WebShell management capabilities.
func (s *Server) standardAttackTools(t *Task) []einotool.BaseTool {
	if t == nil || t.Mode != db.TaskModePentest {
		return nil
	}
	builders := map[string]func() einotool.BaseTool{
		"waf_probe":           s.wafProbeTool,
		"ssrf_probe":          s.ssrfProbeTool,
		"http_login_check":    s.httpLoginCheckTool,
		"sqli_probe":          s.sqliProbeTool,
		"jwt_probe":           s.jwtProbeTool,
		"graphql_probe":       s.graphqlProbeTool,
		"cors_probe":          s.corsProbeTool,
		"open_redirect_probe": s.openRedirectProbeTool,
		"oauth_probe":         s.oauthProbeTool,
	}
	out := make([]einotool.BaseTool, 0, len(toolregistry.StandardAttackTools))
	for _, spec := range toolregistry.StandardAttackTools {
		if build, ok := builders[spec.Name]; ok {
			out = append(out, build())
		}
	}
	return out
}

type wafProbeRequest struct {
	URL          string            `json:"url"`
	Method       string            `json:"method"`
	Param        string            `json:"param"`
	Payload      string            `json:"payload"`
	Headers      map[string]string `json:"headers"`
	BodyTemplate string            `json:"body_template"`
	MaxVariants  int               `json:"max_variants"`
}

type wafProbeVariant struct {
	Name      string
	Payload   string
	FormValue string
	JSONBody  bool
	Headers   map[string]string
}

type wafProbeResponse struct {
	Name         string   `json:"name"`
	Payload      string   `json:"payload,omitempty"`
	Status       int      `json:"status"`
	Size         int      `json:"size"`
	SHA256       string   `json:"sha256"`
	Blocked      bool     `json:"blocked"`
	BlockReason  string   `json:"block_reason,omitempty"`
	Changed      bool     `json:"changed_from_baseline"`
	BypassSignal bool     `json:"bypass_signal"`
	Error        string   `json:"error,omitempty"`
	BodyPreview  string   `json:"body_preview,omitempty"`
	Hints        []string `json:"waf_hints,omitempty"`
}

func wafProbeSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func wafProbeSwapCase(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	upper := true
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			if upper {
				b.WriteRune(r - ('a' - 'A'))
			} else {
				b.WriteRune(r)
			}
			upper = !upper
		case r >= 'A' && r <= 'Z':
			if upper {
				b.WriteRune(r)
			} else {
				b.WriteRune(r + ('a' - 'A'))
			}
			upper = !upper
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func wafProbeHTMLEntities(s string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return replacer.Replace(s)
}

func wafProbeCommentSpacing(s string) string {
	if !strings.Contains(s, " ") {
		return s
	}
	return strings.ReplaceAll(s, " ", "/**/")
}

func wafProbeVariants(payload string) []wafProbeVariant {
	raw := payload
	once := url.QueryEscape(payload)
	variants := []wafProbeVariant{
		{Name: "raw", Payload: payload, FormValue: raw},
		{Name: "urlencode", Payload: once, FormValue: once},
		{Name: "double_urlencode", Payload: url.QueryEscape(once), FormValue: url.QueryEscape(once)},
		{Name: "html_entities", Payload: wafProbeHTMLEntities(payload), FormValue: wafProbeHTMLEntities(payload)},
		{Name: "case_swap", Payload: wafProbeSwapCase(payload), FormValue: wafProbeSwapCase(payload)},
		{Name: "comment_spacing", Payload: wafProbeCommentSpacing(payload), FormValue: wafProbeCommentSpacing(payload)},
		{Name: "x_forwarded_for", Payload: payload, FormValue: raw, Headers: map[string]string{"X-Forwarded-For": "127.0.0.1", "X-Real-IP": "127.0.0.1"}},
		{Name: "json_body", Payload: payload, FormValue: raw, JSONBody: true},
	}
	// Deduplicate transformations that are identical (e.g. no spaces for
	// comment_spacing); preserve order for a deterministic bounded sweep.
	seen := map[string]bool{}
	out := make([]wafProbeVariant, 0, len(variants))
	for _, v := range variants {
		key := v.Name + "\x00" + v.Payload
		if v.Name == "comment_spacing" && v.Payload == payload {
			continue
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, v)
	}
	return out
}

func wafProbeBlocked(status int, headers http.Header, body string) (bool, string) {
	if status == http.StatusForbidden || status == http.StatusNotAcceptable || status == http.StatusTooManyRequests {
		return true, fmt.Sprintf("HTTP %d", status)
	}
	low := strings.ToLower(body)
	for _, marker := range []string{
		"access denied", "request blocked", "web application firewall", "mod_security",
		"cloudflare", "安全狗", "云盾", "宝塔", "拦截", "禁止访问",
	} {
		if strings.Contains(low, marker) {
			return true, "response marker: " + marker
		}
	}
	_ = headers
	return false, ""
}

func wafProbeHints(headers http.Header, body string) []string {
	all := strings.ToLower(headers.Get("Server") + " " + headers.Get("Via") + " " + headers.Get("X-Powered-By") + " " + headers.Get("X-CDN") + " " + headers.Get("Cf-Ray") + " " + headers.Get("X-Sucuri-ID") + " " + body)
	hints := make([]string, 0, 4)
	for _, h := range []struct {
		name    string
		markers []string
	}{
		{"cloudflare", []string{"cloudflare", "cf-ray"}},
		{"akamai", []string{"akamai"}},
		{"cloudfront", []string{"cloudfront", "x-amz-cf-id"}},
		{"sucuri", []string{"sucuri"}},
		{"mod_security", []string{"mod_security", "modsecurity"}},
		{"aliyun_waf", []string{"yundun", "aliyun"}},
		{"safedog", []string{"safedog"}},
		{"imperva", []string{"imperva", "incap_ses"}},
	} {
		for _, m := range h.markers {
			if strings.Contains(all, m) {
				hints = append(hints, h.name)
				break
			}
		}
	}
	return hints
}

func wafProbeSend(ctx context.Context, req wafProbeRequest, method, param string, variant wafProbeVariant) (wafProbeResponse, error) {
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return wafProbeResponse{}, fmt.Errorf("url 必须是带 http/https 的完整 URL")
	}
	bodyTemplate := strings.TrimSpace(req.BodyTemplate)
	useRawBody := bodyTemplate != ""
	var body string
	contentType := ""
	if useRawBody {
		body = strings.ReplaceAll(bodyTemplate, "{{payload}}", variant.FormValue)
		contentType = "application/x-www-form-urlencoded"
	} else if variant.JSONBody && method != "GET" && method != "HEAD" {
		b, _ := json.Marshal(map[string]string{param: variant.FormValue})
		body = string(b)
		contentType = "application/json"
	} else if method == "POST" || method == "PUT" || method == "PATCH" {
		body = url.Values{param: {variant.FormValue}}.Encode()
		contentType = "application/x-www-form-urlencoded"
	} else {
		q := u.Query()
		q.Set(param, variant.FormValue)
		u.RawQuery = q.Encode()
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, u.String(), strings.NewReader(body))
	if err != nil {
		return wafProbeResponse{}, err
	}
	for k, v := range req.Headers {
		if strings.TrimSpace(k) != "" {
			httpReq.Header.Set(k, v)
		}
	}
	if httpReq.Header.Get("User-Agent") == "" {
		httpReq.Header.Set("User-Agent", "ARNOEX-WAF-Probe/1.0 (authorized external surface verification)")
	}
	if contentType != "" && httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", contentType)
	}
	for k, v := range variant.Headers {
		if httpReq.Header.Get(k) == "" {
			httpReq.Header.Set(k, v)
		}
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
	resp, err := client.Do(httpReq)
	if err != nil {
		return wafProbeResponse{Name: variant.Name, Payload: variant.Payload, Error: err.Error()}, nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	blocked, reason := wafProbeBlocked(resp.StatusCode, resp.Header, string(raw))
	out := wafProbeResponse{
		Name: variant.Name, Payload: variant.Payload, Status: resp.StatusCode,
		Size: len(raw), SHA256: wafProbeSHA(raw), Blocked: blocked, BlockReason: reason,
	}
	out.Hints = wafProbeHints(resp.Header, string(raw))
	preview := strings.TrimSpace(string(raw))
	if len(preview) > 300 {
		preview = preview[:300] + "…"
	}
	out.BodyPreview = preview
	return out, nil
}

func (s *Server) wafProbeTool() einotool.BaseTool {
	return wrTool(
		"waf_probe",
		"对外部授权 Web/API 目标做 WAF 响应差分探测（常规任务专用）：以同一请求的基线 payload 与一组编码/大小写/注释/请求头/JSON 变体分别发送请求，比较状态码、响应长度、正文哈希与拦截信号，给出可能的绕过差分线索。必须与业务语义和后续人工/工具验证结合，差分变化不等于漏洞成立。",
		objSchema(map[string]any{
			"url":           strParam("必填：完整 http/https URL（不含注入 payload 时也可；工具会写入选定参数或原样使用 URL 已有查询参数）"),
			"method":        strParam("HTTP 方法，默认 GET；body_template 非空时默认 POST"),
			"param":         strParam("参数名，默认 q；GET 写入查询串，POST/PUT/PATCH 写入表单字段"),
			"payload":       strParam("基线探测值；默认为无害标记 <script>alert(1)</script>；仅用于授权目标差分测试"),
			"headers":       map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "附加请求头（可选）"},
			"body_template": strParam("可选：原始请求体模板，{{payload}} 会被替换为变体值；适用于 JSON/表单等自定义请求"),
			"max_variants":  map[string]any{"type": "integer", "description": "最多测试变体数，默认 10，最大 16", "minimum": 1, "maximum": 16},
		}, "url"),
		func(ctx context.Context, in json.RawMessage) (string, error) {
			var req wafProbeRequest
			if len(bytes.TrimSpace(in)) > 0 {
				if err := json.Unmarshal(in, &req); err != nil {
					return toolErr("参数 JSON 无效: " + err.Error())
				}
			}
			if strings.TrimSpace(req.URL) == "" {
				return toolErr("url 为必填")
			}
			req.Method = strings.ToUpper(strings.TrimSpace(req.Method))
			if req.Method == "" {
				req.Method = http.MethodGet
				if strings.TrimSpace(req.BodyTemplate) != "" {
					req.Method = http.MethodPost
				}
			}
			if req.Param = strings.TrimSpace(req.Param); req.Param == "" {
				req.Param = "q"
			}
			if req.Payload = strings.TrimSpace(req.Payload); req.Payload == "" {
				req.Payload = `<script>alert(1)</script>`
			}
			if req.MaxVariants <= 0 {
				req.MaxVariants = 10
			}
			if req.MaxVariants > 16 {
				req.MaxVariants = 16
			}
			// Baseline response uses the raw payload; each transformation is
			// independently compared to it. Bound total network requests.
			variants := wafProbeVariants(req.Payload)
			baseline, err := wafProbeSend(ctx, req, req.Method, req.Param, variants[0])
			if err != nil {
				return toolErr(err.Error())
			}
			hints := append([]string(nil), baseline.Hints...)
			results := make([]wafProbeResponse, 0, req.MaxVariants)
			attempts := 1
			for _, v := range variants[1:] {
				if len(results) >= req.MaxVariants-1 {
					break
				}
				if v.Name == "json_body" && (req.Method == http.MethodGet || req.Method == http.MethodHead) {
					continue
				}
				attempts++
				res, err := wafProbeSend(ctx, req, req.Method, req.Param, v)
				if err != nil {
					return toolErr(err.Error())
				}
				res.Changed = res.Error == "" && (res.Status != baseline.Status || res.Size != baseline.Size || res.SHA256 != baseline.SHA256)
				res.BypassSignal = baseline.Blocked && res.Error == "" && !res.Blocked && res.Status >= 200 && res.Status < 400
				results = append(results, res)
			}
			wafSignal := false
			wafReasons := []string{}
			for _, r := range results {
				if r.BypassSignal {
					wafSignal = true
					wafReasons = append(wafReasons, r.Name)
				}
			}
			return jsonResult(map[string]any{
				"tool":         "waf_probe",
				"method":       req.Method,
				"url":          req.URL,
				"param":        req.Param,
				"attempts":     attempts,
				"waf_hints":    hints,
				"baseline":     baseline,
				"variants":     results,
				"risk_summary": probeRiskSummary(wafSignal, "medium", wafReasons),
				"notes":        "差分信号只说明响应形态发生变化；应结合业务语义、可回显证据和授权范围进一步验证，不能把单一状态码变化直接当作漏洞结论。",
			})
		},
	)
}
