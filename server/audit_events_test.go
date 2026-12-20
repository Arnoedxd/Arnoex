package server

import (
	"encoding/csv"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func TestGlobalAuditEventsEndpointFilters(t *testing.T) {
	s, task := newTraceabilityExtraServer(t)
	verifyRec := httptest.NewRecorder()
	s.auditVerifyChain(verifyRec, httptest.NewRequest("POST", "/api/audit/verify", nil))
	if verifyRec.Code != 200 {
		t.Fatalf("verify chain status=%d", verifyRec.Code)
	}
	req := httptest.NewRequest("GET", "/api/audit/events?event_type=audit.chain.verified&limit=10", nil)
	rec := httptest.NewRecorder()
	s.auditListEvents(rec, req)
	if rec.Code != 200 {
		t.Fatalf("audit events status=%d body=%s", rec.Code, rec.Body.String())
	}
	var filtered struct {
		Count  int             `json:"count"`
		Events []db.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &filtered); err != nil || filtered.Count < 1 || len(filtered.Events) < 1 {
		t.Fatalf("filtered events = %+v err=%v", filtered, err)
	}
	for _, e := range filtered.Events {
		if e.EventType != "audit.chain.verified" {
			t.Fatalf("unexpected event type: %+v", e)
		}
	}
	taskReq := httptest.NewRequest("GET", "/api/audit/events?task_id="+task.ID, nil)
	taskReq.SetPathValue("id", task.ID)
	taskRec := httptest.NewRecorder()
	s.auditListEvents(taskRec, taskReq)
	var taskEvents struct {
		Count  int             `json:"count"`
		Events []db.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(taskRec.Body.Bytes(), &taskEvents); err != nil || taskEvents.Count < 1 {
		t.Fatalf("task events = %+v err=%v", taskEvents, err)
	}
	for _, e := range taskEvents.Events {
		if e.TaskID == 0 {
			t.Fatalf("global event leaked into task filter: %+v", e)
		}
	}
	statusReq := httptest.NewRequest("GET", "/api/audit/events?actor=operator&status=ok", nil)
	statusRec := httptest.NewRecorder()
	s.auditListEvents(statusRec, statusReq)
	var statusEvents struct {
		Count  int             `json:"count"`
		Events []db.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(statusRec.Body.Bytes(), &statusEvents); err != nil || statusEvents.Count < 1 {
		t.Fatalf("actor/status events = %+v err=%v", statusEvents, err)
	}
	for _, e := range statusEvents.Events {
		if e.Actor != "operator" || e.Status != "ok" {
			t.Fatalf("unexpected actor/status event: %+v", e)
		}
	}
	rangeReq := httptest.NewRequest("GET", "/api/audit/events?since=2000-01-01T00:00:00Z&until=2100-01-01T00:00:00Z", nil)
	rangeRec := httptest.NewRecorder()
	s.auditListEvents(rangeRec, rangeReq)
	var rangeEvents struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(rangeRec.Body.Bytes(), &rangeEvents); err != nil || rangeEvents.Count < 1 {
		t.Fatalf("time-range events = %+v err=%v", rangeEvents, err)
	}
	futureReq := httptest.NewRequest("GET", "/api/audit/events?since=2100-01-01T00:00:00Z", nil)
	futureRec := httptest.NewRecorder()
	s.auditListEvents(futureRec, futureReq)
	if err := json.Unmarshal(futureRec.Body.Bytes(), &rangeEvents); err != nil || rangeEvents.Count != 0 {
		t.Fatalf("future time-range events = %+v err=%v", rangeEvents, err)
	}
	badTimeReq := httptest.NewRequest("GET", "/api/audit/events?since=bad-time", nil)
	badTimeRec := httptest.NewRecorder()
	s.auditListEvents(badTimeRec, badTimeReq)
	if badTimeRec.Code != 400 {
		t.Fatalf("bad since status=%d body=%s", badTimeRec.Code, badTimeRec.Body.String())
	}
	badReq := httptest.NewRequest("GET", "/api/audit/events?task_id=abc", nil)
	badRec := httptest.NewRecorder()
	s.auditListEvents(badRec, badReq)
	if badRec.Code != 400 {
		t.Fatalf("invalid task_id status=%d", badRec.Code)
	}
}

func TestAuditEventsCSVExport(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	verifyRec := httptest.NewRecorder()
	s.auditVerifyChain(verifyRec, httptest.NewRequest("POST", "/api/audit/verify", nil))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/audit/events.csv?event_type=audit.chain.verified", nil)
	s.auditExportEventsCSV(rec, req)
	if rec.Code != 200 {
		t.Fatalf("csv export status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("content-type=%q", rec.Header().Get("Content-Type"))
	}
	rows, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil || len(rows) < 2 {
		t.Fatalf("csv rows=%d err=%v body=%s", len(rows), err, rec.Body.String())
	}
	if len(rows[0]) != 15 || rows[1][4] != "audit.chain.verified" || rows[1][5] != "operator" {
		t.Fatalf("unexpected csv rows: %+v", rows)
	}
}

func TestTaskAuditEventsCSVExport(t *testing.T) {
	s, task := newTraceabilityExtraServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit.csv", nil)
	req.SetPathValue("id", task.ID)
	s.taskAuditEventsCSV(rec, req)
	if rec.Code != 200 {
		t.Fatalf("task csv status=%d body=%s", rec.Code, rec.Body.String())
	}
	rows, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil || len(rows) < 2 || rows[1][4] != "task.created" {
		t.Fatalf("task csv rows=%+v err=%v", rows, err)
	}
	badReq := httptest.NewRequest("GET", "/api/tasks/bad/audit.csv", nil)
	badReq.SetPathValue("id", "bad")
	badRec := httptest.NewRecorder()
	s.taskAuditEventsCSV(badRec, badReq)
	if badRec.Code != 400 {
		t.Fatalf("bad task csv status=%d", badRec.Code)
	}
}
