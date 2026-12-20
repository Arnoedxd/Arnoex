package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	einotool "github.com/cloudwego/eino/components/tool"
)

func TestCORSProbeDetectsReflectedCredentials(t *testing.T) {
	var methods []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		origin := r.Header.Get("Origin")
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
		w.Header().Set("Vary", "Origin")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	tool := (&Server{}).corsProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{"url": srv.URL + "/api/me", "origin": "https://attacker.example"})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("cors_probe: %v", err)
	}
	var res struct {
		Simple struct {
			Status      int    `json:"status"`
			AllowOrigin string `json:"allow_origin"`
			AllowCred   string `json:"allow_credentials"`
		} `json:"simple"`
		Preflight struct {
			Status       int    `json:"status"`
			AllowMethods string `json:"allow_methods"`
		} `json:"preflight"`
		Signal        bool     `json:"signal"`
		SignalReasons []string `json:"signal_reasons"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode cors result: %v\n%s", err, out)
	}
	if len(methods) != 2 || methods[0] != http.MethodGet || methods[1] != http.MethodOptions {
		t.Fatalf("methods=%v", methods)
	}
	if res.Simple.Status != 200 || res.Simple.AllowOrigin != "https://attacker.example" || res.Simple.AllowCred != "true" || !res.Signal {
		t.Fatalf("cors result = %+v", res)
	}
	found := false
	for _, reason := range res.SignalReasons {
		if reason == "simple:credentials_with_reflected" {
			found = true
		}
	}
	if !found {
		t.Fatalf("signal reasons = %+v", res.SignalReasons)
	}
}
