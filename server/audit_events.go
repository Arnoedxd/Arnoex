package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// auditListEvents exposes a cursor-paginated view of the global audit ledger
// with optional task/event_type/tool filters. Useful for operator actions such
// as chain verification and capability updates whose task_id is zero.
func (s *Server) auditListEvents(w http.ResponseWriter, r *http.Request) {
	after := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("after")); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v > 0 {
			after = v
		}
	}
	limit := 200
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}
	taskID := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("task_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			writeErr(w, 400, "invalid task_id")
			return
		}
		taskID = v
	}
	eventType := strings.TrimSpace(r.URL.Query().Get("event_type"))
	toolName := strings.TrimSpace(r.URL.Query().Get("tool"))
	actor := strings.TrimSpace(r.URL.Query().Get("actor"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	since := strings.TrimSpace(r.URL.Query().Get("since"))
	until := strings.TrimSpace(r.URL.Query().Get("until"))
	if since != "" {
		if _, err := time.Parse(time.RFC3339Nano, since); err != nil {
			writeErr(w, 400, "since 必须是 RFC3339 时间")
			return
		}
	}
	if until != "" {
		if _, err := time.Parse(time.RFC3339Nano, until); err != nil {
			writeErr(w, 400, "until 必须是 RFC3339 时间")
			return
		}
	}
	events, err := s.m.pg.QueryAuditEventsFiltered(r.Context(), taskID, after, limit, eventType, toolName, actor, status, since, until)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	nextAfter := after
	if len(events) > 0 {
		nextAfter = events[len(events)-1].ID
	}
	writeJSON(w, 200, map[string]any{
		"count": len(events), "events": events, "after_id": after, "next_after": nextAfter,
		"filters": map[string]any{
			"task_id": taskID, "event_type": eventType, "tool": toolName,
			"actor": actor, "status": status,
			"since": since, "until": until,
		},
	})
}
