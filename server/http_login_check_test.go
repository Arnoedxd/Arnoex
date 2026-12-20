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

func TestHTTPLoginCheckStopsOnSuccessAndHidesPassword(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = r.ParseForm()
		user, pass := r.Form.Get("user"), r.Form.Get("pass")
		if user == "admin" && pass == "Sup3rSecretX" {
			w.Header().Set("Location", "/dashboard")
			w.WriteHeader(http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "invalid credentials")
	}))
	defer srv.Close()
	tool := (&Server{}).httpLoginCheckTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/login", "username_field": "user", "password_field": "pass",
		"attempts": []map[string]string{
			{"username": "admin", "password": "wrong-pass"},
			{"username": "admin", "password": "Sup3rSecretX"},
			{"username": "other", "password": "unused-pass"},
		},
		"success_statuses": []int{302}, "failure_keywords": []string{"invalid credentials"},
		"delay_ms": 0,
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("http_login_check: %v", err)
	}
	if strings.Contains(out, "wrong-pass") || strings.Contains(out, "Sup3rSecretX") || strings.Contains(out, "unused-pass") {
		t.Fatalf("password leaked in output: %s", out)
	}
	var res struct {
		Attempted int `json:"attempted"`
		Results   []struct {
			Username       string `json:"username"`
			Classification string `json:"classification"`
			Status         int    `json:"status"`
		} `json:"results"`
		StoppedReason string `json:"stopped_reason"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode login result: %v\n%s", err, out)
	}
	if calls != 2 || res.Attempted != 2 || res.StoppedReason != "success" {
		t.Fatalf("calls=%d result=%+v", calls, res)
	}
	if len(res.Results) != 2 || res.Results[0].Classification != "failure" || res.Results[1].Classification != "success" || res.Results[1].Status != 302 {
		t.Fatalf("results = %+v", res.Results)
	}
}

func TestHTTPLoginCheckStopsOnLockoutSignal(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, "account locked after too many attempts")
	}))
	defer srv.Close()
	tool := (&Server{}).httpLoginCheckTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/login",
		"attempts": []map[string]string{
			{"username": "a", "password": "b"},
			{"username": "c", "password": "d"},
		},
		"success_statuses": []int{302}, "delay_ms": 0,
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("http_login_check lockout: %v", err)
	}
	var res struct {
		Attempted int `json:"attempted"`
		Results   []struct {
			Classification string `json:"classification"`
			LockoutSignal  bool   `json:"lockout_signal"`
		} `json:"results"`
		StoppedReason string `json:"stopped_reason"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode lockout result: %v\n%s", err, out)
	}
	if calls != 1 || res.Attempted != 1 || res.StoppedReason != "lockout_signal" || len(res.Results) != 1 || res.Results[0].Classification != "lockout" || !res.Results[0].LockoutSignal {
		t.Fatalf("calls=%d result=%+v", calls, res)
	}
}

func TestHTTPLoginCheckJSONPost(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["tenant"] != "demo" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "bad json")
			return
		}
		if body["login"] == "admin" && body["secret"] == "JsonSecret!" {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"ok":true}`)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "invalid credentials")
	}))
	defer srv.Close()
	tool := (&Server{}).httpLoginCheckTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/api/login", "content_type": "json",
		"username_field": "login", "password_field": "secret",
		"extra_fields": map[string]string{"tenant": "demo"},
		"attempts": []map[string]string{
			{"username": "admin", "password": "wrong"},
			{"username": "admin", "password": "JsonSecret!"},
		},
		"success_statuses": []int{200}, "failure_keywords": []string{"invalid credentials"},
		"delay_ms": 0,
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("http_login_check json: %v", err)
	}
	if strings.Contains(out, "JsonSecret!") || strings.Contains(out, "wrong") {
		t.Fatalf("password leaked: %s", out)
	}
	var res struct {
		ContentType   string `json:"content_type"`
		Attempted     int    `json:"attempted"`
		StoppedReason string `json:"stopped_reason"`
		Results       []struct {
			Classification string `json:"classification"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode json login result: %v\n%s", err, out)
	}
	if calls != 2 || res.ContentType != "json" || res.Attempted != 2 || res.StoppedReason != "success" || len(res.Results) != 2 || res.Results[0].Classification != "failure" || res.Results[1].Classification != "success" {
		t.Fatalf("calls=%d result=%+v", calls, res)
	}
}
