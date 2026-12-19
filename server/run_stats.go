package server

import (
	"net/http"
	"sync"
	"time"
)

// RunOutcomeStats counts worker/intent execution outcomes. Task-level wall-clock
// budgets remain unlimited; these counters exist to observe per-run wrap-ups and
// verify that a timeout only ends the current run rather than the whole task.
type RunOutcomeStats struct {
	Runs              int64 `json:"runs"`
	Done              int64 `json:"done"`
	Blocked           int64 `json:"blocked"`
	ExhaustedMaxTurns int64 `json:"exhausted_max_turns"`
	ExhaustedTimeout  int64 `json:"exhausted_timeout"`
	ExhaustedOther    int64 `json:"exhausted_other"`
	Stopped           int64 `json:"stopped"`
	Paused            int64 `json:"paused"`
	Interrupted       int64 `json:"interrupted"`
	Cancelled         int64 `json:"cancelled"`
	TaskTimeoutWrapup int64 `json:"task_timeout_wrapup"`
	Skipped           int64 `json:"skipped"`
	Other             int64 `json:"other"`
	TotalDurationMs   int64 `json:"total_duration_ms"`
}

func (s *RunOutcomeStats) add(outcome string, d time.Duration) {
	s.Runs++
	s.TotalDurationMs += d.Milliseconds()
	switch outcome {
	case "done":
		s.Done++
	case "blocked":
		s.Blocked++
	case "exhausted_max_turns":
		s.ExhaustedMaxTurns++
	case "exhausted_timeout":
		s.ExhaustedTimeout++
	case "exhausted":
		s.ExhaustedOther++
	case "stopped":
		s.Stopped++
	case "paused":
		s.Paused++
	case "interrupted":
		s.Interrupted++
	case "cancelled":
		s.Cancelled++
	case "task_timeout_wrapup":
		s.TaskTimeoutWrapup++
	case "skipped":
		s.Skipped++
	default:
		s.Other++
	}
}

// RunStatsCollector is process-local and resets on restart.
type RunStatsCollector struct {
	mu    sync.Mutex
	total RunOutcomeStats
	tasks map[string]*RunOutcomeStats
}

func newRunStatsCollector() *RunStatsCollector {
	return &RunStatsCollector{tasks: map[string]*RunOutcomeStats{}}
}

func (c *RunStatsCollector) record(taskID, outcome string, d time.Duration) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.total.add(outcome, d)
	s := c.tasks[taskID]
	if s == nil {
		s = &RunOutcomeStats{}
		c.tasks[taskID] = s
	}
	s.add(outcome, d)
}

// forget drops one task's per-task counters (task deletion); global totals are
// retained so operators can still see cumulative work over the process lifetime.
func (c *RunStatsCollector) forget(taskID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.tasks, taskID)
	c.mu.Unlock()
}

func (c *RunStatsCollector) snapshot() map[string]any {
	out := map[string]any{"total": RunOutcomeStats{}, "tasks": map[string]RunOutcomeStats{}}
	if c == nil {
		return out
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tasks := make(map[string]RunOutcomeStats, len(c.tasks))
	for k, v := range c.tasks {
		tasks[k] = *v
	}
	out["total"] = c.total
	out["tasks"] = tasks
	return out
}

func (s *Server) runStats(w http.ResponseWriter, r *http.Request) {
	if s.engine == nil {
		writeJSON(w, 200, map[string]any{"total": RunOutcomeStats{}, "tasks": map[string]RunOutcomeStats{}})
		return
	}
	writeJSON(w, 200, s.engine.runStats.snapshot())
}
