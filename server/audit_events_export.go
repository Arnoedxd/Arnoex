package server

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// auditExportEventsCSV exports filtered global audit events as CSV, capped at
// 10000 rows per request.
func (s *Server) auditExportEventsCSV(w http.ResponseWriter, r *http.Request) {
	taskID := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("task_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			writeErr(w, 400, "invalid task_id")
			return
		}
		taskID = v
	}
	s.writeAuditEventsCSV(w, r, taskID)
}

// taskAuditEventsCSV exports one task's audit events as CSV.
func (s *Server) taskAuditEventsCSV(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	s.writeAuditEventsCSV(w, r, id)
}

func (s *Server) writeAuditEventsCSV(w http.ResponseWriter, r *http.Request, taskID int64) {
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
	const pageSize = 1000
	const maxRows = 10000
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	header := []string{"id", "ts", "task_id", "task_mode", "event_type", "actor", "intent_id", "run_id", "tool_call_id", "tool_name", "status", "payload_sha256", "prev_hash", "event_hash", "payload_json"}
	if err := cw.Write(header); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	after := int64(0)
	rowsWritten := 0
	for {
		events, err := s.m.pg.QueryAuditEventsFiltered(r.Context(), taskID, after, pageSize, eventType, toolName, actor, status, since, until)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		if len(events) == 0 {
			break
		}
		for _, e := range events {
			if e == nil {
				continue
			}
			row := []string{
				strconv.FormatInt(e.ID, 10), e.Timestamp, strconv.FormatInt(e.TaskID, 10), e.TaskMode,
				e.EventType, e.Actor, strconv.FormatInt(e.IntentID, 10), e.RunID, e.ToolCallID,
				e.ToolName, e.Status, e.PayloadSHA256, e.PrevHash, e.EventHash, string(e.Payload),
			}
			if err := cw.Write(row); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			rowsWritten++
			if rowsWritten >= maxRows {
				break
			}
		}
		if rowsWritten >= maxRows || len(events) < pageSize {
			break
		}
		after = events[len(events)-1].ID
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="arnoex-audit-events.csv"`)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
