package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
	einotools "github.com/Arnoedxd/Arnoex/internal/einoruntime/tools"
	"github.com/Arnoedxd/Arnoex/internal/toolregistry"
	einotool "github.com/cloudwego/eino/components/tool"
)

func TestWAFProbeVariantsAreBoundedAndDistinct(t *testing.T) {
	variants := wafProbeVariants(`x y <script>alert(1)</script>`)
	if len(variants) < 5 || len(variants) > 16 {
		t.Fatalf("variant count = %d", len(variants))
	}
	seen := map[string]bool{}
	for _, v := range variants {
		if v.Name == "" || v.Payload == "" {
			t.Fatalf("empty variant: %+v", v)
		}
		if seen[v.Name] {
			t.Fatalf("duplicate variant name %q", v.Name)
		}
		seen[v.Name] = true
	}
	if !seen["double_urlencode"] || !seen["comment_spacing"] || !seen["x_forwarded_for"] {
		t.Fatalf("expected variants missing: %+v", seen)
	}
}

func TestWAFProbeFindsDifferentialBypassSignal(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		q := r.URL.Query().Get("q")
		if strings.Contains(q, "<script>") {
			w.Header().Set("Server", "cloudflare")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "Access denied by web application firewall")
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "accepted: "+q)
	}))
	defer srv.Close()

	tool := (&Server{}).wafProbeTool()
	inv, ok := tool.(einotool.InvokableTool)
	if !ok {
		t.Fatalf("waf_probe tool type = %T", tool)
	}
	args, _ := json.Marshal(map[string]any{
		"url": srv.URL + "/search", "method": "GET", "param": "q",
		"payload": `"<script>alert(1)</script>`, "max_variants": 8,
	})
	out, err := inv.InvokableRun(context.Background(), string(args))
	if err != nil {
		t.Fatalf("waf_probe run: %v", err)
	}
	var res struct {
		Attempts int                `json:"attempts"`
		Baseline wafProbeResponse   `json:"baseline"`
		Variants []wafProbeResponse `json:"variants"`
		Hints    []string           `json:"waf_hints"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode result: %v\n%s", err, out)
	}
	if !res.Baseline.Blocked || res.Baseline.Status != http.StatusForbidden {
		t.Fatalf("baseline = %+v", res.Baseline)
	}
	var bypass *wafProbeResponse
	for i := range res.Variants {
		if res.Variants[i].BypassSignal {
			bypass = &res.Variants[i]
			break
		}
	}
	if bypass == nil {
		t.Fatalf("no differential bypass signal found: %+v", res.Variants)
	}
	if res.Attempts < 2 || res.Attempts > 9 || requests != res.Attempts {
		t.Fatalf("attempts=%d requests=%d variants=%d", res.Attempts, requests, len(res.Variants))
	}
	if res.Variants[0].Name != "urlencode" && bypass.Name != "urlencode" {
		// The first variant is deterministic and must be observed.
		t.Fatalf("first variant = %q", res.Variants[0].Name)
	}
	foundHint := false
	for _, h := range res.Hints {
		if h == "cloudflare" {
			foundHint = true
		}
	}
	if !foundHint {
		t.Fatalf("waf hints = %+v", res.Hints)
	}
}

func TestWAFProbeMaxVariantsLimitsRequests(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	tool := (&Server{}).wafProbeTool().(einotool.InvokableTool)
	out, err := tool.InvokableRun(context.Background(), `{"url":"`+srv.URL+`/x","max_variants":1}`)
	if err != nil || requests != 1 {
		t.Fatalf("requests=%d err=%v out=%s", requests, err, out)
	}
}

func TestStandardAttackToolsOnlyForPentestMode(t *testing.T) {
	srv := &Server{}
	if got := srv.standardAttackTools(&Task{Mode: db.TaskModeShell}); len(got) != 0 {
		t.Fatalf("shell mode got %d standard tools", len(got))
	}
	got := srv.standardAttackTools(&Task{Mode: db.TaskModePentest})
	if len(got) != len(toolregistry.StandardAttackTools) {
		t.Fatalf("pentest mode got %d tools", len(got))
	}
	names := map[string]bool{}
	for _, tool := range got {
		names[einotools.ToolName(tool)] = true
	}
	for _, spec := range toolregistry.StandardAttackTools {
		if !names[spec.Name] {
			t.Fatalf("pentest tool %q missing: %+v", spec.Name, names)
		}
	}
}
