package server

import (
	"net/http"

	"github.com/Arnoedxd/Arnoex/db"
)

// taskModeMatches decides which tasks a list filter returns:
//   - ""/"pentest"/"normal": regular tasks only (shell-mode tasks are hidden)
//   - "shell": shell-mode tasks only
//   - "all": every task
func taskModeMatches(mode, filter string) bool {
	if mode == "" {
		mode = db.TaskModePentest
	}
	switch filter {
	case "", db.TaskModePentest, "normal":
		return mode != db.TaskModeShell
	case db.TaskModeShell, "unrestricted", "unlimited", "无限制":
		return mode == db.TaskModeShell
	case "all":
		return true
	default:
		return mode != db.TaskModeShell
	}
}

// taskListPayload builds the task list + metrics projection used by both the
// regular task page (mode=pentest) and the isolated shell workbench (mode=shell).
func (s *Server) taskListPayload(modeFilter string) map[string]any {
	active := ""
	if t := s.m.ActiveTask(); t != nil {
		active = t.ID
	}
	list := s.m.List()
	metrics, _ := s.m.PG().TaskListMetricsAll()
	archiveBlockers, _ := s.m.PG().TaskArchiveBlockers()
	dtos := make([]TaskDTO, 0, len(list))
	for _, t := range list {
		if !taskModeMatches(t.Mode, modeFilter) {
			continue
		}
		dto := taskDTO(t, s.resolvedTaskStatus(t))
		applyTaskArchiveBlocker(&dto, archiveBlockers)
		metric := metrics[t.ExpID]
		dto.Tokens = tokenTotalDTO(metric.Tokens)
		dto.LastActivity = metric.LastActivity
		if live := s.engine.LastActivity(t.ID); live > dto.LastActivity {
			dto.LastActivity = live
		}
		dto.GoalsTotal = metric.Goals.Total
		dto.GoalsMet = metric.Goals.Met
		dto.InFlight = metric.RunningIntents
		dto.Findings = FindingSeverityDTO{
			Critical: metric.Findings.Critical,
			High:     metric.Findings.High,
			Medium:   metric.Findings.Medium,
			Low:      metric.Findings.Low,
		}
		dtos = append(dtos, dto)
	}
	return map[string]any{"tasks": dtos, "active": active}
}

// listShellTasks lists only shell-mode tasks (the isolated WebShell workbench).
func (s *Server) listShellTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.taskListPayload(db.TaskModeShell))
}

// createShellTask creates a task in shell mode; it is invisible to the regular
// task page and gets the unrestricted Guard + WebShell agent toolset.
func (s *Server) createShellTask(w http.ResponseWriter, r *http.Request) {
	s.createTaskWithMode(w, r, db.TaskModeShell)
}
