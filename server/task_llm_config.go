package server

import (
	"encoding/json"
	"net/http"
)

// updateTaskLLMConfig updates the task LLM chain and the three per-role
// overrides atomically in one SQLite transaction. It is the preferred endpoint
// for the task-detail popover; the older /llm and /llm-roles endpoints remain
// for compatibility and each only touches its own fields.
func (s *Server) updateTaskLLMConfig(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	var req struct {
		LLMProfileIDs      []int64 `json:"llm_profile_ids"`
		ActiveLLMProfileID *int64  `json:"active_llm_profile_id"`
		LLMMainProfileID    *int64 `json:"llm_main_profile_id"`
		LLMPlannerProfileID *int64 `json:"llm_planner_profile_id"`
		LLMWorkerProfileID  *int64 `json:"llm_worker_profile_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	if err := s.validateTaskProfileIDs(req.LLMProfileIDs); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.validateTaskRoleProfileIDs(req.LLMMainProfileID, req.LLMPlannerProfileID, req.LLMWorkerProfileID); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	active := int64(0)
	if req.ActiveLLMProfileID != nil {
		active = *req.ActiveLLMProfileID
	}
	reopened, err := s.m.ReplaceTaskLLMConfig(t.ID, req.LLMProfileIDs, active, req.LLMMainProfileID, req.LLMPlannerProfileID, req.LLMWorkerProfileID)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	t.Notify()
	go s.reconcileConcurrency()
	llmState := t.llmStateSnapshot()
	mainID, plannerID, workerID := t.llmRoleSnapshot()
	writeJSON(w, 200, map[string]any{
		"id":                      t.ID,
		"llm_profile_ids":         llmState.ProfileIDs,
		"active_llm_profile_id":   llmState.ActiveID,
		"llm_failover_state":      llmState.FailoverState,
		"reopened_intents":        reopened,
		"llm_main_profile_id":     mainID,
		"llm_planner_profile_id":  plannerID,
		"llm_worker_profile_id":   workerID,
	})
}
