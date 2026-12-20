package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Arnoedxd/Arnoex/db"
)

// allAuditCheckpoints pages through every stored checkpoint up to max rows.
// Verification/export must not silently stop at the first 200 rows.
func (s *Server) allAuditCheckpoints(ctx context.Context, max int) ([]*db.AuditCheckpoint, error) {
	if max <= 0 {
		max = 10000
	}
	all := make([]*db.AuditCheckpoint, 0)
	after := int64(0)
	for {
		page, err := s.m.pg.ListAuditCheckpointsAfter(ctx, after, 200)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		all = append(all, page...)
		if len(all) > max {
			return nil, fmt.Errorf("audit checkpoints exceed limit %d", max)
		}
		after = page[len(page)-1].ID
		if len(page) < 200 {
			break
		}
	}
	return all, nil
}

const auditKeyFilename = "audit.key"

// loadOrCreateAuditKey reads a dedicated HMAC key for audit checkpoints from
// keyDir (outside the browsable workspace). A missing key is generated once.
func loadOrCreateAuditKey(keyDir, dataDir string) ([]byte, error) {
	path := filepath.Join(keyDir, auditKeyFilename)
	if data, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(data))) >= 32 {
		return []byte(strings.TrimSpace(string(data))), nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("generate audit key: %w", err)
	}
	encoded := []byte(hex.EncodeToString(buf))
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return nil, fmt.Errorf("write audit key: %w", err)
	}
	log.Printf("[audit] signing key written to %s", path)
	// Keep the legacy dataDir key out of the browsable workspace if an earlier
	// build placed one there.
	if legacy := filepath.Join(dataDir, auditKeyFilename); legacy != path {
		if _, err := os.Stat(legacy); err == nil {
			_ = os.Remove(legacy)
		}
	}
	return encoded, nil
}

func auditKeyID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:8])
}

func auditCheckpointMessage(cp *db.AuditCheckpoint) []byte {
	return []byte(fmt.Sprintf("arnoex-audit-checkpoint-v%d\n%d\n%d\n%s\n%s\n%s",
		cp.Version, cp.LastEventID, cp.EventCount, cp.HeadHash, cp.KeyID, cp.Timestamp))
}

func signAuditCheckpoint(key []byte, cp *db.AuditCheckpoint) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(auditCheckpointMessage(cp))
	return hex.EncodeToString(mac.Sum(nil))
}

func verifyAuditCheckpointSignature(key []byte, cp *db.AuditCheckpoint) bool {
	if len(key) == 0 || cp == nil || len(cp.Signature) != 64 {
		return false
	}
	want := signAuditCheckpoint(key, cp)
	return subtle.ConstantTimeCompare([]byte(want), []byte(cp.Signature)) == 1
}

func auditTextDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// recordApprovalDecision appends one operator/guard decision event for an
// intercept approval. Failures are logged; the underlying approval flow has
// already committed and must not be reported as failed because of audit I/O.
func (s *Server) recordApprovalDecision(ctx context.Context, id int64, decision, reason string, editedLen int) {
	if s == nil || s.m == nil || s.m.pg == nil || id <= 0 {
		return
	}
	p, err := s.m.pg.GetInterceptPending(id)
	if err != nil || p == nil {
		log.Printf("[audit] approval.decided pending=%d lookup: %v", id, err)
		return
	}
	var tid int64
	if p.TaskID != nil {
		tid, _ = strconv.ParseInt(*p.TaskID, 10, 64)
	}
	payload := map[string]any{
		"pending_id": id, "agent": p.AgentName, "tool": p.ToolName,
		"decision": decision, "reason_sha256": auditTextDigest(reason),
		"edited_input_len": editedLen,
	}
	if _, aerr := s.m.pg.AppendAuditEvent(ctx, db.AuditEventInput{
		TaskID: tid, EventType: "approval.decided", Actor: "operator", Status: decision,
		ToolName: p.ToolName, Payload: payload,
	}); aerr != nil {
		log.Printf("[audit] approval.decided pending=%d: %v", id, aerr)
	}
}

