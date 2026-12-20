package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	einotool "github.com/cloudwego/eino/components/tool"
)

func TestJWTProbeDetectsAlgNoneAcceptance(t *testing.T) {
	enc := base64.RawURLEncoding.EncodeToString
	valid := enc([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + enc([]byte(`{"sub":"1","admin":false}`)) + ".c2ln"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth == "" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, "unauthorized")
			return
		}
		token := strings.TrimPrefix(auth, "Bearer ")
		if token == valid {
			_, _ = io.WriteString(w, "dashboard:secret")
			return
		}
		parts := strings.Split(token, ".")
		if len(parts) == 3 {
			if raw, err := base64.RawURLEncoding.DecodeString(parts[0]); err == nil && strings.Contains(string(raw), `"alg":"none"`) {
				_, _ = io.WriteString(w, "dashboard:secret")
				return
			}
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "unauthorized")
	}))
	defer srv.Close()
	tool := (&Server{}).jwtProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/api/me", "token": valid,
		"inject_in": "header", "mutate_claims": map[string]any{"admin": true}, "max_variants": 7,
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("jwt_probe: %v", err)
	}
	if strings.Contains(out, valid) {
		t.Fatalf("token leaked in output: %s", out)
	}
	var res struct {
		Original struct {
			Status int `json:"status"`
		} `json:"original"`
		Anonymous struct {
			Status int `json:"status"`
		} `json:"anonymous"`
		AnonymousDiffers bool     `json:"anonymous_differs_from_original"`
		Attempted        int      `json:"attempted"`
		Signal           bool     `json:"signal"`
		SignalReasons    []string `json:"signal_reasons"`
		Variants         []struct {
			Label                string `json:"label"`
			Status               int    `json:"status"`
			MatchesOriginal      bool   `json:"matches_original"`
			AcceptedLikeOriginal bool   `json:"accepted_like_original"`
		} `json:"variants"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode jwt result: %v\n%s", err, out)
	}
	if res.Original.Status != 200 || res.Anonymous.Status != 401 || !res.AnonymousDiffers || res.Attempted != 7 || !res.Signal {
		t.Fatalf("jwt result = %+v", res)
	}
	foundNone := false
	foundKid := false
	for _, v := range res.Variants {
		if v.Label == "alg_none_empty_sig" && v.Status == 200 && v.MatchesOriginal && v.AcceptedLikeOriginal {
			foundNone = true
		}
		if v.Label == "kid_traversal_none" && v.Status == 200 && v.MatchesOriginal && v.AcceptedLikeOriginal {
			foundKid = true
		}
	}
	if !foundNone || !foundKid {
		t.Fatalf("alg_none/kid variant not flagged: %+v", res.Variants)
	}
	reasonFound := false
	for _, reason := range res.SignalReasons {
		if strings.HasPrefix(reason, "alg_none_empty_sig:") {
			reasonFound = true
		}
	}
	if !reasonFound {
		t.Fatalf("signal reasons = %+v", res.SignalReasons)
	}
}
