package server

import (
	"testing"
	"time"
)

func TestRunStatsCollector(t *testing.T) {
	c := newRunStatsCollector()
	c.record("1", "done", 1500*time.Millisecond)
	c.record("1", "exhausted_timeout", 1200*time.Second)
	c.record("2", "blocked", time.Second)
	snap := c.snapshot()
	total, ok := snap["total"].(RunOutcomeStats)
	if !ok {
		t.Fatalf("total type = %T", snap["total"])
	}
	if total.Runs != 3 || total.Done != 1 || total.ExhaustedTimeout != 1 || total.Blocked != 1 {
		t.Fatalf("unexpected total stats: %+v", total)
	}
	if total.TotalDurationMs != 1500+1200000+1000 {
		t.Fatalf("unexpected total duration: %d", total.TotalDurationMs)
	}
	tasks, ok := snap["tasks"].(map[string]RunOutcomeStats)
	if !ok {
		t.Fatalf("tasks type = %T", snap["tasks"])
	}
	if tasks["1"].Runs != 2 || tasks["1"].ExhaustedTimeout != 1 || tasks["2"].Blocked != 1 {
		t.Fatalf("unexpected per-task stats: %+v", tasks)
	}
	c.forget("1")
	snap = c.snapshot()
	tasks = snap["tasks"].(map[string]RunOutcomeStats)
	if _, ok := tasks["1"]; ok {
		t.Fatalf("task 1 stats should be forgotten: %+v", tasks)
	}
	total = snap["total"].(RunOutcomeStats)
	if total.Runs != 3 || total.Done != 1 || total.ExhaustedTimeout != 1 || total.Blocked != 1 {
		t.Fatalf("global totals must survive forget: %+v", total)
	}
}
