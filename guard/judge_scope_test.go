package guard

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
	"github.com/Arnoedxd/Arnoex/intercept"
)

func TestJudgeScopeAndRulePrecedence(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "guard-judge-scope.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`DELETE FROM intercept_rules`); err != nil {
		t.Fatal(err)
	}
	ic := intercept.New(d)
	var calls atomic.Int64
	ic.SetReviewer(func(context.Context, int64, string, intercept.ReviewInput) (intercept.Decision, error) {
		calls.Add(1)
		return intercept.Decision{Action: "allow"}, nil
	})
	if err := ic.SetJudgeConfig(intercept.JudgeConfig{Enabled: true, Prompt: "judge", FailAction: "deny", TimeoutSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	if err := ic.SetEnabledTools([]string{"Bash"}); err != nil {
		t.Fatal(err)
	}
	g := NewWithInterceptor(ic)
	good, _ := json.Marshal(map[string]any{"safe": true})

	// Routine tool outside judge scope: no model review.
	if v := g.PreToolUse(context.Background(), "Monitor", good); v.Action != "allow" || calls.Load() != 0 {
		t.Fatalf("Monitor should allow without judge: verdict=%+v calls=%d", v, calls.Load())
	}
	// Enabled tool with no matching rule still goes through the fallback judge.
	if v := g.PreToolUse(context.Background(), "Bash", good); v.Action != "allow" || calls.Load() != 1 {
		t.Fatalf("Bash should consult judge once: verdict=%+v calls=%d", v, calls.Load())
	}
	// A deterministic deny applies to every tool and never calls the judge.
	if _, err := d.CreateInterceptRule("deny danger", "tool_input", "string", `"danger"`, "deny", "deny danger", 100, true, false, 0, "deny"); err != nil {
		t.Fatal(err)
	}
	bad, _ := json.Marshal(map[string]any{"danger": true})
	for _, tool := range []string{"Monitor", "Bash"} {
		before := calls.Load()
		v := g.PreToolUse(context.Background(), tool, bad)
		if v.Action != "deny" || calls.Load() != before {
			t.Fatalf("%s deny must win without judge: verdict=%+v judge-calls=%d->%d", tool, v, before, calls.Load())
		}
	}
}

func TestRuleLoadFailureDenies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guard-rule-error.sqlite")
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ic := intercept.New(d)
	g := NewWithInterceptor(ic)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	v := g.PreToolUse(context.Background(), "Monitor", []byte(`{"safe":true}`))
	if v.Action != "deny" {
		t.Fatalf("rule-store error must fail closed, got %+v", v)
	}
}

func TestJudgeFailureNeverAutoAllowsExecutionTool(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "guard-judge-fail.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`DELETE FROM intercept_rules`); err != nil {
		t.Fatal(err)
	}
	ic := intercept.New(d)
	ic.SetReviewer(func(context.Context, int64, string, intercept.ReviewInput) (intercept.Decision, error) {
		return intercept.Decision{}, context.DeadlineExceeded
	})
	if err := ic.SetJudgeConfig(intercept.JudgeConfig{Enabled: true, Prompt: "judge", FailAction: "allow", TimeoutSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	if err := ic.SetEnabledTools([]string{"Bash"}); err != nil {
		t.Fatal(err)
	}
	g := NewWithInterceptor(ic)
	in, _ := json.Marshal(map[string]any{"command": "echo safe"})
	v := g.PreToolUse(context.Background(), "Bash", in)
	if v.Action != "deny" {
		t.Fatalf("judge failure must fail closed for execution tool, got %+v", v)
	}
}

func TestGuardStats(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "guard-stats.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`DELETE FROM intercept_rules`); err != nil {
		t.Fatal(err)
	}
	ic := intercept.New(d)
	ic.SetReviewer(func(context.Context, int64, string, intercept.ReviewInput) (intercept.Decision, error) {
		return intercept.Decision{}, context.DeadlineExceeded
	})
	if err := ic.SetJudgeConfig(intercept.JudgeConfig{Enabled: true, Prompt: "judge", FailAction: "allow", TimeoutSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	if err := ic.SetEnabledTools([]string{"Bash"}); err != nil {
		t.Fatal(err)
	}
	g := NewWithInterceptor(ic)
	in, _ := json.Marshal(map[string]any{"command": "echo safe"})
	if v := g.PreToolUse(context.Background(), "Bash", in); v.Action != "deny" {
		t.Fatalf("Bash fallback = %+v, want deny", v)
	}
	good, _ := json.Marshal(map[string]any{"safe": true})
	if v := g.PreToolUse(context.Background(), "Monitor", good); v.Action != "allow" {
		t.Fatalf("Monitor = %+v, want allow", v)
	}
	s := g.Stats()
	if s.Decisions != 2 || s.Denied != 1 || s.Allowed != 1 || s.JudgeCalls != 1 || s.JudgeErrors != 1 || s.JudgeFallbacks != 1 {
		t.Fatalf("unexpected guard stats: %+v", s)
	}
}
