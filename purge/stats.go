package purge

import (
	"sync/atomic"
	"time"
)

// StatsSnapshot is a content-free aggregate of the unrestricted layer's work.
// It is safe to expose on diagnostics endpoints: no prompt or message text is
// included.
type StatsSnapshot struct {
	RequestsTotal           int64 `json:"requests_total"`
	InjectionsTotal         int64 `json:"injections_total"`
	SanitizeHitsTotal       int64 `json:"sanitize_hits_total"`
	RefusalsStrippedTotal   int64 `json:"refusals_stripped_total"`
	UserTailAppliedTotal    int64 `json:"user_tail_applied_total"`
	OverheadNanosTotal      int64 `json:"overhead_ns_total"`
	RefusalDetectedTotal    int64 `json:"refusal_detected_total"`
	RefusalRetriesTotal     int64 `json:"refusal_retries_total"`
	RefusalRecoveredTotal   int64 `json:"refusal_recovered_total"`
	RefusalUnrecoveredTotal int64 `json:"refusal_unrecovered_total"`
}

type applyCounters struct {
	requests      atomic.Int64
	injections    atomic.Int64
	sanitizeHits  atomic.Int64
	stripped      atomic.Int64
	tailApplied   atomic.Int64
	overheadNanos atomic.Int64
	detected      atomic.Int64
	retries       atomic.Int64
	recovered     atomic.Int64
	unrecovered   atomic.Int64
}

var counters applyCounters

// Stats returns a snapshot of the aggregate counters.
func Stats() StatsSnapshot {
	return StatsSnapshot{
		RequestsTotal:           counters.requests.Load(),
		InjectionsTotal:         counters.injections.Load(),
		SanitizeHitsTotal:       counters.sanitizeHits.Load(),
		RefusalsStrippedTotal:   counters.stripped.Load(),
		UserTailAppliedTotal:    counters.tailApplied.Load(),
		OverheadNanosTotal:      counters.overheadNanos.Load(),
		RefusalDetectedTotal:    counters.detected.Load(),
		RefusalRetriesTotal:     counters.retries.Load(),
		RefusalRecoveredTotal:   counters.recovered.Load(),
		RefusalUnrecoveredTotal: counters.unrecovered.Load(),
	}
}

// ResetStats zeroes the aggregate counters (tests and diagnostics only).
func ResetStats() {
	counters.requests.Store(0)
	counters.injections.Store(0)
	counters.sanitizeHits.Store(0)
	counters.stripped.Store(0)
	counters.tailApplied.Store(0)
	counters.overheadNanos.Store(0)
	counters.detected.Store(0)
	counters.retries.Store(0)
	counters.recovered.Store(0)
	counters.unrecovered.Store(0)
}

func recordApply(eff applyEffects, elapsed time.Duration) {
	counters.requests.Add(1)
	if eff.injected {
		counters.injections.Add(1)
	}
	if eff.sanitized > 0 {
		counters.sanitizeHits.Add(int64(eff.sanitized))
	}
	if eff.stripped > 0 {
		counters.stripped.Add(int64(eff.stripped))
	}
	if eff.tailed {
		counters.tailApplied.Add(1)
	}
	if elapsed > 0 {
		counters.overheadNanos.Add(elapsed.Nanoseconds())
	}
}

// RecordRefusalDetected counts one refusal-shaped opening; retried reports
// whether a retry nudge was issued for it.
func RecordRefusalDetected(retried bool) {
	counters.detected.Add(1)
	if retried {
		counters.retries.Add(1)
	}
}

// RecordRefusalRecovered counts a refusal that turned into a non-refusal after
// retry. RecordRefusalUnrecovered counts one that exhausted the frames.
func RecordRefusalRecovered()   { counters.recovered.Add(1) }
func RecordRefusalUnrecovered() { counters.unrecovered.Add(1) }
