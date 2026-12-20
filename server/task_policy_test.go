package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func TestTaskPolicySnapshotEndpointAndTrace(t *testing.T) {
	s, task := newTraceabilityExtraServer(t)
	req := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/policy", nil)
	req.SetPathValue("id", task.ID)
	rec := httptest.NewRecorder()
	s.taskPolicySnapshot(rec, req)
	if rec.Code != 200 {
		t.Fatalf("policy status=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		TaskID         int64                  `json:"task_id"`
		Mode           string                 `json:"mode"`
		PolicySnapshot *db.TaskPolicySnapshot `json:"policy_snapshot"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("policy json: %v", err)
	}
	if payload.Mode != db.TaskModePentest || payload.PolicySnapshot == nil || payload.PolicySnapshot.PolicyVersion != db.TaskModePolicyVersion || payload.PolicySnapshot.Mode != db.TaskModePentest || payload.PolicySnapshot.IntranetContent {
		t.Fatalf("policy payload = %+v", payload)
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
	snap, ok := trace["policy_snapshot"].(map[string]any)
	if !ok || snap["mode"] != db.TaskModePentest {
		t.Fatalf("trace policy_snapshot = %#v", trace["policy_snapshot"])
	}
}
