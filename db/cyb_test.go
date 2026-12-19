package db

import (
	"context"
	"testing"
)

func TestCYBOverviewReadsMirroredData(t *testing.T) {
	d, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer d.Close()
	expID, err := d.CreateExploration("CYB overview demo", "demo")
	if err != nil {
		t.Fatalf("create exploration: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO tasks(name, description, goal, exploration_id) VALUES('演示任务', 'demo', 'demo', $1)`, expID); err != nil {
		// The tasks table may require additional columns in a future schema; the
		// overview must still work with the exploration id fallback.
		t.Logf("task row not inserted: %v", err)
	}
	for _, q := range []struct {
		kind, state, origin, payload string
	}{
		{"fact", "confirmed", "cyb", `{"summary":"CYB 同步事实","detail":"详细内容"}`},
		{"hint", "active", "cyb", `{"text":"CYB 正在验证的方向"}`},
		{"finding", "confirmed", "cyb", `{"name":"CYB 同步发现","summary":"摘要"}`},
		{"fact", "confirmed", "planner", `{"summary":"不应出现的 ARTEX 事实"}`},
	} {
		if _, err := d.Exec(`INSERT INTO exploration_nodes(exploration_id, kind, state, origin, payload) VALUES($1,$2,$3,$4,$5)`,
			expID, q.kind, q.state, q.origin, q.payload); err != nil {
			t.Fatalf("insert %s: %v", q.kind, err)
		}
	}
	if _, err := d.Exec(`INSERT INTO assets(type, extra) VALUES('ip', '{"source":"cyb"}')`); err != nil {
		t.Fatalf("insert cyb asset: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO assets(type, extra) VALUES('ip', '{"source":"planner"}')`); err != nil {
		t.Fatalf("insert non-cyb asset: %v", err)
	}

	got, err := d.CYBOverview(context.Background(), 2)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if got.Counts.Facts != 1 || got.Counts.Hints != 1 || got.Counts.Findings != 1 || got.Counts.Assets != 1 {
		t.Fatalf("unexpected counts: %+v", got.Counts)
	}
	if len(got.Recent) != 2 {
		t.Fatalf("recent len=%d want 2", len(got.Recent))
	}
	if got.Recent[0].Kind != "finding" {
		t.Fatalf("newest kind=%q want finding", got.Recent[0].Kind)
	}
	if got.Recent[0].Title != "CYB 同步发现" {
		t.Fatalf("title=%q", got.Recent[0].Title)
	}
	if got.Recent[0].TaskID != expID {
		t.Fatalf("task id=%d want %d", got.Recent[0].TaskID, expID)
	}
	if got.LastSyncedAt == nil {
		t.Fatal("expected last_synced_at")
	}
}

func TestCYBOverviewEmpty(t *testing.T) {
	d, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer d.Close()
	got, err := d.CYBOverview(context.Background(), 0)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if got.Counts != (CYBCounts{}) || len(got.Recent) != 0 || got.Recent == nil || got.LastSyncedAt != nil {
		t.Fatalf("unexpected empty overview: %+v", got)
	}
}
