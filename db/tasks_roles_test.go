package db

import "testing"

func TestTaskRoleLLMOverridesPersistence(t *testing.T) {
	d, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	created, err := d.CreateTaskWithOptions("desc", "goal", TaskCreateOptions{Name: "role-test"})
	if err != nil {
		t.Fatal(err)
	}
	mainID, err := d.SaveProfile(&LLMProfile{Name: "role-main", Format: "openai", Model: "m1", APIKey: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	plannerID, err := d.SaveProfile(&LLMProfile{Name: "role-planner", Format: "openai", Model: "m2", APIKey: "k2"})
	if err != nil {
		t.Fatal(err)
	}
	workerID, err := d.SaveProfile(&LLMProfile{Name: "role-worker", Format: "openai", Model: "m3", APIKey: "k3"})
	if err != nil {
		t.Fatal(err)
	}
	created, err = d.CreateTaskWithOptions("desc2", "goal2", TaskCreateOptions{
		LLMMainProfileID: &mainID, LLMPlannerProfileID: &plannerID, LLMWorkerProfileID: &workerID,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.GetTask(created.ID)
	if err != nil || got == nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.LLMMainProfileID == nil || *got.LLMMainProfileID != mainID || got.LLMPlannerProfileID == nil || *got.LLMPlannerProfileID != plannerID || got.LLMWorkerProfileID == nil || *got.LLMWorkerProfileID != workerID {
		t.Fatalf("create role overrides not persisted: %+v", got)
	}
	if err := d.SetTaskLLMRoleProfiles(created.ID, nil, &plannerID, nil); err != nil {
		t.Fatal(err)
	}
	got, _ = d.GetTask(created.ID)
	if got.LLMMainProfileID != nil || got.LLMWorkerProfileID != nil || got.LLMPlannerProfileID == nil || *got.LLMPlannerProfileID != plannerID {
		t.Fatalf("role override update mismatch: %+v", got)
	}
}

func TestReplaceTaskLLMConfigAtomic(t *testing.T) {
	d, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p1, err := d.SaveProfile(&LLMProfile{Name: "cfg-1", Format: "openai", Model: "m1", APIKey: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := d.SaveProfile(&LLMProfile{Name: "cfg-2", Format: "openai", Model: "m2", APIKey: "k2"})
	if err != nil {
		t.Fatal(err)
	}
	created, err := d.CreateTaskWithOptions("desc", "goal", TaskCreateOptions{Name: "atomic-test"})
	if err != nil {
		t.Fatal(err)
	}
	mainID, plannerID, workerID := p1, p2, p1
	if err := d.ReplaceTaskLLMConfig(created.ID, []int64{p1, p2}, p1, &mainID, &plannerID, &workerID); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetTask(created.ID)
	if err != nil || got == nil {
		t.Fatalf("GetTask: %v", err)
	}
	if len(got.LLMProfileIDs) != 2 || got.LLMProfileIDs[0] != p1 || got.LLMProfileIDs[1] != p2 {
		t.Fatalf("chain mismatch: %+v", got.LLMProfileIDs)
	}
	if got.LLMMainProfileID == nil || *got.LLMMainProfileID != mainID || got.LLMPlannerProfileID == nil || *got.LLMPlannerProfileID != plannerID || got.LLMWorkerProfileID == nil || *got.LLMWorkerProfileID != workerID {
		t.Fatalf("role overrides mismatch: %+v", got)
	}
	// Invalid active profile must fail the whole transaction and leave the
	// previously committed chain and role overrides untouched.
	if err := d.ReplaceTaskLLMConfig(created.ID, []int64{p2}, p1, nil, nil, nil); err == nil {
		t.Fatal("expected active profile not in chain to fail")
	}
	got, _ = d.GetTask(created.ID)
	if len(got.LLMProfileIDs) != 2 || got.LLMMainProfileID == nil || *got.LLMMainProfileID != mainID {
		t.Fatalf("failed transaction changed task: %+v", got)
	}
}
