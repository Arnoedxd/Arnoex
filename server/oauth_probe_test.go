package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	einotool "github.com/cloudwego/eino/components/tool"
)

func TestOAuthProbeDetectsRedirectURIToAttacker(t *testing.T) {
	var seenClientID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		seenClientID = q.Get("client_id")
		if q.Get("response_type") != "code" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("unsupported response_type"))
			return
		}
		w.Header().Set("Location", q.Get("redirect_uri"))
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	tool := (&Server{}).oauthProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/oauth/authorize", "client_id": "demo-client",
		"redirect_uri": "https://attacker.example/callback", "scope": "openid profile",
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("oauth_probe: %v", err)
	}
	if seenClientID != "demo-client" {
		t.Fatalf("client_id=%q", seenClientID)
	}
	var res struct {
		Attempted int  `json:"attempted"`
		Signal    bool `json:"signal"`
		Variants  []struct {
			Label        string `json:"label"`
			Status       int    `json:"status"`
			ResolvedHost string `json:"resolved_host"`
			Signal       bool   `json:"signal"`
		} `json:"variants"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode oauth result: %v\n%s", err, out)
	}
	if res.Attempted != 2 || !res.Signal {
		t.Fatalf("oauth result = %+v", res)
	}
	for _, v := range res.Variants {
		if v.Status != 302 || v.ResolvedHost != "attacker.example" || !v.Signal {
			t.Fatalf("oauth variant = %+v", v)
		}
	}
}
