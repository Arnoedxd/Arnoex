package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func newTraceabilityExtraServer(t *testing.T) (*Server, *Task) {
	t.Helper()
	t.Setenv("ARNOEX_DB_PATH", filepath.Join(t.TempDir(), "traceability.sqlite"))
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	task, err := m.CreateTaskWithOptions("trace extra", "goal", db.TaskCreateOptions{})
	if err != nil {
		t.Fatalf("CreateTaskWithOptions: %v", err)
	}
	return &Server{m: m}, task
}

func TestTraceabilityExtraAuditPagination(t *testing.T) {
	s, task := newTraceabilityExtraServer(t)
	firstReq := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit", nil)
	firstReq.SetPathValue("id", task.ID)
	firstRec := httptest.NewRecorder()
	s.taskAuditEvents(firstRec, firstReq)
	if firstRec.Code != 200 {
		t.Fatalf("first audit status=%d body=%s", firstRec.Code, firstRec.Body.String())
	}
	var first struct {
		Events    []db.AuditEvent `json:"events"`
		NextAfter int64           `json:"next_after"`
	}
	if err := json.Unmarshal(firstRec.Body.Bytes(), &first); err != nil || len(first.Events) != 1 {
		t.Fatalf("first audit = %+v err=%v", first, err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	if _, err := s.m.pg.AppendAuditEvent(context.Background(), db.AuditEventInput{
		TaskID: taskID, EventType: "task.extra", Actor: "test", Status: "ok", Payload: map[string]any{"n": 2},
	}); err != nil {
		t.Fatalf("append extra event: %v", err)
	}
	secondReq := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit?limit=1&after="+strconv.FormatInt(first.NextAfter, 10), nil)
	secondReq.SetPathValue("id", task.ID)
	secondRec := httptest.NewRecorder()
	s.taskAuditEvents(secondRec, secondReq)
	if secondRec.Code != 200 {
		t.Fatalf("second audit status=%d", secondRec.Code)
	}
	var second struct {
		Events []db.AuditEvent `json:"events"`
		After  int64           `json:"after_id"`
	}
	if err := json.Unmarshal(secondRec.Body.Bytes(), &second); err != nil || len(second.Events) != 1 || second.After != first.NextAfter {
		t.Fatalf("second audit = %+v err=%v", second, err)
	}
	filterRepoReq := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit?event_type=task.extra", nil)
	filterRepoReq.SetPathValue("id", task.ID)
	filterRepoRec := httptest.NewRecorder()
	s.taskAuditEvents(filterRepoRec, filterRepoReq)
	if filterRepoRec.Code != 200 {
		t.Fatalf("filtered audit status=%d", filterRepoRec.Code)
	}
	var filtered struct {
		Events []db.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(filterRepoRec.Body.Bytes(), &filtered); err != nil || len(filtered.Events) != 1 || filtered.Events[0].EventType != "task.extra" {
		t.Fatalf("filtered audit = %+v err=%v", filtered, err)
	}
	rangeReq := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit?since=2000-01-01T00:00:00Z&until=2100-01-01T00:00:00Z", nil)
	rangeReq.SetPathValue("id", task.ID)
	rangeRec := httptest.NewRecorder()
	s.taskAuditEvents(rangeRec, rangeReq)
	var ranged struct {
		Events []db.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(rangeRec.Body.Bytes(), &ranged); err != nil || rangeRec.Code != 200 || len(ranged.Events) != 2 {
		t.Fatalf("range audit status=%d events=%+v err=%v", rangeRec.Code, ranged, err)
	}
	futureReq := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit?since=2100-01-01T00:00:00Z", nil)
	futureReq.SetPathValue("id", task.ID)
	futureRec := httptest.NewRecorder()
	s.taskAuditEvents(futureRec, futureReq)
	var future struct {
		Events []db.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(futureRec.Body.Bytes(), &future); err != nil || len(future.Events) != 0 {
		t.Fatalf("future audit events=%+v err=%v", future, err)
	}
	badTimeReq := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit?since=not-time", nil)
	badTimeReq.SetPathValue("id", task.ID)
	badTimeRec := httptest.NewRecorder()
	s.taskAuditEvents(badTimeRec, badTimeReq)
	if badTimeRec.Code != 400 {
		t.Fatalf("invalid since status=%d body=%s", badTimeRec.Code, badTimeRec.Body.String())
	}
	actorReq := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit?actor=test&status=ok", nil)
	actorReq.SetPathValue("id", task.ID)
	actorRec := httptest.NewRecorder()
	s.taskAuditEvents(actorRec, actorReq)
	var actorFiltered struct {
		Events []db.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(actorRec.Body.Bytes(), &actorFiltered); err != nil || len(actorFiltered.Events) != 1 || actorFiltered.Events[0].EventType != "task.extra" {
		t.Fatalf("actor/status filtered audit = %+v err=%v", actorFiltered, err)
	}
}

func TestTraceabilityExtraInvalidAndMissingTask(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	checks := []struct {
		name string
		h    func(w *httptest.ResponseRecorder, r *http.Request)
		id   string
		want int
	}{
		{"audit_bad_id", func(w *httptest.ResponseRecorder, r *http.Request) { s.taskAuditEvents(w, r) }, "not-a-number", 400},
		{"trace_bad_id", func(w *httptest.ResponseRecorder, r *http.Request) { s.taskTrace(w, r) }, "0", 400},
		{"export_missing", func(w *httptest.ResponseRecorder, r *http.Request) { s.taskTraceExport(w, r) }, "999999", 404},
	}
	for _, tc := range checks {
		req := httptest.NewRequest("GET", "/api/tasks/"+tc.id+"/trace", nil)
		req.SetPathValue("id", tc.id)
		rec := httptest.NewRecorder()
		tc.h(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s status=%d want=%d body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestTraceabilityExtraModePolicyAndVerify(t *testing.T) {
	s, task := newTraceabilityExtraServer(t)
	policyRec := httptest.NewRecorder()
	s.securityModePolicy(policyRec, httptest.NewRequest("GET", "/api/security/mode-policy", nil))
	if policyRec.Code != 200 {
		t.Fatalf("policy status=%d", policyRec.Code)
	}
	var policy struct {
		PolicyVersion int              `json:"policy_version"`
		Modes         []map[string]any `json:"modes"`
	}
	if err := json.Unmarshal(policyRec.Body.Bytes(), &policy); err != nil || policy.PolicyVersion != securityModePolicyVersion || len(policy.Modes) != 2 {
		t.Fatalf("policy = %+v err=%v", policy, err)
	}
	verifyRec := httptest.NewRecorder()
	s.auditVerifyChain(verifyRec, httptest.NewRequest("POST", "/api/audit/verify", nil))
	if verifyRec.Code != 200 {
		t.Fatalf("verify status=%d", verifyRec.Code)
	}
	var report db.AuditVerifyReport
	if err := json.Unmarshal(verifyRec.Body.Bytes(), &report); err != nil || !report.Verified || report.Events < 1 {
		t.Fatalf("verify report = %+v err=%v", report, err)
	}
	traceReq := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/trace", nil)
	traceReq.SetPathValue("id", task.ID)
	traceRec := httptest.NewRecorder()
	s.taskTrace(traceRec, traceReq)
	if traceRec.Code != 200 {
		t.Fatalf("trace status=%d", traceRec.Code)
	}
	var trace map[string]any
	if err := json.Unmarshal(traceRec.Body.Bytes(), &trace); err != nil {
		t.Fatalf("trace json: %v", err)
	}
	for _, key := range []string{"task", "policy", "audit_events", "tool_journal", "chain"} {
		if _, ok := trace[key]; !ok {
			t.Fatalf("trace missing key %q: %v", key, trace)
		}
	}
}
