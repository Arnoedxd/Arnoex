package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Arnoedxd/Arnoex/db"
)

const securityModePolicyVersion = db.TaskModePolicyVersion

// modePolicyDescriptor is the public, versioned description of the two task
// modes. It documents the intended capability split; actual mounting of tools
// stays in the server/agent assembly paths (shellTaskTools only for shell
// tasks, standardAttackTools only for pentest tasks).
func modePolicyDescriptor(mode string) map[string]any {
	normalized, err := db.NormalizeTaskMode(mode)
	if err != nil {
		return nil
	}
	if normalized == db.TaskModeShell {
		return map[string]any{
			"mode":                   db.TaskModeShell,
			"display_mode":           "unrestricted",
			"label":                  "无限制（隔离演练）",
			"intranet_content":       true,
			"persistent_session":     true,
			"tunnel_lateral_domain":  true,
			"external_web_attack":    true,
			"requires_explicit_mode": true,
			"description":            "允许内网/后渗透相关能力域（会话、隧道、内网侦察、域与横向）；仍以任务目标与授权范围为边界。",
		}
	}
	return map[string]any{
		"mode":                   db.TaskModePentest,
		"display_mode":           "standard",
		"label":                  "常规任务（外部攻击面）",
		"intranet_content":       false,
		"persistent_session":     false,
		"tunnel_lateral_domain":  false,
		"external_web_attack":    true,
		"requires_explicit_mode": false,
		"description":            "增强外部 Web/API 漏洞验证与攻击链推进能力；不包含内网、域、横向、隧道、WebShell/反弹 Shell 持久会话等内容。",
	}
}

func isIntranetDomainToolName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{
		"webshell_", "webshell", "intranet_", "tunnel_", "reverse_", "domain_", "ad_",
		"net_", "pivot_", "credential_reuse",
	} {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

func (s *Server) taskAuditEvents(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	t, err := s.m.pg.GetTask(id)
	if err != nil || t == nil {
		writeErr(w, 404, "task not found")
		return
	}
	after := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("after")); raw != "" {
		if v, perr := strconv.ParseInt(raw, 10, 64); perr == nil && v > 0 {
			after = v
		}
	}
	limit := 200
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if v, perr := strconv.Atoi(raw); perr == nil && v > 0 {
			limit = v
		}
	}
	eventType := strings.TrimSpace(r.URL.Query().Get("event_type"))
	toolName := strings.TrimSpace(r.URL.Query().Get("tool"))
	since := strings.TrimSpace(r.URL.Query().Get("since"))
	until := strings.TrimSpace(r.URL.Query().Get("until"))
	for name, raw := range map[string]string{"since": since, "until": until} {
		if raw == "" {
			continue
		}
		if _, perr := time.Parse(time.RFC3339Nano, raw); perr != nil {
			writeErr(w, 400, name+" 必须是 RFC3339 时间")
			return
		}
	}
	actor := strings.TrimSpace(r.URL.Query().Get("actor"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	events, err := s.m.pg.QueryTaskAuditEventsFiltered(r.Context(), id, after, limit, eventType, toolName, since, until, actor, status)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"task_id":  t.ID,
		"mode":     t.Mode,
		"policy":   modePolicyDescriptor(t.Mode),
		"events":   events,
		"count":    len(events),
		"after_id": after,
		"filters": map[string]any{
			"event_type": eventType, "tool": toolName, "since": since, "until": until,
			"actor": actor, "status": status,
		},
		"next_after": func() int64 {
			if len(events) == 0 {
				return after
			}
			return events[len(events)-1].ID
		}(),
	})
}

func (s *Server) auditVerifyChain(w http.ResponseWriter, r *http.Request) {
	report, err := s.m.pg.VerifyAuditChain(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.recordVerificationAudit(r.Context(), "audit.chain.verified", map[string]any{
		"verified": report.Verified, "events_before": report.Events,
		"last_id": report.LastID, "head_hash": report.HeadHash,
		"broken_at_id": report.BrokenAtID, "reason": report.Reason,
	})
	writeJSON(w, 200, report)
}

// recordVerificationAudit logs a verification attempt after the checked state
// has been observed. Failure to append an audit event is logged but does not
// change the verification response already computed.
func (s *Server) recordVerificationAudit(ctx context.Context, eventType string, result map[string]any) {
	if s == nil || s.m == nil || s.m.pg == nil {
		return
	}
	status := "failed"
	if v, ok := result["verified"].(bool); ok && v {
		status = "ok"
	}
	if _, err := s.m.pg.AppendAuditEvent(ctx, db.AuditEventInput{
		EventType: eventType, Actor: "operator", Status: status, Payload: result,
	}); err != nil {
		log.Printf("[audit] %s: %v", eventType, err)
	}
}

func parseTraceLimit(r *http.Request) int {
	limit := 200
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if v, perr := strconv.Atoi(raw); perr == nil && v > 0 {
			limit = v
		}
	}
	return limit
}

