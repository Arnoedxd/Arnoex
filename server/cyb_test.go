package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jaykwok/artex/db"
)

func TestCYBOverviewHandlerReturnsMirroredSummary(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()
	expID, err := store.CreateExploration("handler demo", "demo")
	if err != nil {
		t.Fatalf("create exploration: %v", err)
	}
	if _, err := store.Exec(`INSERT INTO exploration_nodes(exploration_id, kind, state, origin, payload)
		VALUES($1, 'fact', 'confirmed', 'cyb', '{"summary":"同步事实"}')`, expID); err != nil {
		t.Fatalf("insert node: %v", err)
	}
	s := &Server{m: &Manager{pg: store}}
	req := httptest.NewRequest(http.MethodGet, "/api/cyb/overview", nil)
	rec := httptest.NewRecorder()
	s.cybOverview(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got db.CYBOverview
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Counts.Facts != 1 || len(got.Recent) != 1 || got.Recent[0].Title != "同步事实" {
		t.Fatalf("unexpected response: %+v", got)
	}
}
