package guard

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
	"github.com/Arnoedxd/Arnoex/intercept"
)

// Regression: intercept rules must apply to every tool. The legacy
// intercept_enabled_tools setting only controlled the old UI list; setting it
// to an empty/partial list must not exempt monitoring, task, shell, or MCP
// calls from an explicit deny rule.
func TestInterceptRulesCoverAllTools(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "guard-coverage.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`DELETE FROM intercept_rules`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateInterceptRule("deny danger payload", "tool_input", "string", `"danger"`, "deny", "覆盖测试：禁止危险输入", 100, true, false, 0, "deny"); err != nil {
		t.Fatal(err)
	}
	ic := intercept.New(d)
	if err := ic.SetEnabledTools([]string{}); err != nil {
		t.Fatal(err)
	}
	g := NewWithInterceptor(ic)

	bad, _ := json.Marshal(map[string]any{"danger": true})
	for _, tool := range []string{"Monitor", "Task", "shell_open", "Read", "Grep", "recipe__fixture", "mcp_demo"} {
		if ic.IsToolEnabled(tool) {
			t.Fatalf("empty enabled-tools list should keep %q outside legacy judge scope", tool)
		}
		v := g.PreToolUse(context.Background(), tool, bad)
		if v.Action != "deny" {
			t.Fatalf("tool %q bypassed intercept rule: verdict=%+v", tool, v)
		}
		if v.Reason != "覆盖测试：禁止危险输入" {
			t.Fatalf("tool %q deny reason = %q", tool, v.Reason)
		}
	}
	good, _ := json.Marshal(map[string]any{"safe": true})
	if v := g.PreToolUse(context.Background(), "Monitor", good); v.Action != "allow" {
		t.Fatalf("safe input should be allowed, got %+v", v)
	}
	if err := ic.SetEnabledTools([]string{"Monitor"}); err != nil {
		t.Fatal(err)
	}
	if !ic.IsToolEnabled("Monitor") || ic.IsToolEnabled("Read") {
		t.Fatalf("IsToolEnabled must preserve configured tool-list semantics")
	}
	if v := g.PreToolUse(context.Background(), "Read", bad); v.Action != "deny" {
		t.Fatalf("Read deny rule must not depend on enabled-tools list: %+v", v)
	}

	// Built-in command regexes must not scan free-form bookkeeping/task text
	// and turn an endpoint mention into a false positive.
	builtinRule, err := d.CreateInterceptRule("[内置] 删除类接口路径", "tool_input", "regex", `/(?:delete|remove)`, "deny", "删除接口", 90, true, false, 0, "deny")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE intercept_rules SET source='builtin', scope='execution' WHERE id=$1`, builtinRule.ID); err != nil {
		t.Fatal(err)
	}
	ic.Invalidate()
	note, _ := json.Marshal(map[string]any{"summary": "GET /api/users/delete?id=1 returned 200"})
	if v := g.PreToolUse(context.Background(), "record_fact", note); v.Action != "allow" {
		t.Fatalf("built-in rule must not false-positive on record_fact text: %+v", v)
	}
	if v := g.PreToolUse(context.Background(), "Monitor", note); v.Action != "allow" {
		t.Fatalf("built-in rule must not false-positive on Monitor text: %+v", v)
	}
	command, _ := json.Marshal(map[string]any{"command": "curl http://target/api/users/delete"})
	if v := g.PreToolUse(context.Background(), "Bash", command); v.Action != "deny" {
		t.Fatalf("built-in rule must still block execution tools: %+v", v)
	}
	// Renaming a built-in rule must not change its source/scope semantics.
	if _, err := d.UpdateInterceptRule(builtinRule.ID, "renamed endpoint guard", "tool_input", "regex", `/(?:delete|remove)`, "deny", "删除接口", 90, true, false, 0, "deny"); err != nil {
		t.Fatal(err)
	}
	ic.Invalidate()
	if v := g.PreToolUse(context.Background(), "record_fact", note); v.Action != "allow" {
		t.Fatalf("renamed built-in rule must keep execution scope: %+v", v)
	}
	if v := g.PreToolUse(context.Background(), "Bash", command); v.Action != "deny" {
		t.Fatalf("renamed built-in rule must still block execution tools: %+v", v)
	}
}
