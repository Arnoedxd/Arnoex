package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Arnoedxd/Arnoex/db"
	"github.com/Arnoedxd/Arnoex/internal/toolregistry"
)

func (s *Server) listToolCapabilities(w http.ResponseWriter, r *http.Request) {
	caps, err := s.m.pg.ListToolCapabilities(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	capByKey := make(map[string]*db.ToolCapability, len(caps))
	for _, c := range caps {
		if c != nil {
			capByKey[c.ToolKey] = c
		}
	}
	standard := make([]map[string]any, 0, len(toolregistry.StandardAttackTools))
	for _, spec := range toolregistry.StandardAttackTools {
		effectiveMode := spec.RequiredMode
		note := spec.Description
		if c, ok := capByKey[spec.Name]; ok && c != nil {
			effectiveMode = c.RequiredMode
			if strings.TrimSpace(c.Note) != "" {
				note = c.Note
			}
		}
		standard = append(standard, map[string]any{
			"name":                  spec.Name,
			"domain":                spec.Domain,
			"required_mode":         effectiveMode,
			"default_required_mode": spec.RequiredMode,
			"effective_enabled":     effectiveMode != "disabled",
			"description":           spec.Description,
			"note":                  note,
			"category":              spec.Category,
			"risk_level":            spec.RiskLevel,
			"default_enabled":       spec.DefaultEnabled,
		})
	}
	writeJSON(w, 200, map[string]any{
		"policy_version": securityModePolicyVersion,
		"count":          len(caps),
		"capabilities":   caps,
		"standard_tools": standard,
		"unknown_policy": "fallback: intranet namespace denied for regular tasks; other unknown tools allowed unless classified below",
	})
}

func (s *Server) setToolCapability(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	if key == "" {
		writeErr(w, 400, "tool_key 不能为空")
		return
	}
	var req struct {
		Domain       string `json:"domain"`
		RequiredMode string `json:"required_mode"`
		Note         string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	if len(key) > 256 {
		writeErr(w, 400, "tool_key 过长")
		return
	}
	if _, err := db.NormalizeToolRequiredMode(req.RequiredMode); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	prev, _ := s.m.pg.GetToolCapability(r.Context(), key)
	prevMode := ""
	if prev != nil {
		prevMode = prev.RequiredMode
	}
	saved, err := s.m.pg.SetToolCapability(r.Context(), key, req.Domain, req.RequiredMode, req.Note)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if _, aerr := s.m.pg.AppendAuditEvent(r.Context(), db.AuditEventInput{
		EventType: "security.tool_capability.updated", Actor: "operator", Status: saved.RequiredMode,
		ToolName: saved.ToolKey,
		Payload: map[string]any{
			"tool_key": saved.ToolKey, "domain": saved.Domain,
			"required_mode": saved.RequiredMode, "previous_required_mode": prevMode,
			"note_sha256": auditTextDigest(strings.TrimSpace(req.Note)),
		},
	}); aerr != nil {
		writeErr(w, 500, "audit write failed: "+aerr.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "capability": saved})
}