func (s *Server) taskTraceBundle(ctx context.Context, t *db.Task, limit int) (map[string]any, error) {
	events, err := s.m.pg.ListTaskAuditEvents(ctx, t.ID, 0, limit)
	if err != nil {
		return nil, err
	}
	journal, err := s.m.pg.TaskJournalEntries(t.ID, limit)
	if err != nil {
		return nil, err
	}
	verify, err := s.m.pg.VerifyAuditChain(ctx)
	if err != nil {
		return nil, err
	}
	checkpoints, err := s.m.pg.ListAuditCheckpoints(ctx, 50)
	if err != nil {
		return nil, err
	}
	snapshot, err := s.m.pg.GetTaskPolicySnapshot(t.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"task": map[string]any{
			"id": t.ID, "name": t.Name, "mode": t.Mode, "status": t.Status,
			"description": t.Description, "goal": t.Goal,
			"parent_ref": t.ParentRef, "created_at": t.CreatedAt,
		},
		"policy":           modePolicyDescriptor(t.Mode),
		"audit_events":     events,
		"audit_count":      len(events),
		"tool_journal":     journal,
		"journal_count":    len(journal),
		"checkpoints":      checkpoints,
		"checkpoint_count": len(checkpoints),
		"policy_snapshot":  snapshot,
		"chain":            verify,
	}, nil
}

// taskPolicySnapshot returns the immutable mode policy pinned at task creation
// together with the current mode policy descriptor for comparison.
func (s *Server) taskPolicySnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	t, err := s.m.pg.GetTask(id)
	if err != nil || t == nil {
		writeErr(w, 404, "task not found")
		return
	}
	snapshot, err := s.m.pg.GetTaskPolicySnapshot(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"task_id": id, "mode": t.Mode, "current_policy": modePolicyDescriptor(t.Mode),
		"policy_snapshot": snapshot,
	})
}

// taskTrace returns the explainability view: task metadata, audit event chain
// for the task, durable tool journal rows and a verification result. It is
// intentionally read-only and never changes task state.
func (s *Server) taskTrace(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	t, err := s.m.pg.GetTask(id)
	if err != nil || t == nil {
		writeErr(w, 404, "task not found")
		return
	}
	bundle, err := s.taskTraceBundle(r.Context(), t, parseTraceLimit(r))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, bundle)
}

// taskTraceExport returns a self-describing JSON trace bundle with a
// manifest_sha256 over the canonical JSON of format/exported_at/bundle.
func (s *Server) taskTraceExport(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	t, err := s.m.pg.GetTask(id)
	if err != nil || t == nil {
		writeErr(w, 404, "task not found")
		return
	}
	bundle, err := s.taskTraceBundle(r.Context(), t, parseTraceLimit(r))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	exportDoc := map[string]any{
		"format":      "arnoex-trace-export/v1",
		"exported_at": time.Now().UTC().Format(time.RFC3339Nano),
		"bundle":      bundle,
	}
	raw, err := json.Marshal(exportDoc)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	sum := sha256.Sum256(raw)
	chainOK := false
	if report, ok := bundle["chain"].(*db.AuditVerifyReport); ok && report != nil {
		chainOK = report.Verified
	}
	exportDoc["manifest"] = map[string]any{
		"sha256":           hex.EncodeToString(sum[:]),
		"event_count":      bundle["audit_count"],
		"journal_count":    bundle["journal_count"],
		"checkpoint_count": bundle["checkpoint_count"],
		"chain_ok":         chainOK,
	}
	writeJSON(w, 200, exportDoc)
}

func (s *Server) securityModePolicy(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"policy_version": securityModePolicyVersion,
		"modes": []map[string]any{
			modePolicyDescriptor(db.TaskModePentest),
			modePolicyDescriptor(db.TaskModeShell),
		},
		"intranet_tool_names": "only exposed to explicit unrestricted tasks; normal tasks cannot select or construct them",
	})
}

// requireNormalizedMode is used by internal wiring/tests to validate the mode
// vocabulary at boundaries without inventing a third implicit mode.
func requireNormalizedMode(mode string) (string, error) {
	m, err := db.NormalizeTaskMode(mode)
	if err != nil {
		return "", fmt.Errorf("unsupported task mode %q", mode)
	}
	return m, nil
}
