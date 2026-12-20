package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/Arnoedxd/Arnoex/db"
)

// recoveryReport summarizes one task's startup recovery pass.
type recoveryReport struct {
	AutoRecovered  int
	NeedsReconcile int
	ApprovalParked int
}

// classifyRunJournal inspects the journal rows of an intent and returns:
//   - runID of the latest run recorded for this intent;
//   - sideEffects: unique tool names that actually ran (started/completed/failed)
//     in that run and are classified as potentially side-effecting;
//   - readOnlyStarted: unfinished read-only calls in that run (safe to abandon).
func classifyRunJournal(entries []*db.ToolJournalEntry) (runID string, sideEffects []string, readOnlyStarted int) {
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i] != nil && strings.TrimSpace(entries[i].RunID) != "" {
			runID = entries[i].RunID
			break
		}
	}
	if runID == "" {
		return "", nil, 0
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if e == nil || e.RunID != runID || !e.SideEffect {
			continue
		}
		switch e.Status {
		case db.ToolJournalStarted, db.ToolJournalCompleted, db.ToolJournalFailed:
			if !seen[e.ToolName] {
				seen[e.ToolName] = true
				sideEffects = append(sideEffects, e.ToolName)
			}
		}
	}
	for _, e := range entries {
		if e != nil && e.RunID == runID && !e.SideEffect && e.Status == db.ToolJournalStarted {
			readOnlyStarted++
		}
	}
	return runID, sideEffects, readOnlyStarted
}

func (s *Server) emitRecoveryActivity(t *Task, summary, detail string) {
	if s == nil || s.engine == nil || t == nil {
		return
	}
	s.engine.emitActivity(t, db.Activity{Worker: "recovery", Kind: "recovery", Summary: summary, Detail: detail})
}

// recoverInterruptedTask performs durable startup recovery for one task.
//
// ResetRunningIntents preserves approval-parked intents and resets other stale
// running intents to open. For each formerly-running intent we then consult the
// tool journal of its latest worker run:
//   - if any side-effecting tool actually ran (started/completed/failed), the
//     intent is blocked with recovery_needs_reconcile instead of being blindly
//     replayed; started rows become unknown until an operator reconciles;
//   - otherwise (no journal / read-only only) the intent stays open and is
//     automatically re-claimed; unfinished read-only rows become abandoned.
func (s *Server) recoverInterruptedTask(t *Task) recoveryReport {
	var rep recoveryReport
	if t == nil || t.Store == nil {
		return rep
	}
	running, err := t.Store.RunningIntents()
	if err != nil {
		log.Printf("[recovery] task %s list running intents: %v", t.ID, err)
		return rep
	}
	if n, rerr := t.Store.ResetRunningIntents(); rerr != nil {
		log.Printf("[recovery] task %s reset running intents: %v", t.ID, rerr)
		return rep
	} else if n > 0 {
		log.Printf("[recovery] task %s reset %d stale running intents", t.ID, n)
	}
	for _, intent := range running {
		if intent == nil {
			continue
		}
		cur, gerr := t.Store.GetNode(intent.ID)
		if gerr != nil || cur == nil {
			continue
		}
		if cur.State == "running" {
			rep.ApprovalParked++
			continue
		}
		entries, jerr := t.Store.IntentJournalEntries(intent.ID)
		if jerr != nil {
			log.Printf("[recovery] task %s intent %d journal: %v", t.ID, intent.ID, jerr)
			continue
		}
		runID, sideTools, readOnlyStarted := classifyRunJournal(entries)
		if len(sideTools) > 0 {
			if runID != "" {
				if _, merr := t.Store.MarkRunJournal(runID, []string{db.ToolJournalStarted}, db.ToolJournalUnknown); merr != nil {
					log.Printf("[recovery] task %s intent %d mark unknown: %v", t.ID, intent.ID, merr)
				}
			}
			if berr := t.Store.SetIntentBlockedReason(intent.ID, db.IntentBlockedRecoveryReconcile); berr != nil {
				log.Printf("[recovery] task %s intent %d block: %v", t.ID, intent.ID, berr)
				continue
			}
			rep.NeedsReconcile++
			summary := fmt.Sprintf("恢复：意图 #%d 需对账后重跑（中断运行涉及副作用工具：%s）", intent.ID, strings.Join(sideTools, ", "))
			detail := fmt.Sprintf("run_id=%s; blocked_reason=%s; 调用 POST /api/recovery/intents/%d/reconcile 确认对账后重新入队",
				runID, db.IntentBlockedRecoveryReconcile, intent.ID)
			s.emitRecoveryActivity(t, summary, detail)
			log.Printf("[recovery] task %s %s", t.ID, summary)
			continue
		}
		if runID != "" && readOnlyStarted > 0 {
			if _, merr := t.Store.MarkRunJournal(runID, []string{db.ToolJournalStarted}, db.ToolJournalAbandoned); merr != nil {
				log.Printf("[recovery] task %s intent %d abandon read-only: %v", t.ID, intent.ID, merr)
			}
		}
		rep.AutoRecovered++
		summary := fmt.Sprintf("恢复：意图 #%d 已自动重新入队（无未对账副作用调用）", intent.ID)
		detail := fmt.Sprintf("run_id=%s; abandoned_read_only=%d", runID, readOnlyStarted)
		s.emitRecoveryActivity(t, summary, detail)
		log.Printf("[recovery] task %s %s", t.ID, summary)
	}
	if s.m != nil && s.m.pg != nil {
		if _, aerr := s.m.pg.AppendAuditEvent(context.Background(), db.AuditEventInput{
			TaskID: mustTaskIDForAudit(t), EventType: "recovery.completed", Actor: "system", Status: "ok",
			Payload: map[string]any{
				"auto_recovered": rep.AutoRecovered, "needs_reconcile": rep.NeedsReconcile, "approval_parked": rep.ApprovalParked,
			},
		}); aerr != nil {
			log.Printf("[audit] recovery.completed task=%s: %v", t.ID, aerr)
		}
	}
	return rep
}