// auditCreateCheckpoint signs the current verified audit head and persists the
// signed anchor. It refuses to sign a broken chain.
func (s *Server) auditCreateCheckpoint(w http.ResponseWriter, r *http.Request) {
	if len(s.auditKey) == 0 {
		writeErr(w, 500, "audit signing key not configured")
		return
	}
	report, err := s.m.pg.VerifyAuditChain(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if !report.Verified {
		writeJSON(w, 409, map[string]any{"created": false, "chain": report})
		return
	}
	cp := &db.AuditCheckpoint{
		Timestamp:   time.Now().UTC().Format(time.RFC3339Nano),
		LastEventID: report.LastID,
		EventCount:  report.Events,
		HeadHash:    report.HeadHash,
		KeyID:       auditKeyID(s.auditKey),
		Version:     1,
	}
	cp.Signature = signAuditCheckpoint(s.auditKey, cp)
	saved, err := s.m.pg.InsertAuditCheckpoint(r.Context(), cp)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if _, aerr := s.m.pg.AppendAuditEvent(r.Context(), db.AuditEventInput{
		EventType: "audit.checkpoint.created", Actor: "operator", Status: "ok",
		Payload: map[string]any{
			"checkpoint_id": saved.ID, "last_event_id": saved.LastEventID,
			"event_count": saved.EventCount, "head_hash": saved.HeadHash,
			"key_id": saved.KeyID, "version": saved.Version,
		},
	}); aerr != nil {
		log.Printf("[audit] checkpoint event append: %v", aerr)
	}
	writeJSON(w, 200, map[string]any{"created": true, "checkpoint": saved})
}

func (s *Server) auditListCheckpoints(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}
	after := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("after")); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v > 0 {
			after = v
		}
	}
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
	list, err := s.m.pg.ListAuditCheckpointsFiltered(r.Context(), after, limit, since, until)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	nextAfter := after
	if len(list) > 0 {
		nextAfter = list[len(list)-1].ID
	}
	writeJSON(w, 200, map[string]any{
		"count": len(list), "checkpoints": list, "after_id": after, "next_after": nextAfter,
		"filters": map[string]any{"since": since, "until": until},
	})
}

// auditVerifyCheckpoints validates signature, event hash and event count for
// every stored checkpoint, and also verifies the current chain.
func (s *Server) auditVerifyCheckpoints(w http.ResponseWriter, r *http.Request) {
	if len(s.auditKey) == 0 {
		writeErr(w, 500, "audit signing key not configured")
		return
	}
	ctx := r.Context()
	checkpoints, err := s.allAuditCheckpoints(ctx, 50000)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	chain, err := s.m.pg.VerifyAuditChain(ctx)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	result := map[string]any{
		"verified":    true,
		"checkpoints": len(checkpoints),
		"chain":       chain,
	}
	if len(checkpoints) == 0 {
		result["verified"] = false
		result["reason"] = "no signed checkpoints"
		s.recordVerificationAudit(ctx, "audit.checkpoints.verified", result)
		writeJSON(w, 200, result)
		return
	}
	keyID := auditKeyID(s.auditKey)
	for _, cp := range checkpoints {
		reason := ""
		switch {
		case cp == nil:
			reason = "nil checkpoint"
		case cp.KeyID != keyID:
			reason = "key_id mismatch"
		case !verifyAuditCheckpointSignature(s.auditKey, cp):
			reason = "signature mismatch"
		default:
			eventHash, countToID, qerr := s.m.pg.AuditEventAt(ctx, cp.LastEventID)
			if qerr != nil {
				reason = "event_missing"
			} else if eventHash != cp.HeadHash {
				reason = "head_hash mismatch"
			} else if countToID != cp.EventCount {
				reason = "event_count mismatch"
			}
		}
		if reason != "" {
			result["verified"] = false
			result["broken_at_id"] = cp.ID
			result["reason"] = reason
			s.recordVerificationAudit(ctx, "audit.checkpoints.verified", result)
			writeJSON(w, 200, result)
			return
		}
	}
	s.recordVerificationAudit(ctx, "audit.checkpoints.verified", result)
	writeJSON(w, 200, result)
}
