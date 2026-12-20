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

func TestGraphQLProbeDetectsIntrospection(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if strings.Contains(req.Query, "__schema") {
			_, _ = io.WriteString(w, `{"data":{"__schema":{"queryType":{"name":"Query"},"mutationType":null,"types":[{"name":"Query","kind":"OBJECT"},{"name":"String","kind":"SCALAR"}]}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"__typename":"Query"}}`)
	}))
	defer srv.Close()
	tool := (&Server{}).graphqlProbeTool().(einotool.InvokableTool)
	args, _ := json.Marshal(map[string]any{"url": srv.URL + "/graphql"})
	out, err := tool.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("graphql_probe: %v", err)
	}
	var res struct {
		Introspection struct {
			Status  int  `json:"status"`
			HasData bool `json:"has_data"`
		} `json:"introspection"`
		IntrospectionExposed bool `json:"introspection_exposed"`
		TypeCount            int  `json:"type_count"`
		Signal               bool `json:"signal"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode graphql result: %v\n%s", err, out)
	}
	if calls != 2 || res.Introspection.Status != 200 || !res.Introspection.HasData || !res.IntrospectionExposed || res.TypeCount != 2 || !res.Signal {
		t.Fatalf("calls=%d result=%+v", calls, res)
	}
}
