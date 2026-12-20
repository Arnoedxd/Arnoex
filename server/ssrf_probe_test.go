package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	einotool "github.com/cloudwego/eino/components/tool"
)

func TestSSRFProbeFindsMetadataSignal(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		target := r.URL.Query().Get("url")
		switch {
		case strings.Contains(target, "169.254.169.254"):
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "ami-id: i-0123456789\ninstance-identity: fixture")
		case strings.Contains(target, "127.0.0.1"):
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "localhost response")
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "not found")
		}
	}))
	defer srv.Close()

	tool := (&Server{}).ssrfProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/fetch", "method": "GET", "param": "url", "max_targets": 4,
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("ssrf_probe run: %v", err)
	}
	var res struct {
		Attempts   int               `json:"attempts"`
		Baseline   ssrfProbeResult   `json:"baseline"`
		Candidates []ssrfProbeResult `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode ssrf result: %v\n%s", err, out)
	}
	if res.Baseline.Status != http.StatusNotFound || len(res.Candidates) != 4 {
		t.Fatalf("unexpected baseline/candidates: %+v / %d", res.Baseline, len(res.Candidates))
	}
	if res.Attempts != 5 || requests != 5 {
		t.Fatalf("attempts=%d requests=%d", res.Attempts, requests)
	}
	var signal *ssrfProbeResult
	for i := range res.Candidates {
		if res.Candidates[i].Signal {
			signal = &res.Candidates[i]
			break
		}
	}
	if signal == nil || !strings.Contains(signal.SignalReason, "受限目标特征词") {
		t.Fatalf("no metadata signal found: %+v", res.Candidates)
	}
}

func TestSSRFProbeDirectRequestLimitAndDefaults(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	tool := (&Server{}).ssrfProbeTool().(einotool.InvokableTool)
	out, err := tool.InvokableRun(context.Background(), `{"url":"`+srv.URL+`/fetch","max_targets":1}`)
	if err != nil || requests != 2 {
		t.Fatalf("requests=%d err=%v out=%s", requests, err, out)
	}
}
