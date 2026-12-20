package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	einotool "github.com/cloudwego/eino/components/tool"
)

func TestSQLiProbeDetectsErrorAndBooleanDifferences(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		switch id {
		case "1' AND '1'='1":
			_, _ = w.Write([]byte("results: 10 items"))
		case "1' AND '1'='2":
			_, _ = w.Write([]byte("results: 0 items"))
		default:
			if strings.Contains(id, "'") || strings.Contains(id, `"`) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("sqlite3.OperationalError: unrecognized token: \"'\" sql syntax error"))
				return
			}
			_, _ = w.Write([]byte("results: 10 items"))
		}
	}))
	defer srv.Close()
	tool := (&Server{}).sqliProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/items?id=1", "param": "id", "base_value": "1", "max_payloads": 6,
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("sqli_probe: %v", err)
	}
	var res struct {
		Attempted int `json:"attempted"`
		Baseline  struct {
			Status int `json:"status"`
		} `json:"baseline"`
		Results []struct {
			Label        string   `json:"label"`
			Status       int      `json:"status"`
			ErrorMarkers []string `json:"error_markers"`
			LengthDelta  int      `json:"length_delta"`
		} `json:"results"`
		BooleanDifferences []string `json:"boolean_differences"`
		Signal             bool     `json:"signal"`
		SignalReasons      []string `json:"signal_reasons"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode sqli result: %v\n%s", err, out)
	}
	if !res.Signal || res.Attempted != 6 || res.Baseline.Status != 200 || len(res.BooleanDifferences) != 1 || res.BooleanDifferences[0] != "boolean_true/boolean_false" {
		t.Fatalf("sqli result = %+v", res)
	}
	foundError := false
	for _, item := range res.Results {
		if item.Label == "single_quote" && item.Status == 500 && len(item.ErrorMarkers) > 0 {
			foundError = true
		}
	}
	if !foundError {
		t.Fatalf("single_quote error marker missing: %+v", res.Results)
	}
	hasReason := func(reason string) bool {
		for _, got := range res.SignalReasons {
			if got == reason {
				return true
			}
		}
		return false
	}
	if !hasReason("error_marker") || !hasReason("boolean_difference") {
		t.Fatalf("signal reasons = %+v", res.SignalReasons)
	}
}

func TestSQLiProbeJSONPostBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			_, _ = w.Write([]byte("unsupported media type"))
			return
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["action"] != "search" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("bad json body"))
			return
		}
		id := body["id"]
		switch id {
		case "1' AND '1'='1":
			_, _ = w.Write([]byte("results: 10 items"))
		case "1' AND '1'='2":
			_, _ = w.Write([]byte("results: 0 items"))
		default:
			if strings.Contains(id, "'") || strings.Contains(id, `"`) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("postgresql syntax error at or near quote"))
				return
			}
			_, _ = w.Write([]byte("results: 10 items"))
		}
	}))
	defer srv.Close()
	tool := (&Server{}).sqliProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/api/search", "method": "POST", "content_type": "json",
		"param": "id", "base_value": "1", "extra_fields": map[string]string{"action": "search"},
		"max_payloads": 6,
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("sqli_probe json: %v", err)
	}
	var res struct {
		Method      string `json:"method"`
		ContentType string `json:"content_type"`
		Baseline    struct {
			Status int `json:"status"`
		} `json:"baseline"`
		Signal             bool     `json:"signal"`
		BooleanDifferences []string `json:"boolean_differences"`
		Results            []struct {
			Label        string   `json:"label"`
			Status       int      `json:"status"`
			ErrorMarkers []string `json:"error_markers"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode json sqli result: %v\n%s", err, out)
	}
	if res.Method != "POST" || res.ContentType != "json" || res.Baseline.Status != 200 || !res.Signal || len(res.BooleanDifferences) != 1 {
		t.Fatalf("json sqli result = %+v", res)
	}
	errorFound := false
	for _, item := range res.Results {
		if item.Label == "single_quote" && item.Status == 500 && len(item.ErrorMarkers) > 0 {
			errorFound = true
		}
	}
	if !errorFound {
		t.Fatalf("json single_quote error marker missing: %+v", res.Results)
	}
}

func TestSQLiProbeHeaderAndCookieInjection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := r.Header.Get("X-Test")
		if value == "" {
			if c, err := r.Cookie("sid"); err == nil {
				value, _ = url.QueryUnescape(c.Value)
			}
		}
		switch value {
		case "1' AND '1'='1":
			_, _ = w.Write([]byte("results: 10 items"))
		case "1' AND '1'='2":
			_, _ = w.Write([]byte("results: 0 items"))
		default:
			if strings.Contains(value, "'") {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("sqlite syntax error near quote"))
				return
			}
			_, _ = w.Write([]byte("results: 10 items"))
		}
	}))
	defer srv.Close()
	tool := (&Server{}).sqliProbeTool().(einotool.InvokableTool)
	cases := []struct {
		name     string
		injectIn string
		param    string
	}{
		{"header", "header", "X-Test"},
		{"cookie", "cookie", "sid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args, _ := json.Marshal(map[string]any{
				"url": srv.URL + "/api/items", "inject_in": tc.injectIn, "param": tc.param,
				"base_value": "1", "max_payloads": 6,
			})
			out, err := tool.InvokableRun(context.Background(), string(args))
			if err != nil {
				t.Fatalf("sqli_probe %s: %v", tc.name, err)
			}
			var res struct {
				InjectIn           string   `json:"inject_in"`
				Signal             bool     `json:"signal"`
				BooleanDifferences []string `json:"boolean_differences"`
				Baseline           struct {
					Status int `json:"status"`
				} `json:"baseline"`
			}
			if err := json.Unmarshal([]byte(out), &res); err != nil {
				t.Fatalf("decode %s result: %v\n%s", tc.name, err, out)
			}
			if res.InjectIn != tc.injectIn || !res.Signal || res.Baseline.Status != 200 || len(res.BooleanDifferences) != 1 {
				t.Fatalf("%s result = %+v", tc.name, res)
			}
		})
	}
}

func TestSQLiProbeNestedJSONPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			User map[string]any `json:"user"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.User == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		value, _ := body.User["id"].(string)
		switch value {
		case "1' AND '1'='1":
			_, _ = w.Write([]byte("results: 10 items"))
		case "1' AND '1'='2":
			_, _ = w.Write([]byte("results: 0 items"))
		default:
			if strings.Contains(value, "'") {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("mysql syntax error near quote"))
				return
			}
			_, _ = w.Write([]byte("results: 10 items"))
		}
	}))
	defer srv.Close()
	tool := (&Server{}).sqliProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/api/search", "method": "POST", "content_type": "json",
		"inject_in": "json", "param": "id", "json_path": "user.id",
		"base_value": "1", "max_payloads": 6,
	})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("sqli_probe nested json: %v", err)
	}
	var res struct {
		JSONPath string `json:"json_path"`
		Signal   bool   `json:"signal"`
		Baseline struct {
			Status int `json:"status"`
		} `json:"baseline"`
		BooleanDifferences []string `json:"boolean_differences"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode nested json result: %v\n%s", err, out)
	}
	if res.JSONPath != "user.id" || !res.Signal || res.Baseline.Status != 200 || len(res.BooleanDifferences) != 1 {
		t.Fatalf("nested json result = %+v", res)
	}
}
