package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// CYB direct-link configuration
// ---------------------------------------------------------------------------

const (
	cybSetEnabled     = "cyb_enabled"
	cybSetBaseURL     = "cyb_base_url"
	cybSetAPIPrefix   = "cyb_api_prefix"
	cybSetAuthType    = "cyb_auth_type"
	cybSetAuthHeader  = "cyb_auth_header"
	cybSetToken       = "cyb_token"
	cybSetEndpointMap = "cyb_endpoint_paths"
	cybSetAdapter     = "cyb_adapter"
	cybSetInsecure    = "cyb_insecure"
)

type cybConfig struct {
	Enabled       bool              `json:"enabled"`
	BaseURL       string            `json:"base_url"`
	APIPrefix     string            `json:"api_prefix"`
	AuthType      string            `json:"auth_type"`
	AuthHeader    string            `json:"auth_header,omitempty"`
	Token         string            `json:"-"`
	EndpointPaths map[string]string `json:"endpoint_paths,omitempty"`
	Adapter       string            `json:"adapter"`
	Insecure      bool              `json:"insecure"`

	TokenConfigured bool   `json:"token_configured"`
	TokenMasked     string `json:"token_masked,omitempty"`
}

type cybConfigRequest struct {
	Enabled       *bool             `json:"enabled"`
	BaseURL       *string           `json:"base_url"`
	APIPrefix     *string           `json:"api_prefix"`
	AuthType      *string           `json:"auth_type"`
	AuthHeader    *string           `json:"auth_header"`
	Token         *string           `json:"token"`
	ClearToken    bool              `json:"clear_token"`
	EndpointPaths map[string]string `json:"endpoint_paths"`
	Adapter       *string           `json:"adapter"`
	Insecure      *bool             `json:"insecure"`
}

var cybDefaultPaths = map[string]string{
	"health":       "/api/health",
	"tasks":        "/api/tasks",
	"findings":     "/api/findings",
	"assets":       "/api/assets",
	"facts":        "/api/facts",
	"hints":        "/api/hints",
	"events":       "/api/events",
	"logs":         "/api/logs",
	"task_create":  "/api/tasks",
	"task_start":   "/api/tasks/{id}/start",
	"task_pause":   "/api/tasks/{id}/pause",
	"task_resume":  "/api/tasks/{id}/resume",
	"task_stop":    "/api/tasks/{id}/stop",
	"task_cancel":  "/api/tasks/{id}/cancel",
	"task_scan":    "/api/tasks/{id}/scan",
	"finding_push": "/api/findings",
	"asset_push":   "/api/assets",
	"hint_push":    "/api/hints",
}

