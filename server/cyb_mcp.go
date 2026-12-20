package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Arnoedxd/Arnoex/mcphttp"
)

type cybMCPTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"schema,omitempty"`
}

type cybMCPCallRequest struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args,omitempty"`
}

type cybMCPCallResult struct {
	OK          bool   `json:"ok"`
	OperationID int64  `json:"operation_id,omitempty"`
	Tool        string `json:"tool"`
	Result      string `json:"result,omitempty"`
	Error       string `json:"error,omitempty"`
	ElapsedMS   int64  `json:"elapsed_ms"`
}

func cybMCPHeaders(cfg cybConfig) map[string]string {
	headers := map[string]string{}
	if cfg.Token == "" {
		return headers
	}
	if strings.EqualFold(strings.TrimSpace(cfg.AuthType), "bearer") {
		headers["Authorization"] = "Bearer " + cfg.Token
		return headers
	}
	if strings.EqualFold(strings.TrimSpace(cfg.AuthType), "none") {
		return headers
	}
	name := strings.TrimSpace(cfg.AuthHeader)
	if name == "" {
		name = "X-MCP-Token"
	}
	headers[name] = cfg.Token
	return headers
}

func (s *Server) cybMCPClient(ctx context.Context, cfg cybConfig) (*mcphttp.Client, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("尚未配置 CYB 地址")
	}
	if err := validateCybBaseURL(cfg.BaseURL); err != nil {
		return nil, err
	}
	return mcphttp.New(ctx, "cyberstrike-ai", cfg.BaseURL, cybMCPHeaders(cfg), cfg.Insecure)
}

func cybMCPShortName(name string) string {
	name = strings.TrimSpace(name)
	for _, prefix := range []string{"mcp__cyberstrike-ai__", "mcp__cyberstrike_ai__", "mcp__cyb__"} {
		if strings.HasPrefix(name, prefix) {
			return strings.TrimPrefix(name, prefix)
		}
	}
	return name
}

func (s *Server) cybMCPTools(ctx context.Context, cfg cybConfig) ([]cybMCPTool, error) {
	client, err := s.cybMCPClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	tools, err := client.Tools(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]cybMCPTool, 0, len(tools))
	for _, t := range tools {
		info, infoErr := t.Info(ctx)
		if infoErr != nil || info == nil {
			continue
		}
		item := cybMCPTool{Name: cybMCPShortName(info.Name), Description: info.Desc}
		if info.ParamsOneOf != nil {
			if js, jErr := info.ParamsOneOf.ToJSONSchema(); jErr == nil && js != nil {
				if b, mErr := json.Marshal(js); mErr == nil {
					var m map[string]any
					if json.Unmarshal(b, &m) == nil {
						item.Schema = m
					}
				}
			}
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *Server) listCybMCPTools(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadCybConfig()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	tools, err := s.cybMCPTools(ctx, cfg)
	if err != nil {
		writeErr(w, 502, "读取 CYB MCP 工具失败: "+err.Error())
		return
	}
	if q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q"))); q != "" {
		filtered := make([]cybMCPTool, 0, len(tools))
		for _, t := range tools {
			if strings.Contains(strings.ToLower(t.Name+" "+t.Description), q) {
				filtered = append(filtered, t)
			}
		}
		tools = filtered
	}
	writeJSON(w, 200, map[string]any{"ok": true, "count": len(tools), "tools": tools, "base_url": cfg.BaseURL, "adapter": cfg.Adapter})
}

func (s *Server) cybMCPCall(w http.ResponseWriter, r *http.Request) {
	var req cybMCPCallRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	req.Tool = cybMCPShortName(req.Tool)
	if req.Tool == "" {
		writeErr(w, 400, "tool 必填")
		return
	}
	cfg := s.loadCybConfig()
	if cfg.BaseURL == "" {
		writeErr(w, 400, "尚未配置 CYB 地址")
		return
	}
	var args any = map[string]any{}
	if len(req.Args) > 0 {
		if err := json.Unmarshal(req.Args, &args); err != nil {
			writeErr(w, 400, "args 不是合法 JSON: "+err.Error())
			return
		}
	}
	argJSON, _ := json.Marshal(args)
	created := time.Now().Unix()
	var opID int64
	if err := s.m.pg.QueryRowContext(r.Context(), `INSERT INTO cyb_operations(action, target_id, status, request_json, created_at) VALUES($1,$2,'running',$3,$4) RETURNING id`,
		"mcp:"+req.Tool, req.Tool, string(argJSON), created).Scan(&opID); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	started := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()
	client, err := s.cybMCPClient(ctx, cfg)
	out := cybMCPCallResult{OperationID: opID, Tool: req.Tool}
	if err == nil {
		defer client.Close()
		out.Result, err = client.Call(ctx, req.Tool, args)
	}
	out.ElapsedMS = time.Since(started).Milliseconds()
	status := "succeeded"
	if err != nil {
		out.Error = err.Error()
		status = "failed"
	} else {
		out.OK = true
	}
	respJSON := out.Result
	if len(respJSON) > 200000 {
		respJSON = respJSON[:200000]
	}
	_, _ = s.m.pg.ExecContext(r.Context(), `UPDATE cyb_operations SET status=$2, response_json=$3, error=$4, finished_at=$5 WHERE id=$1`, opID, status, respJSON, out.Error, time.Now().Unix())
	writeJSON(w, 200, out)
}
