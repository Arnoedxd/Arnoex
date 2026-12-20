package server

import (
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func TestTaskRoleProfileIDSelection(t *testing.T) {
	mainID, plannerID, workerID := int64(11), int64(12), int64(13)
	pt := &db.Task{
		LLMMainProfileID:    &mainID,
		LLMPlannerProfileID: &plannerID,
		LLMWorkerProfileID:  &workerID,
	}
	if got := taskRoleProfileIDFromDB(pt, "mainagent"); got != mainID {
		t.Fatalf("mainagent override = %d, want %d", got, mainID)
	}
	if got := taskRoleProfileIDFromDB(pt, "planner"); got != plannerID {
		t.Fatalf("planner override = %d, want %d", got, plannerID)
	}
	if got := taskRoleProfileIDFromDB(pt, "worker"); got != workerID {
		t.Fatalf("worker override = %d, want %d", got, workerID)
	}
	if got := taskRoleProfileIDFromDB(pt, "goals"); got != 0 {
		t.Fatalf("goals should not use role override, got %d", got)
	}
}

func TestTaskRoleProfileIDFromLiveTask(t *testing.T) {
	workerID := int64(21)
	task := &Task{LLMWorkerProfileID: &workerID}
	if got := taskRoleProfileIDFromTask(task, "worker"); got != workerID {
		t.Fatalf("live worker override = %d, want %d", got, workerID)
	}
	if got := taskRoleProfileIDFromTask(task, "planner"); got != 0 {
		t.Fatalf("live planner override = %d, want 0", got)
	}
}
