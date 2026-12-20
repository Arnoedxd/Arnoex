package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func TestCYBConfigMasksToken(t *testing.T) {
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Server{m: &Manager{pg: d}}
	enabled := true
	base := "http://127.0.0.1:18999"
	auth := "bearer"
	tok := "secret-token"
	cfg, err := s.saveCybConfig(cybConfigRequest{Enabled: &enabled, BaseURL: &base, AuthType: &auth, Token: &tok})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.TokenConfigured || cfg.TokenMasked == "" || strings.Contains(cfg.TokenMasked, "secret-token") {
		t.Fatalf("token mask wrong: %+v", cfg)
	}
	if cfg.Token != "secret-token" {
		t.Fatalf("server config did not retain token: %+v", cfg)
	}
	if _, err := s.saveCybConfig(cybConfigRequest{BaseURL: strPtr("ftp://example")}); err == nil {
		t.Fatal("invalid scheme should fail")
	}
}

func TestCYBLoadConfigPreservesSavedBearerOverMCPBootstrap(t *testing.T) {
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`INSERT INTO mcp_servers(name,transport,url,env,enabled,insecure) VALUES('cyberstrike-ai','http','http://127.0.0.1:19999/mcp','{"X-MCP-Token":"static-token"}',1,1)`); err != nil {
		t.Fatal(err)
	}
	s := &Server{m: &Manager{pg: d}}
	enabled := true
	base := "http://127.0.0.1:19999/mcp"
	auth := "bearer"
	tok := "saved-bearer"
	cfg, err := s.saveCybConfig(cybConfigRequest{Enabled: &enabled, BaseURL: &base, AuthType: &auth, Token: &tok})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthType != "bearer" || cfg.Token != "saved-bearer" {
		t.Fatalf("saved bearer overridden by mcp bootstrap: %+v", cfg)
	}
	headers := cybMCPHeaders(cfg)
	if headers["Authorization"] != "Bearer saved-bearer" || headers["X-MCP-Token"] != "" {
		t.Fatalf("bearer headers wrong: %+v", headers)
	}
}

func TestCYBLoadConfigMCPBootstrapModes(t *testing.T) {
	cases := []struct {
		name      string
		env       string
		wantAuth  string
		wantToken string
		wantHdr   string
	}{
		{"static", `{"X-MCP-Token":"static-token"}`, "api_key", "static-token", "X-MCP-Token"},
		{"bearer", `{"Authorization":"Bearer env-bearer"}`, "bearer", "env-bearer", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, err := db.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if _, err := d.Exec(`INSERT INTO mcp_servers(name,transport,url,env,enabled,insecure) VALUES('cyberstrike-ai','http','http://127.0.0.1:19999/mcp',?,1,1)`, tc.env); err != nil {
				t.Fatal(err)
			}
			s := &Server{m: &Manager{pg: d}}
			cfg := s.loadCybConfig()
			if cfg.AuthType != tc.wantAuth || cfg.Token != tc.wantToken || cfg.AuthHeader != tc.wantHdr {
				t.Fatalf("cfg = %+v want auth=%s token=%s hdr=%s", cfg, tc.wantAuth, tc.wantToken, tc.wantHdr)
			}
		})
	}
}

func TestCYBSavedAPIKeyTokenNotOverwrittenByMCPBootstrap(t *testing.T) {
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`INSERT INTO mcp_servers(name,transport,url,env,enabled,insecure) VALUES('cyberstrike-ai','http','http://127.0.0.1:19999/mcp','{"X-MCP-Token":"static-token"}',1,1)`); err != nil {
		t.Fatal(err)
	}
	s := &Server{m: &Manager{pg: d}}
	auth, tok, hdr := "api_key", "saved-static", "X-MCP-Token"
	cfg, err := s.saveCybConfig(cybConfigRequest{AuthType: &auth, Token: &tok, AuthHeader: &hdr})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "saved-static" || cfg.AuthType != "api_key" {
		t.Fatalf("saved api_key overridden: %+v", cfg)
	}
}

func strPtr(s string) *string { return &s }

func TestCYBSyncAndActionWithFakeServer(t *testing.T) {
	var paused []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unauthorized", 401)
			return
		}
		switch r.URL.Path {
		case "/api/tasks":
			_, _ = w.Write([]byte(`{"items":[{"id":"t1","name":"远端任务一","status":"running","updated_at":"2026-12-18T10:00:00Z"},{"id":"t2","name":"远端任务二","status":"done"}]}`))
		case "/api/tasks/t1/pause":
			paused = append(paused, r.URL.Path)
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"ok":true,"state":"pausing"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Server{m: &Manager{pg: d}}
	cfg := cybConfig{Enabled: true, BaseURL: fake.URL, AuthType: "bearer", Token: "tok", EndpointPaths: map[string]string{}}
	enabled, bas, auth, tok := true, fake.URL, "bearer", "tok"
	if _, err := s.saveCybConfig(cybConfigRequest{Enabled: &enabled, BaseURL: &bas, AuthType: &auth, Token: &tok}); err != nil {
		t.Fatal(err)
	}

	res, err := s.cybSync(context.Background(), cfg, []string{"tasks"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "succeeded" || res.Counts["tasks"] != 2 {
		t.Fatalf("unexpected sync result: %+v", res)
	}
	rows, err := s.cybQueryRemoteItems(context.Background(), "task", "")
	if err != nil || len(rows) != 2 {
		t.Fatalf("remote items=%v err=%v", rows, err)
	}
	if rows[0].Title == "" || rows[0].ExternalID == "" {
		t.Fatalf("item not normalized: %+v", rows[0])
	}

	body := `{"action":"task.pause","target_id":"t1","params":{},"idempotency_key":"k1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/cyb/actions", strings.NewReader(body))
	w := httptest.NewRecorder()
	s.cybAction(w, req)
	if w.Code != 200 {
		t.Fatalf("action status=%d body=%s", w.Code, w.Body.String())
	}
	var out cybActionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || len(paused) != 1 || paused[0] != "/api/tasks/t1/pause" {
		t.Fatalf("action not dispatched: out=%+v paused=%v", out, paused)
	}
}
