package db

import (
	"context"
	"database/sql"
	"testing"
)

func TestServerLogRetention(t *testing.T) {
	raw, err := sql.Open("artex-sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	raw.SetMaxOpenConns(1)
	d := &DB{raw}
	if _, err := d.Exec(`CREATE TABLE server_logs(id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<4500) INSERT INTO server_logs SELECT 2*i FROM n`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ keep, deleted, left int }{{0, 0, 4500}, {2999, 0, 4500}, {3000, 1000, 3500}, {3000, 500, 3000}, {3000, 0, 3000}} {
		n, err := d.TrimServerLogs(context.Background(), tc.keep)
		if err != nil || n != int64(tc.deleted) {
			t.Fatal(tc, n, err)
		}
		var count, first, last int
		if err := d.QueryRow(`SELECT count(*),min(id),max(id) FROM server_logs`).Scan(&count, &first, &last); err != nil {
			t.Fatal(err)
		}
		if count != tc.left || first != 9002-2*count || last != 9000 {
			t.Fatal(tc, count, first, last)
		}
		t.Logf("keep=%d removed=%d remaining=%d", tc.keep, n, count)
	}
}
