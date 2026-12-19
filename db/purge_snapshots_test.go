package db

import (
	"testing"
)

func TestTaskPurgeSnapshotPinsFirst(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatalf("SQLite unavailable (%v)", err)
	}
	defer d.Close()

	if snap, err := d.GetTaskPurgeSnapshot(9001); err != nil || snap != nil {
		t.Fatalf("absent snapshot = %+v err %v", snap, err)
	}
	first := &TaskPurgeSnapshot{
		TaskID:      9001,
		Revision:    "rev-first",
		Prompt:      "prompt-first",
		Tail:        "tail-first",
		RetryNudges: []string{"n1", "n2"},
	}
	if err := d.SaveTaskPurgeSnapshot(first); err != nil {
		t.Fatalf("SaveTaskPurgeSnapshot: %v", err)
	}
	// A second save for the same task is a no-op: the pinned snapshot stays.
	second := &TaskPurgeSnapshot{
		TaskID:      9001,
		Revision:    "rev-second",
		Prompt:      "prompt-second",
		Tail:        "tail-second",
		RetryNudges: []string{"x"},
	}
	if err := d.SaveTaskPurgeSnapshot(second); err != nil {
		t.Fatalf("SaveTaskPurgeSnapshot second: %v", err)
	}
	got, err := d.GetTaskPurgeSnapshot(9001)
	if err != nil || got == nil {
		t.Fatalf("GetTaskPurgeSnapshot: %+v err %v", got, err)
	}
	if got.Revision != "rev-first" || got.Prompt != "prompt-first" || got.Tail != "tail-first" || len(got.RetryNudges) != 2 || got.RetryNudges[0] != "n1" {
		t.Fatalf("pinned snapshot changed: %+v", got)
	}
	// A different task gets its own snapshot.
	other := &TaskPurgeSnapshot{TaskID: 9002, Revision: "rev-other", Prompt: "p2", Tail: "t2", RetryNudges: []string{"z"}}
	if err := d.SaveTaskPurgeSnapshot(other); err != nil {
		t.Fatalf("SaveTaskPurgeSnapshot other: %v", err)
	}
	got2, err := d.GetTaskPurgeSnapshot(9002)
	if err != nil || got2 == nil || got2.Revision != "rev-other" || len(got2.RetryNudges) != 1 {
		t.Fatalf("other snapshot = %+v err %v", got2, err)
	}
}
