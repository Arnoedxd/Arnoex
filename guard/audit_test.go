package guard

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
	"github.com/Arnoedxd/Arnoex/intercept"
)

func TestAuditRecordsExactlyOneFinalVerdict(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "guard-audit.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`DELETE FROM intercept_rules`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateInterceptRule("deny danger", "tool_input", "string", `"danger"`, "deny", "deny danger", 100, true, false, 0, "deny"); err != nil {
		t.Fatal(err)
	}
	ic := intercept.New(d)
	g := NewWithInterceptor(ic)
	bad, _ := json.Marshal(map[string]any{"danger": true})
	if v := g.PreToolUse(context.Background(), "Monitor", bad); v.Action != "deny" {
		t.Fatalf("want deny, got %+v", v)
	}
	entries := g.Audit()
	if len(entries) != 1 {
		t.Fatalf("want exactly one audit entry, got %d: %+v", len(entries), entries)
	}
	if entries[0].Action != "block" || entries[0].Reason != "deny danger" {
		t.Fatalf("unexpected final audit entry: %+v", entries[0])
	}
	good, _ := json.Marshal(map[string]any{"safe": true})
	if v := g.PreToolUse(context.Background(), "Monitor", good); v.Action != "allow" {
		t.Fatalf("want allow, got %+v", v)
	}
	entries = g.Audit()
	if len(entries) != 2 || entries[1].Action != "allow" {
		t.Fatalf("unexpected allow audit entry: %+v", entries)
	}
}
