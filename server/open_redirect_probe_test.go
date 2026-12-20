package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	einotool "github.com/cloudwego/eino/components/tool"
)

func TestOpenRedirectProbeDetectsExternalLocation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next := r.URL.Query().Get("next")
		w.Header().Set("Location", next)
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	tool := (&Server{}).openRedirectProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/login?next=/home", "param": "next",
		"attacker_url": "https://attacker.example/pwn",
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("open_redirect_probe: %v", err)
	}
	var res struct {
		Attempted int  `json:"attempted"`
		Signal    bool `json:"signal"`
		Variants  []struct {
			Label        string   `json:"label"`
			Status       int      `json:"status"`
			ResolvedHost string   `json:"resolved_host"`
			Signal       bool     `json:"signal"`
			Reasons      []string `json:"reasons"`
		} `json:"variants"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode open redirect: %v\n%s", err, out)
	}
	if res.Attempted != 4 || !res.Signal {
		t.Fatalf("open redirect result = %+v", res)
	}
	directOK, protoOK := false, false
	for _, v := range res.Variants {
		if v.Label == "direct" && v.Status == 302 && v.ResolvedHost == "attacker.example" && v.Signal {
			directOK = true
		}
		if v.Label == "protocol_relative" && v.Status == 302 && v.ResolvedHost == "attacker.example" && v.Signal {
			protoOK = true
		}
	}
	if !directOK || !protoOK {
		t.Fatalf("redirect variants = %+v", res.Variants)
	}
}