func mustTaskIDForAudit(t *Task) int64 {
	if t == nil {
		return 0
	}
	id, _ := strconv.ParseInt(t.ID, 10, 64)
	return id
}

// reconcileRecoveryIntent marks unknown/started journal rows of the intent as
// reconciled and reopens a recovery-blocked intent so the running engine can
// claim it again.
func (s *Server) reconcileRecoveryIntent(t *Task, intentID int64) (int64, bool, error) {
	if t == nil || t.Store == nil {
		return 0, false, fmt.Errorf("task not found")
	}
	n, err := t.Store.GetNode(intentID)
	if err != nil {
		return 0, false, err
	}
	if n == nil || n.Kind != db.KindIntent {
		return 0, false, fmt.Errorf("intent not found")
	}
	rows, err := t.Store.ReconcileJournalForIntent(intentID)
	if err != nil {
		return 0, false, err
	}
	reopened := false
	if n.State == "blocked" && n.BlockedReason == db.IntentBlockedRecoveryReconcile {
		ok, rerr := t.Store.ReopenIntent(intentID)
		if rerr != nil {
			return rows, false, rerr
		}
		reopened = ok
		if reopened {
			s.emitRecoveryActivity(t, fmt.Sprintf("对账完成：意图 #%d 已重新入队（清理 %d 条未决工具记录）", intentID, rows), "operator reconcile")
			if s.engine != nil {
				t.Notify()
			}
		}
	}
	return rows, reopened, nil
}

// recoverySummary lists unresolved tool-journal rows and intents parked waiting
// for operator reconciliation.
func (s *Server) recoverySummary(w http.ResponseWriter, r *http.Request) {
	unresolved, err := s.m.pg.UnresolvedJournal(200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	blocked, err := s.m.pg.RecoveryBlockedIntents(200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"counts":             map[string]any{"unresolved_journal": len(unresolved), "blocked_intents": len(blocked)},
		"unresolved_journal": unresolved,
		"blocked_intents":    blocked,
	})
}

// recoveryReconcile reconciles and reopens a recovery-blocked intent.
func (s *Server) recoveryReconcile(w http.ResponseWriter, r *http.Request) {
	intentID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || intentID <= 0 {
		writeErr(w, 400, "无效 intent id")
		return
	}
	taskID, err := s.m.pg.TaskIDForIntent(intentID)
	if err != nil {
		writeErr(w, 404, "intent 不存在")
		return
	}
	t, ok := s.m.Task(strconv.FormatInt(taskID, 10))
	if !ok || t == nil {
		writeErr(w, 404, "task 不存在")
		return
	}
	rows, reopened, err := s.reconcileRecoveryIntent(t, intentID)
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "intent_id": intentID, "task_id": taskID,
		"reconciled_rows": rows, "reopened": reopened,
	})
}
