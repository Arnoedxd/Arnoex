# risk_summary

All nine standard attack probes return a common `risk_summary` object alongside
their detailed raw results. It is an advisory summary, not a confirmed
vulnerability verdict.

| Field | Type | Meaning |
| --- | --- | --- |
| `signal` | boolean | Whether the probe observed a candidate differential or marker |
| `suggested_severity` | string | Advisory severity: `info`, `medium`, `high`, or caller-supplied value |
| `reasons` | string[] | Observed reasons that contributed to the signal; empty array when none |
| `manual_review_required` | boolean | Always `true` for standard probes |
| `next_action` | string | Suggested next step based on whether a signal was observed |

## Severity Behavior

- Empty `suggested_severity` defaults to `info`.
- A `signal=true` result with no explicit severity is promoted to `medium`.
- A caller-supplied severity is preserved, including `high` and `low`.
- `reasons` is always a slice; nil input becomes an empty array.

## Usage

1. Use `signal` and `reasons` to prioritize manual verification.
2. Use `next_action` to choose the smallest confirming follow-up request.
3. A `signal=true` result must not be registered as a confirmed finding until
   real response evidence is collected and reviewed.

The implementation lives in `server/probe_summary.go`; structure tests are in
`server/probe_summary_test.go`.
