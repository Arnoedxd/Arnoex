package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func TestModePolicyDescriptorSeparatesIntranetBoundary(t *testing.T) {
	standard := modePolicyDescriptor(db.TaskModePentest)
	lab := modePolicyDescriptor(db.TaskModeShell)
	if standard["intranet_content"] != false || standard["persistent_session"] != false || standard["external_web_attack"] != true {
		t.Fatalf("standard policy = %+v", standard)
	}
	if lab["intranet_content"] != true || lab["persistent_session"] != true || lab["tunnel_lateral_domain"] != true {
		t.Fatalf("lab policy = %+v", lab)
	}
}

func TestTaskAuditAndTraceEndpointsExposeEvents(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	mode := db.TaskModeShell
	task, err := m.CreateTaskWithOptions("trace api fixture", "goal", db.TaskCreateOptions{Mode: mode})
	if err != nil {
		t.Fatalf("CreateTaskWithOptions: %v", err)
	}
	s := &Server{m: m}

	req := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/audit", nil)
	req.SetPathValue("id", task.ID)
	rec := httptest.NewRecorder()
	s.taskAuditEvents(rec, req)
	if rec.Code != 200 {
		t.Fatalf("audit status=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		TaskID int64           `json:"task_id"`
		Mode   string          `json:"mode"`
		Events []db.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("audit json: %v", err)
	}
	if payload.Mode != db.TaskModeShell || len(payload.Events) < 1 {
		t.Fatalf("audit payload = %+v", payload)
	}
	req2 := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/trace", nil)
	req2.SetPathValue("id", task.ID)
	rec2 := httptest.NewRecorder()
	s.taskTrace(rec2, req2)
	if rec2.Code != 200 {
		t.Fatalf("trace status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	var trace struct {
		Chain struct {
			Verified bool `json:"verified"`
		} `json:"chain"`
		AuditCount int `json:"audit_count"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &trace); err != nil {
		t.Fatalf("trace json: %v", err)
	}
	if !trace.Chain.Verified || trace.AuditCount < 1 {
		t.Fatalf("trace payload = %+v", trace)
	}
	req3 := httptest.NewRequest("POST", "/api/audit/verify", nil)
	rec3 := httptest.NewRecorder()
	s.auditVerifyChain(rec3, req3)
	if rec3.Code != 200 {
		t.Fatalf("verify status=%d body=%s", rec3.Code, rec3.Body.String())
	}
	req4 := httptest.NewRequest("GET", "/api/tasks/"+task.ID+"/export", nil)
	req4.SetPathValue("id", task.ID)
	rec4 := httptest.NewRecorder()
	s.taskTraceExport(rec4, req4)
	if rec4.Code != 200 {
		t.Fatalf("export status=%d body=%s", rec4.Code, rec4.Body.String())
	}
	var exported struct {
		Format string `json:"format"`
		Bundle struct {
			AuditCount int `json:"audit_count"`
		} `json:"bundle"`
		Manifest struct {
			SHA256     string `json:"sha256"`
			ChainOK    bool   `json:"chain_ok"`
			EventCount int    `json:"event_count"`
		} `json:"manifest"`
	}
	if err := json.Unmarshal(rec4.Body.Bytes(), &exported); err != nil {
		t.Fatalf("export json: %v", err)
	}
	if exported.Format != "arnoex-trace-export/v1" || !exported.Manifest.ChainOK || len(exported.Manifest.SHA256) != 64 || exported.Manifest.EventCount != exported.Bundle.AuditCount {
		t.Fatalf("export payload = %+v", exported)
	}
}