func (s *Server) loadCybConfig() cybConfig {
	cfg := cybConfig{AuthType: "api_key", AuthHeader: "X-MCP-Token", Adapter: "cyberstrike_mcp", Insecure: true, EndpointPaths: map[string]string{}}
	if s == nil || s.m == nil || s.m.pg == nil {
		return cfg
	}
	pg := s.m.pg
	if v, ok, err := pg.GetSetting(cybSetEnabled); err == nil && ok {
		cfg.Enabled = strings.EqualFold(strings.TrimSpace(v), "true") || strings.TrimSpace(v) == "1"
	}
	if v, ok, err := pg.GetSetting(cybSetBaseURL); err == nil && ok {
		cfg.BaseURL = strings.TrimRight(strings.TrimSpace(v), "/")
	}
	if v, ok, err := pg.GetSetting(cybSetAPIPrefix); err == nil && ok {
		cfg.APIPrefix = strings.Trim(strings.TrimSpace(v), "/")
	}
	savedAuthType := ""
	tokenFromSettings := false
	if v, ok, err := pg.GetSetting(cybSetAuthType); err == nil && ok && strings.TrimSpace(v) != "" {
		savedAuthType = strings.ToLower(strings.TrimSpace(v))
		cfg.AuthType = savedAuthType
	}
	if v, ok, err := pg.GetSetting(cybSetAuthHeader); err == nil && ok {
		cfg.AuthHeader = strings.TrimSpace(v)
	}
	if v, ok, err := pg.GetSetting(cybSetToken); err == nil && ok {
		cfg.Token = strings.TrimSpace(v)
		tokenFromSettings = cfg.Token != ""
	}
	if v, ok, err := pg.GetSetting(cybSetEndpointMap); err == nil && ok && strings.TrimSpace(v) != "" {
		_ = json.Unmarshal([]byte(v), &cfg.EndpointPaths)
	}
	if v, ok, err := pg.GetSetting(cybSetAdapter); err == nil && ok && strings.TrimSpace(v) != "" {
		cfg.Adapter = strings.TrimSpace(v)
	}
	if v, ok, err := pg.GetSetting(cybSetInsecure); err == nil && ok {
		cfg.Insecure = strings.EqualFold(strings.TrimSpace(v), "true") || strings.TrimSpace(v) == "1"
	}
	// CyberStrikeAI MCP mode: bootstrap/repair from the existing cyberstrike-ai
	// MCP server entry. A user-entered web URL (without /mcp) is replaced by the
	// working MCP endpoint so test/control actually reaches the MCP server.
	if cfg.Adapter == "" {
		cfg.Adapter = "cyberstrike_mcp"
	}
	if cfg.Adapter == "cyberstrike_mcp" {
		var url, env string
		var insecure bool
		if err := pg.QueryRow(`SELECT COALESCE(url,''), COALESCE(env,'{}'), COALESCE(insecure,0) FROM mcp_servers WHERE name='cyberstrike-ai' LIMIT 1`).Scan(&url, &env, &insecure); err == nil && strings.TrimSpace(url) != "" {
			if cfg.BaseURL == "" || !strings.HasSuffix(strings.TrimRight(cfg.BaseURL, "/"), "/mcp") {
				cfg.BaseURL = strings.TrimSpace(url)
				cfg.Insecure = insecure
			}
			var m map[string]string
			staticToken, bearerToken := "", ""
			if json.Unmarshal([]byte(env), &m) == nil {
				for k, v := range m {
					val := strings.TrimSpace(v)
					if strings.EqualFold(strings.TrimSpace(k), "X-MCP-Token") && val != "" {
						staticToken = val
					}
					if strings.EqualFold(strings.TrimSpace(k), "Authorization") && len(val) > 7 && strings.EqualFold(val[:7], "Bearer ") {
						if token := strings.TrimSpace(val[7:]); token != "" {
							bearerToken = token
						}
					}
				}
			}
			switch savedAuthType {
			case "bearer":
				// Explicit CYB setting wins over the mcp_servers bootstrap entry;
				// CyberStrikeAI's default user Bearer mode must not be rewritten to
				// the static X-MCP-Token header.
				cfg.AuthType = "bearer"
				cfg.AuthHeader = ""
				if !tokenFromSettings && bearerToken != "" {
					cfg.Token = bearerToken
				}
			case "api_key":
				cfg.AuthType = "api_key"
				if strings.TrimSpace(cfg.AuthHeader) == "" {
					cfg.AuthHeader = "X-MCP-Token"
				}
				if !tokenFromSettings && staticToken != "" && strings.EqualFold(cfg.AuthHeader, "X-MCP-Token") {
					cfg.Token = staticToken
				}
			case "none":
				cfg.AuthType = "none"
				cfg.AuthHeader = ""
			default:
				// No explicit saved auth type: legacy bootstrap. X-MCP-Token is
				// canonical when present; otherwise honour a Bearer entry in the
				// existing cyberstrike-ai MCP server env.
				switch {
				case staticToken != "":
					cfg.AuthType = "api_key"
					cfg.AuthHeader = "X-MCP-Token"
					cfg.Token = staticToken
				case bearerToken != "":
					cfg.AuthType = "bearer"
					cfg.AuthHeader = ""
					cfg.Token = bearerToken
				default:
					cfg.AuthType = "api_key"
					cfg.AuthHeader = "X-MCP-Token"
				}
			}
		}
	}
	cfg.TokenConfigured = cfg.Token != ""
	if cfg.TokenConfigured {
		cfg.TokenMasked = "••••••••"
	}
	if cfg.EndpointPaths == nil {
		cfg.EndpointPaths = map[string]string{}
	}
	return cfg
}

func (s *Server) saveCybConfig(req cybConfigRequest) (cybConfig, error) {
	cur := s.loadCybConfig()
	if req.BaseURL != nil {
		cur.BaseURL = strings.TrimRight(strings.TrimSpace(*req.BaseURL), "/")
	}
	if req.APIPrefix != nil {
		cur.APIPrefix = strings.Trim(strings.TrimSpace(*req.APIPrefix), "/")
	}
	if req.AuthType != nil {
		cur.AuthType = strings.TrimSpace(*req.AuthType)
	}
	if req.AuthHeader != nil {
		cur.AuthHeader = strings.TrimSpace(*req.AuthHeader)
	}
	if req.Enabled != nil {
		cur.Enabled = *req.Enabled
	}
	if req.Adapter != nil {
		cur.Adapter = strings.TrimSpace(*req.Adapter)
	}
	if req.Insecure != nil {
		cur.Insecure = *req.Insecure
	}
	if req.Token != nil && !req.ClearToken {
		if t := strings.TrimSpace(*req.Token); t != "" && t != "••••••••" {
			cur.Token = t
		}
	}
	if req.ClearToken {
		cur.Token = ""
	}
	if req.EndpointPaths != nil {
		cur.EndpointPaths = req.EndpointPaths
	}
	if cur.AuthType == "" {
		cur.AuthType = "none"
	}
	switch cur.AuthType {
	case "none", "bearer", "api_key":
	default:
		return cur, fmt.Errorf("auth_type 仅支持 none/bearer/api_key")
	}
	if cur.Adapter == "" {
		cur.Adapter = "cyberstrike_mcp"
	}
	switch cur.Adapter {
	case "cyberstrike_mcp", "generic_http":
	default:
		return cur, fmt.Errorf("adapter 仅支持 cyberstrike_mcp/generic_http")
	}
	if cur.Adapter == "cyberstrike_mcp" && cur.AuthHeader == "" {
		cur.AuthHeader = "X-MCP-Token"
	}
	if cur.AuthHeader == "" && cur.AuthType == "api_key" {
		cur.AuthHeader = "X-API-Key"
	}
	if cur.BaseURL != "" {
		if err := validateCybBaseURL(cur.BaseURL); err != nil {
			return cur, err
		}
	}
	if cur.Enabled && cur.BaseURL == "" {
		return cur, errors.New("启用 CYB 联动前请填写 CYB 地址")
	}
	for k, path := range cur.EndpointPaths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") || strings.Contains(path, "://") {
			return cur, fmt.Errorf("endpoint %q 必须是相对路径，不能包含完整 URL", k)
		}
	}
	pg := s.m.pg
	vals := map[string]string{
		cybSetEnabled:    strconv.FormatBool(cur.Enabled),
		cybSetBaseURL:    cur.BaseURL,
		cybSetAPIPrefix:  cur.APIPrefix,
		cybSetAuthType:   cur.AuthType,
		cybSetAuthHeader: cur.AuthHeader,
		cybSetToken:      cur.Token,
		cybSetAdapter:    cur.Adapter,
		cybSetInsecure:   strconv.FormatBool(cur.Insecure),
	}
	if len(cur.EndpointPaths) > 0 {
		b, _ := json.Marshal(cur.EndpointPaths)
		vals[cybSetEndpointMap] = string(b)
	} else {
		vals[cybSetEndpointMap] = "{}"
	}
	for k, v := range vals {
		if err := pg.SetSetting(k, v); err != nil {
			return cur, err
		}
	}
	return s.loadCybConfig(), nil
}

func validateCybBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("CYB 地址无效: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("CYB 地址必须以 http:// 或 https:// 开头")
	}
	if u.Host == "" {
		return errors.New("CYB 地址缺少主机名")
	}
	if u.User != nil {
		return errors.New("CYB 地址不能包含用户名或密码")
	}
	if u.Fragment != "" {
		return errors.New("CYB 地址不能包含 fragment")
	}
	if u.RawQuery != "" {
		return errors.New("CYB 地址不能包含查询参数，请把 API 前缀放单独字段")
	}
	return nil
}

func (s *Server) getCybConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.loadCybConfig())
}

func (s *Server) putCybConfig(w http.ResponseWriter, r *http.Request) {
	var req cybConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	cfg, err := s.saveCybConfig(req)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, cfg)
}

// ---------------------------------------------------------------------------
// CYB HTTP client
// ---------------------------------------------------------------------------

type cybClient struct {
	cfg  cybConfig
	http *http.Client
}

func newCybClient(cfg cybConfig) *cybClient {
	return &cybClient{
		cfg: cfg,
		http: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *cybClient) path(key string) string {
	if p := strings.TrimSpace(c.cfg.EndpointPaths[key]); p != "" {
		return p
	}
	if p := cybDefaultPaths[key]; p != "" {
		return p
	}
	return "/" + strings.TrimPrefix(key, "/")
}

func (c *cybClient) urlFor(path string) string {
	base := strings.TrimRight(c.cfg.BaseURL, "/")
	if prefix := strings.Trim(c.cfg.APIPrefix, "/"); prefix != "" {
		base += "/" + prefix
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

func (c *cybClient) do(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.urlFor(path), rdr)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cfg.Token != "" {
		switch c.cfg.AuthType {
		case "bearer":
			req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
		case "api_key":
			name := c.cfg.AuthHeader
			if name == "" {
				name = "X-API-Key"
			}
			req.Header.Set(name, c.cfg.Token)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, raw, nil
}

func (c *cybClient) okStatus(code int) bool { return code >= 200 && code < 300 }

func cybHTTPError(code int, raw []byte) error {
	msg := strings.TrimSpace(string(raw))
	if len([]rune(msg)) > 300 {
		msg = string([]rune(msg)[:300]) + "…"
	}
	if msg == "" {
		return fmt.Errorf("CYB 返回 HTTP %d", code)
	}
	return fmt.Errorf("CYB 返回 HTTP %d: %s", code, msg)
}

// ---------------------------------------------------------------------------
// Connection test
// ---------------------------------------------------------------------------

type cybTestResult struct {
	OK         bool   `json:"ok"`
	StatusCode int    `json:"status_code,omitempty"`
	LatencyMS  int64  `json:"latency_ms"`
	URL        string `json:"url,omitempty"`
	Reply      string `json:"reply,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (s *Server) cybTest(ctx context.Context, cfg cybConfig) cybTestResult {
	res := cybTestResult{}
	if strings.TrimSpace(cfg.BaseURL) == "" {
		res.Error = "尚未配置 CYB 地址"
		return res
	}
	if cfg.Adapter == "cyberstrike_mcp" {
		started := time.Now()
		cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		tools, err := s.cybMCPTools(cctx, cfg)
		res.LatencyMS = time.Since(started).Milliseconds()
		res.URL = cfg.BaseURL
		if err != nil {
			res.Error = "CYB MCP 连接失败: " + err.Error()
			return res
		}
		res.OK = true
		res.StatusCode = 200
		sample := make([]string, 0, 5)
		for i, t := range tools {
			if i >= 5 {
				break
			}
			sample = append(sample, t.Name)
		}
		res.Reply = fmt.Sprintf("CyberStrikeAI MCP 已连接，发现 %d 个工具。示例：%s", len(tools), strings.Join(sample, ", "))
		return res
	}
	client := newCybClient(cfg)
	keys := []string{"health"}
	if _, custom := cfg.EndpointPaths["health"]; !custom {
		keys = append(keys, "_fallback_health", "_fallback_root")
	}
	started := time.Now()
	var lastErr error
	for _, key := range keys {
		path := ""
		switch key {
		case "_fallback_health":
			path = "/health"
		case "_fallback_root":
			path = "/"
		default:
			path = client.path(key)
		}
		code, raw, err := client.do(ctx, http.MethodGet, path, nil)
		res.LatencyMS = time.Since(started).Milliseconds()
		res.URL = client.urlFor(path)
		if err != nil {
			lastErr = err
			continue
		}
		res.StatusCode = code
		res.Reply = trimRunes(strings.TrimSpace(string(raw)), 500)
		if client.okStatus(code) {
			res.OK = true
			res.Error = ""
			return res
		}
		lastErr = cybHTTPError(code, raw)
		if code != 404 && code != 405 {
			break
		}
	}
	res.LatencyMS = time.Since(started).Milliseconds()
	if lastErr != nil {
		res.Error = lastErr.Error()
	} else {
		res.Error = "连接测试失败"
	}
	return res
}

func (s *Server) testCyb(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadCybConfig()
	res := s.cybTest(r.Context(), cfg)
	writeJSON(w, 200, res)
}

// ---------------------------------------------------------------------------
// Generic JSON extraction / normalization
// ---------------------------------------------------------------------------

func cybLookup(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	lower := make(map[string]any, len(m))
	for k, v := range m {
		lower[strings.ToLower(k)] = v
	}
	for _, k := range keys {
		if v, ok := lower[strings.ToLower(k)]; ok && v != nil {
			return v
		}
	}
	return nil
}

func cybString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case json.Number:
		return t.String()
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(t, 10)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

func cybPickString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := cybString(cybLookup(m, k)); s != "" {
			return s
		}
	}
	return ""
}

func cybParseTime(v any) int64 {
	if v == nil {
		return 0
	}
	if n, ok := v.(float64); ok {
		if n > 1e12 {
			return int64(n / 1000)
		}
		return int64(n)
	}
	s := cybString(v)
	if s == "" {
		return 0
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n > 1e12 {
			return n / 1000
		}
		return n
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func cybExtractItems(raw []byte) []map[string]any {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	var walk func(any, int) []map[string]any
	walk = func(x any, depth int) []map[string]any {
		if depth > 3 {
			return nil
		}
		switch t := x.(type) {
		case []any:
			out := make([]map[string]any, 0, len(t))
			for _, it := range t {
				if m, ok := it.(map[string]any); ok {
					out = append(out, m)
				}
			}
			return out
		case map[string]any:
			for _, key := range []string{"items", "data", "results", "list", "records", "tasks", "findings", "assets", "facts", "hints", "events", "logs"} {
				if child, ok := t[key]; ok {
					if out := walk(child, depth+1); out != nil {
						return out
					}
				}
			}
			if _, ok := cybLookup(t, "id", "name", "title", "summary").(string); ok {
				return []map[string]any{t}
			}
		}
		return nil
	}
	return walk(v, 0)
}

type cybObject struct {
	ID          int64  `json:"id"`
	Kind        string `json:"kind"`
	ExternalID  string `json:"external_id"`
	TaskID      string `json:"task_id,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	Title       string `json:"title"`
	Summary     string `json:"summary,omitempty"`
	State       string `json:"state,omitempty"`
	Severity    string `json:"severity,omitempty"`
	PayloadJSON string `json:"payload_json,omitempty"`
	UpdatedAt   int64  `json:"updated_at,omitempty"`
	FetchedAt   int64  `json:"fetched_at"`
}

func cybNormalizeObject(kind string, m map[string]any) cybObject {
	raw, _ := json.Marshal(m)
	extID := cybPickString(m, "external_id", "id", "task_id", "uuid", "key", "uid")
	if extID == "" {
		sum := sha256.Sum256(raw)
		extID = "hash-" + hex.EncodeToString(sum[:8])
	}
	title := cybPickString(m, "title", "name", "summary", "subject", "vuln_name", "text", "app_name", "domain", "ip", "url")
	summary := cybPickString(m, "summary", "description", "detail", "evidence", "message", "content")
	payload := string(raw)
	if len(payload) > 32768 {
		payload = payload[:32768]
	}
	obj := cybObject{
		Kind:        kind,
		ExternalID:  extID,
		TaskID:      cybPickString(m, "task_id", "taskId", "task"),
		ProjectID:   cybPickString(m, "project_id", "projectId", "project"),
		Title:       trimRunes(title, 300),
		Summary:     trimRunes(summary, 4000),
		State:       cybPickString(m, "state", "status", "phase"),
		Severity:    cybPickString(m, "severity", "level", "priority"),
		PayloadJSON: payload,
		UpdatedAt:   cybParseTime(cybLookup(m, "updated_at", "updatedAt", "modified_at", "mtime", "timestamp", "time")),
		FetchedAt:   time.Now().Unix(),
	}
	if obj.Title == "" {
		obj.Title = obj.ExternalID
	}
	return obj
}

func (s *Server) cybUpsertObject(ctx context.Context, obj cybObject) error {
	_, err := s.m.pg.ExecContext(ctx, `
		INSERT INTO cyb_objects(kind, external_id, task_id, project_id, title, summary, state, severity, payload_json, remote_updated_at, fetched_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT(kind, external_id, task_id) DO UPDATE SET
			project_id=excluded.project_id, title=excluded.title, summary=excluded.summary,
			state=excluded.state, severity=excluded.severity, payload_json=excluded.payload_json,
			remote_updated_at=excluded.remote_updated_at, fetched_at=excluded.fetched_at`,
		obj.Kind, obj.ExternalID, obj.TaskID, obj.ProjectID, obj.Title, obj.Summary, obj.State, obj.Severity, obj.PayloadJSON, nullIfZero(obj.UpdatedAt), obj.FetchedAt)
	return err
}

func nullIfZero(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// ---------------------------------------------------------------------------
// Sync
// ---------------------------------------------------------------------------

type cybSyncRequest struct {
	Kinds []string `json:"kinds"`
}

type cybSyncResult struct {
	ID         int64          `json:"id"`
	Status     string         `json:"status"`
	Counts     map[string]int `json:"counts"`
	Errors     []string       `json:"errors,omitempty"`
	ElapsedMS  int64          `json:"elapsed_ms"`
	StartedAt  int64          `json:"started_at"`
	FinishedAt int64          `json:"finished_at"`
}

var cybSyncKinds = []string{"tasks", "findings", "assets", "facts", "hints", "events"}

func normalizeCybKinds(in []string) ([]string, error) {
	if len(in) == 0 {
		return append([]string(nil), cybSyncKinds...), nil
	}
	allowed := map[string]string{"task": "tasks", "tasks": "tasks", "finding": "findings", "findings": "findings", "asset": "assets", "assets": "assets", "fact": "facts", "facts": "facts", "hint": "hints", "hints": "hints", "event": "events", "events": "events", "log": "logs", "logs": "logs"}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, k := range in {
		n, ok := allowed[strings.ToLower(strings.TrimSpace(k))]
		if !ok {
			return nil, fmt.Errorf("不支持的同步类型: %s", k)
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out, nil
}

func (s *Server) cybSync(ctx context.Context, cfg cybConfig, kinds []string) (*cybSyncResult, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, errors.New("尚未配置 CYB 地址，请先在功能 → CYB 联动 中保存连接")
	}
	if cfg.Adapter == "cyberstrike_mcp" {
		return nil, errors.New("当前为 CyberStrikeAI MCP 模式，请使用 MCP 工具调用（/api/cyb/mcp/call），或在连接配置中切换为通用 HTTP API")
	}
	if err := validateCybBaseURL(cfg.BaseURL); err != nil {
		return nil, err
	}
	started := time.Now().Unix()
	res := &cybSyncResult{Status: "running", Counts: map[string]int{}, StartedAt: started}
	var err error
	res.ID, err = func() (int64, error) {
		var id int64
		e := s.m.pg.QueryRowContext(ctx, `INSERT INTO cyb_sync_runs(status, requested_kinds, started_at) VALUES('running',$1,$2) RETURNING id`, strings.Join(kinds, ","), started).Scan(&id)
		return id, e
	}()
	if err != nil {
		return nil, err
	}
	client := newCybClient(cfg)
	for _, kind := range kinds {
		key := kind
		if kind == "tasks" {
			key = "tasks"
		}
		code, raw, callErr := client.do(ctx, http.MethodGet, client.path(key), nil)
		if callErr != nil {
			res.Errors = append(res.Errors, kind+": "+callErr.Error())
			continue
		}
		if !client.okStatus(code) {
			res.Errors = append(res.Errors, kind+": "+cybHTTPError(code, raw).Error())
			continue
		}
		items := cybExtractItems(raw)
		okCount := 0
		for _, m := range items {
			obj := cybNormalizeObject(strings.TrimSuffix(kind, "s"), m)
			if err := s.cybUpsertObject(ctx, obj); err != nil {
				res.Errors = append(res.Errors, kind+": upsert: "+err.Error())
				continue
			}
			okCount++
		}
		res.Counts[kind] = okCount
	}
	finished := time.Now().Unix()
	res.FinishedAt = finished
	res.ElapsedMS = time.Since(time.Unix(started, 0)).Milliseconds()
	res.Status = "succeeded"
	if len(res.Errors) > 0 && len(res.Counts) > 0 {
		res.Status = "partial"
	} else if len(res.Errors) > 0 && len(res.Counts) == 0 {
		res.Status = "failed"
	}
	countsJSON, _ := json.Marshal(res.Counts)
	errorsJSON, _ := json.Marshal(res.Errors)
	_, _ = s.m.pg.ExecContext(ctx, `UPDATE cyb_sync_runs SET status=$2, counts_json=$3, errors_json=$4, finished_at=$5 WHERE id=$1`, res.ID, res.Status, string(countsJSON), string(errorsJSON), finished)
	// Store the error list in counts_json? No: errors_json is stored separately; keep result for response.
	return res, nil
}

func (s *Server) syncCyb(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadCybConfig()
	var req cybSyncRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	kinds, err := normalizeCybKinds(req.Kinds)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	res, err := s.cybSync(r.Context(), cfg, kinds)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

// ---------------------------------------------------------------------------
// Items query (remote mirror + existing bridge)
// ---------------------------------------------------------------------------

type cybItemDTO struct {
	ID           string `json:"id"`
	Source       string `json:"source"` // remote | bridge
	Kind         string `json:"kind"`
	ExternalID   string `json:"external_id,omitempty"`
	TaskID       string `json:"task_id,omitempty"`
	TaskName     string `json:"task_name,omitempty"`
	ProjectID    string `json:"project_id,omitempty"`
	Title        string `json:"title"`
	Summary      string `json:"summary,omitempty"`
	State        string `json:"state,omitempty"`
	Severity     string `json:"severity,omitempty"`
	UpdatedAt    int64  `json:"updated_at,omitempty"`
	FetchedAt    int64  `json:"fetched_at,omitempty"`
	PayloadJSON  string `json:"payload_json,omitempty"`
	Controllable bool   `json:"controllable,omitempty"`
}

type cybItemsResponse struct {
	Items    []cybItemDTO `json:"items"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
	Total    int          `json:"total"`
	Kind     string       `json:"kind"`
}

func (s *Server) cybQueryRemoteItems(ctx context.Context, kind, q string) ([]cybItemDTO, error) {
	rows, err := s.m.pg.QueryContext(ctx, `SELECT id, kind, external_id, task_id, project_id, title, summary, state, severity, payload_json, COALESCE(remote_updated_at, 0), fetched_at FROM cyb_objects WHERE kind=$1 ORDER BY COALESCE(remote_updated_at, fetched_at) DESC, id DESC`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cybItemDTO
	for rows.Next() {
		var id int64
		var it cybItemDTO
		var taskID, projectID string
		if err := rows.Scan(&id, &it.Kind, &it.ExternalID, &taskID, &projectID, &it.Title, &it.Summary, &it.State, &it.Severity, &it.PayloadJSON, &it.UpdatedAt, &it.FetchedAt); err != nil {
			return nil, err
		}
		it.ID = "remote:" + strconv.FormatInt(id, 10)
		it.Source = "remote"
		it.TaskID = taskID
		it.ProjectID = projectID
		it.Controllable = kind == "task" && taskID+it.ExternalID != ""
		if q != "" {
			hay := strings.ToLower(it.Title + " " + it.Summary + " " + it.ExternalID + " " + it.TaskID + " " + it.State)
			if !strings.Contains(hay, strings.ToLower(q)) {
				continue
			}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Server) cybQueryBridgeItems(ctx context.Context, kind, q string) ([]cybItemDTO, error) {
	if kind == "asset" || kind == "assets" {
		rows, err := s.m.pg.QueryContext(ctx, `SELECT id, type, COALESCE(domain, ip, url, app_name, ''), COALESCE(extra,'{}'), updated_at FROM assets WHERE json_valid(extra) AND json_extract(extra,'$.source')='cyb' ORDER BY updated_at DESC, id DESC`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []cybItemDTO
		for rows.Next() {
			var id int64
			var typ, label, extra string
			var updated any
			if err := rows.Scan(&id, &typ, &label, &extra, &updated); err != nil {
				return nil, err
			}
			title := label
			if title == "" {
				title = typ
			}
			if q != "" && !strings.Contains(strings.ToLower(title+" "+extra), strings.ToLower(q)) {
				continue
			}
			out = append(out, cybItemDTO{ID: "bridge:asset:" + strconv.FormatInt(id, 10), Source: "bridge", Kind: "asset", ExternalID: strconv.FormatInt(id, 10), Title: title, Summary: trimRunes(extra, 500), State: typ, PayloadJSON: extra, UpdatedAt: cybTimeUnix(updated), FetchedAt: cybTimeUnix(updated)})
		}
		return out, rows.Err()
	}
	nodeKind := strings.TrimSuffix(kind, "s")
	rows, err := s.m.pg.QueryContext(ctx, `
		SELECT n.id, n.kind, n.state, n.payload, n.updated_at,
		       COALESCE(t.id, n.exploration_id), COALESCE(NULLIF(TRIM(t.name),''), SUBSTR(COALESCE(t.description,''),1,80), '')
		  FROM exploration_nodes n
		  LEFT JOIN tasks t ON t.exploration_id=n.exploration_id
		 WHERE lower(COALESCE(n.origin,''))='cyb' AND n.kind=$1
		 ORDER BY n.updated_at DESC, n.id DESC`, nodeKind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cybItemDTO
	for rows.Next() {
		var id, expID int64
		var k, state, payload, taskName string
		var updated any
		if err := rows.Scan(&id, &k, &state, &payload, &updated, &expID, &taskName); err != nil {
			return nil, err
		}
		var p map[string]any
		_ = json.Unmarshal([]byte(payload), &p)
		title := cybPickString(p, "name", "title", "summary", "text")
		summary := cybPickString(p, "summary", "detail")
		if title == "" {
			title = "（无标题）"
		}
		if q != "" {
			hay := strings.ToLower(title + " " + summary + " " + payload + " " + taskName)
			if !strings.Contains(hay, strings.ToLower(q)) {
				continue
			}
		}
		out = append(out, cybItemDTO{ID: "bridge:" + k + ":" + strconv.FormatInt(id, 10), Source: "bridge", Kind: nodeKind, ExternalID: strconv.FormatInt(id, 10), TaskID: strconv.FormatInt(expID, 10), TaskName: taskName, Title: title, Summary: trimRunes(summary, 1200), State: state, UpdatedAt: cybTimeUnix(updated), FetchedAt: cybTimeUnix(updated), PayloadJSON: payload})
	}
	return out, rows.Err()
}

func cybTimeUnix(v any) int64 {
	switch t := v.(type) {
	case time.Time:
		return t.Unix()
	case string:
		for _, layout := range []string{"2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999+00:00", "2006-01-02 15:04:05", time.RFC3339} {
			if parsed, err := time.Parse(layout, t); err == nil {
				return parsed.Unix()
			}
		}
	case []byte:
		return cybTimeUnix(string(t))
	}
	return 0
}

func (s *Server) listCybItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind == "" {
		kind = "fact"
	}
	kind = strings.TrimSuffix(kind, "s")
	switch kind {
	case "fact", "hint", "finding", "asset", "task", "event", "log":
	default:
		writeErr(w, 400, "kind 仅支持 fact/hint/finding/asset/task/event/log")
		return
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize <= 0 {
		pageSize = 30
	}
	if pageSize > 200 {
		pageSize = 200
	}
	search := strings.TrimSpace(q.Get("q"))
	remote, err := s.cybQueryRemoteItems(r.Context(), kind, search)
	if err != nil {
		writeErr(w, 500, "读取 CYB 远端对象失败: "+err.Error())
		return
	}
	bridge, err := s.cybQueryBridgeItems(r.Context(), kind, search)
	if err != nil {
		writeErr(w, 500, "读取 CYB Bridge 数据失败: "+err.Error())
		return
	}
	all := append(remote, bridge...)
	sort.SliceStable(all, func(i, j int) bool {
		ai, aj := all[i].UpdatedAt, all[j].UpdatedAt
		if ai == 0 {
			ai = all[i].FetchedAt
		}
		if aj == 0 {
			aj = all[j].FetchedAt
		}
		return ai > aj
	})
	total := len(all)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	out := all[start:end]
	if out == nil {
		out = []cybItemDTO{}
	}
	writeJSON(w, 200, cybItemsResponse{Items: out, Page: page, PageSize: pageSize, Total: total, Kind: kind})
}

// ---------------------------------------------------------------------------
// Direct control actions + operations history
// ---------------------------------------------------------------------------

type cybActionRequest struct {
	Action         string         `json:"action"`
	TargetID       string         `json:"target_id"`
	Kind           string         `json:"kind,omitempty"`
	Params         map[string]any `json:"params,omitempty"`
	IdempotencyKey string         `json:"idempotency_key,omitempty"`
}

type cybActionResponse struct {
	OK          bool            `json:"ok"`
	OperationID int64           `json:"operation_id"`
	Action      string          `json:"action"`
	Status      string          `json:"status"`
	StatusCode  int             `json:"status_code,omitempty"`
	Response    json.RawMessage `json:"response,omitempty"`
	Error       string          `json:"error,omitempty"`
}

var cybActionPaths = map[string]string{
	"task.start": "task_start", "task.pause": "task_pause", "task.resume": "task_resume",
	"task.stop": "task_stop", "task.cancel": "task_cancel", "task.scan": "task_scan",
}

func (s *Server) cybAction(w http.ResponseWriter, r *http.Request) {
	var req cybActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	req.Action = strings.TrimSpace(strings.ToLower(req.Action))
	req.TargetID = strings.TrimSpace(req.TargetID)
	if req.Action == "" {
		writeErr(w, 400, "action 必填")
		return
	}
	cfg := s.loadCybConfig()
	if strings.TrimSpace(cfg.BaseURL) == "" {
		writeErr(w, 400, "尚未配置 CYB 地址")
		return
	}
	created := time.Now().Unix()
	var opID int64
	reqJSON, _ := json.Marshal(map[string]any{"action": req.Action, "target_id": req.TargetID, "kind": req.Kind, "params": req.Params, "idempotency_key": req.IdempotencyKey})
	if err := s.m.pg.QueryRowContext(r.Context(), `INSERT INTO cyb_operations(action, target_id, status, request_json, created_at) VALUES($1,$2,'running',$3,$4) RETURNING id`, req.Action, req.TargetID, string(reqJSON), created).Scan(&opID); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	client := newCybClient(cfg)
	var method, path string
	var body any
	switch req.Action {
	case "task.create":
		method, path, body = http.MethodPost, client.path("task_create"), req.Params
	case "sync.pull":
		kinds, err := normalizeCybKinds(nil)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		res, err := s.cybSync(r.Context(), cfg, kinds)
		out := cybActionResponse{OK: err == nil, OperationID: opID, Action: req.Action}
		if err != nil {
			out.Error = err.Error()
			_, _ = s.m.pg.ExecContext(r.Context(), `UPDATE cyb_operations SET status='failed', error=$2, finished_at=$3 WHERE id=$1`, opID, err.Error(), time.Now().Unix())
			writeJSON(w, 200, out)
			return
		}
		b, _ := json.Marshal(res)
		out.Status = "succeeded"
		out.StatusCode = 200
		out.Response = b
		_, _ = s.m.pg.ExecContext(r.Context(), `UPDATE cyb_operations SET status='succeeded', response_json=$2, finished_at=$3 WHERE id=$1`, opID, string(b), time.Now().Unix())
		writeJSON(w, 200, out)
		return
	case "finding.push", "asset.push", "hint.push":
		key := strings.TrimSuffix(req.Action, ".push") + "_push"
		method, path, body = http.MethodPost, client.path(key), req.Params
	default:
		key, ok := cybActionPaths[req.Action]
		if !ok {
			writeErr(w, 400, "不支持的 CYB 操作: "+req.Action)
			return
		}
		if req.TargetID == "" {
			writeErr(w, 400, "该操作需要 target_id")
			return
		}
		method, path, body = http.MethodPost, strings.ReplaceAll(client.path(key), "{id}", url.PathEscape(req.TargetID)), req.Params
	}
	code, raw, err := client.do(r.Context(), method, path, body)
	resp := cybActionResponse{OK: err == nil && client.okStatus(code), OperationID: opID, Action: req.Action, StatusCode: code}
	if err != nil {
		resp.Error = err.Error()
	} else if !client.okStatus(code) {
		resp.Error = cybHTTPError(code, raw).Error()
	}
	if len(raw) > 0 {
		if json.Valid(raw) {
			resp.Response = json.RawMessage(raw)
		} else {
			b, _ := json.Marshal(map[string]any{"raw": trimRunes(string(raw), 2000)})
			resp.Response = b
		}
	}
	status := "succeeded"
	if !resp.OK {
		status = "failed"
	}
	if err != nil {
		status = "failed"
	}
	_, _ = s.m.pg.ExecContext(r.Context(), `UPDATE cyb_operations SET status=$2, response_json=$3, error=$4, finished_at=$5 WHERE id=$1`, opID, status, string(resp.Response), resp.Error, time.Now().Unix())
	if resp.OK {
		resp.Status = status
	} else {
		resp.Status = status
	}
	writeJSON(w, 200, resp)
}

func (s *Server) listCybOperations(w http.ResponseWriter, r *http.Request) {
	rows, err := s.m.pg.QueryContext(r.Context(), `SELECT id, action, target_id, status, request_json, response_json, error, created_at, COALESCE(finished_at,0) FROM cyb_operations ORDER BY id DESC LIMIT 50`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, created, finished int64
		var action, target, status, reqJSON, respJSON, errMsg string
		if err := rows.Scan(&id, &action, &target, &status, &reqJSON, &respJSON, &errMsg, &created, &finished); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		out = append(out, map[string]any{"id": id, "action": action, "target_id": target, "status": status, "request_json": reqJSON, "response_json": respJSON, "error": errMsg, "created_at": created, "finished_at": finished})
	}
	writeJSON(w, 200, map[string]any{"operations": out})
}

func (s *Server) listCybSyncRuns(w http.ResponseWriter, r *http.Request) {
	rows, err := s.m.pg.QueryContext(r.Context(), `SELECT id, status, requested_kinds, counts_json, errors_json, started_at, COALESCE(finished_at,0) FROM cyb_sync_runs ORDER BY id DESC LIMIT 50`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, started, finished int64
		var status, kinds, counts, errs string
		if err := rows.Scan(&id, &status, &kinds, &counts, &errs, &started, &finished); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		out = append(out, map[string]any{"id": id, "status": status, "requested_kinds": kinds, "counts_json": counts, "errors_json": errs, "started_at": started, "finished_at": finished})
	}
	writeJSON(w, 200, map[string]any{"runs": out})
}
