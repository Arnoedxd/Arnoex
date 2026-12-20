package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/Arnoedxd/Arnoex/agent"
	"github.com/Arnoedxd/Arnoex/db"
	einotools "github.com/Arnoedxd/Arnoex/internal/einoruntime/tools"
	einotool "github.com/cloudwego/eino/components/tool"
)

func TestToolCapabilityRegistryControlsModeAdmission(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	regular, err := s.m.CreateTaskWithOptions("cap regular", "goal", db.TaskCreateOptions{})
	if err != nil {
		t.Fatalf("create regular task: %v", err)
	}
	lab, err := s.m.CreateTaskWithOptions("cap lab", "goal", db.TaskCreateOptions{Mode: "unrestricted"})
	if err != nil {
		t.Fatalf("create lab task: %v", err)
	}
	put := func(key string, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("PUT", "/api/security/tool-capabilities/"+key, strings.NewReader(body))
		req.SetPathValue("key", key)
		rec := httptest.NewRecorder()
		s.setToolCapability(rec, req)
		return rec
	}
	if rec := put("mcp__demo__intranet_tool", `{"domain":"intranet","required_mode":"shell","note":"classified by test"}`); rec.Code != 200 {
		t.Fatalf("set capability status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := put("mcp__demo__bad", `{"required_mode":"invalid"}`); rec.Code != 400 {
		t.Fatalf("invalid capability status=%d body=%s", rec.Code, rec.Body.String())
	}
	listReq := httptest.NewRequest("GET", "/api/security/tool-capabilities", nil)
	listRec := httptest.NewRecorder()
	s.listToolCapabilities(listRec, listReq)
	if listRec.Code != 200 {
		t.Fatalf("list capabilities status=%d", listRec.Code)
	}
	var listed struct {
		Count         int                 `json:"count"`
		Capabilities  []db.ToolCapability `json:"capabilities"`
		StandardTools []map[string]any    `json:"standard_tools"`
	}
	foundCustom := false
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("listed capabilities = %+v err=%v", listed, err)
	}
	for _, c := range listed.Capabilities {
		if c.ToolKey == "mcp__demo__intranet_tool" && c.RequiredMode == "shell" {
			foundCustom = true
		}
	}
	if !foundCustom || listed.Count != len(listed.Capabilities) || listed.Count < 7 {
		t.Fatalf("listed capabilities = %+v", listed)
	}
	if len(listed.StandardTools) != 9 {
		t.Fatalf("standard_tools = %+v", listed.StandardTools)
	}

	fixture := einotools.NewFuncTool("mcp__demo__intranet_tool", "fixture", map[string]any{"type": "object"}, true, true,
		func(context.Context, string) (string, error) { return "ok", nil })
	resolve := seedToolsAndResolver(s.m.pg, nil)
	regularID, _ := strconv.ParseInt(regular.ID, 10, 64)
	labID, _ := strconv.ParseInt(lab.ID, 10, 64)
	regularOut := names(resolve(agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: regularID}), "worker", []einotool.BaseTool{fixture}))
	if _, ok := regularOut["mcp__demo__intranet_tool"]; ok {
		t.Fatal("regular task received tool classified as shell-only")
	}
	labOut := names(resolve(agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: labID}), "worker", []einotool.BaseTool{fixture}))
	if _, ok := labOut["mcp__demo__intranet_tool"]; !ok {
		t.Fatal("unrestricted task lost shell-classified tool")
	}
	events, err := s.m.pg.ListTaskAuditEvents(context.Background(), 0, 0, 100)
	if err != nil {
		t.Fatalf("list audit events: %v", err)
	}
	found := false
	for _, e := range events {
		if e.EventType == "security.tool_capability.updated" && e.ToolName == "mcp__demo__intranet_tool" {
			found = true
		}
	}
	// Global events have task_id=0, so query them via ListAuditEvents as well.
	if !found {
		global, gerr := s.m.pg.ListAuditEvents(context.Background(), 0, 0, 100)
		if gerr != nil {
			t.Fatalf("list global audit events: %v", gerr)
		}
		for _, e := range global {
			if e.EventType == "security.tool_capability.updated" && e.ToolName == "mcp__demo__intranet_tool" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("capability update audit event missing")
	}
}

func TestDisabledStandardToolIsFilteredFromAllModes(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	regular, err := s.m.CreateTaskWithOptions("disabled tool regular", "goal", db.TaskCreateOptions{})
	if err != nil {
		t.Fatalf("create regular task: %v", err)
	}
	req := httptest.NewRequest("PUT", "/api/security/tool-capabilities/waf_probe",
		strings.NewReader(`{"domain":"external","required_mode":"disabled","note":"temporarily off"}`))
	req.SetPathValue("key", "waf_probe")
	rec := httptest.NewRecorder()
	s.setToolCapability(rec, req)
	if rec.Code != 200 {
		t.Fatalf("disable waf_probe status=%d body=%s", rec.Code, rec.Body.String())
	}
	listReq := httptest.NewRequest("GET", "/api/security/tool-capabilities", nil)
	listRec := httptest.NewRecorder()
	s.listToolCapabilities(listRec, listReq)
	var listed struct {
		StandardTools []struct {
			Name             string `json:"name"`
			RequiredMode     string `json:"required_mode"`
			DefaultRequired  string `json:"default_required_mode"`
			EffectiveEnabled *bool  `json:"effective_enabled"`
		} `json:"standard_tools"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode capability list: %v", err)
	}
	effectiveChecked := false
	for _, tool := range listed.StandardTools {
		if tool.Name == "waf_probe" {
			if tool.RequiredMode != "disabled" || tool.DefaultRequired != "pentest" || tool.EffectiveEnabled == nil || *tool.EffectiveEnabled {
				t.Fatalf("disabled waf_probe metadata = %+v", tool)
			}
			effectiveChecked = true
		}
	}
	if !effectiveChecked {
		t.Fatal("waf_probe missing in standard_tools")
	}
	fixture := einotools.NewFuncTool("waf_probe", "fixture", map[string]any{"type": "object"}, true, true,
		func(context.Context, string) (string, error) { return "ok", nil })
	resolve := seedToolsAndResolver(s.m.pg, nil)
	taskID, _ := strconv.ParseInt(regular.ID, 10, 64)
	out := names(resolve(agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: taskID}), "worker", []einotool.BaseTool{fixture}))
	if _, exists := out["waf_probe"]; exists {
		t.Fatal("disabled standard tool must not be resolved")
	}
}
