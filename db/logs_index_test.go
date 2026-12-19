package db

import (
	"database/sql"
	"strings"
	"testing"
)

func TestLogIndexPlan(t *testing.T) {
	raw, err := sql.Open("artex-sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	raw.SetMaxOpenConns(1)
	d := &DB{raw}
	exec := func(q string) {
		t.Helper()
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_, tail, ok := strings.Cut(schemaSQL, "CREATE TABLE IF NOT EXISTS server_logs (")
	if !ok {
		t.Fatal("missing log schema")
	}
	fields, _, _ := strings.Cut(tail, ");")
	exec("CREATE TABLE server_logs (" + fields + ")")
	exec(`CREATE INDEX idx_server_logs_id ON server_logs(id DESC)`)
	exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<10000) INSERT INTO server_logs(text) SELECT 'sample '||i FROM n`)
	for _, stage := range []string{"before", "after"} {
		if stage == "after" {
			exec(`DROP INDEX IF EXISTS idx_server_logs_id`)
		}
		var pages, free, size int
		for q, v := range map[string]*int{"page_count": &pages, "freelist_count": &free, "page_size": &size} {
			if err := d.QueryRow("PRAGMA " + q).Scan(v); err != nil {
				t.Fatal(err)
			}
		}
		var a, b, c int
		var plan string
		if err := d.QueryRow(`EXPLAIN QUERY PLAN SELECT id,created_at,level,tag,text FROM server_logs WHERE id<9000 ORDER BY id DESC LIMIT 200`).Scan(&a, &b, &c, &plan); err != nil {
			t.Fatal(err)
		}
		t.Log(stage, (pages-free)*size, plan)
		if !strings.Contains(plan, "SEARCH") {
			t.Fatal(plan)
		}
		latest, err := d.RecentLogs(100)
		if err != nil || len(latest) != 100 || latest[0].ID != 9901 || latest[99].ID != 10000 {
			t.Fatal(err, len(latest))
		}
		rows, err := d.ListLogsBefore(9000, 200)
		if err != nil || len(rows) != 200 || rows[0].ID != 8800 || rows[199].ID != 8999 {
			t.Fatal(err, len(rows))
		}
	}
}
