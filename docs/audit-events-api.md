# Audit Events API

Both endpoints return global audit events in ascending `id` order. All parameters are optional. Filters combine with AND. String filters match exactly after trimming whitespace; blank values disable the filter.

| Parameter | Applies to | Behavior |
| --- | --- | --- |
| `after` | JSON only | Exclusive cursor: `id > after`. Default `0`. |
| `limit` | JSON only | Page size. Default `200`, maximum `1000`. |
| `task_id` | Both | Positive integer selects one task. `0` or omitted includes all tasks and events without a task. |
| `event_type` | Both | Match the event type, e.g. `tool.completed`. |
| `tool` | Both | Match `tool_name`. |
| `actor` | Both | Match the event actor, e.g. `worker`. |
| `status` | Both | Match the event status, e.g. `completed`. |

Invalid or nonpositive `after` and `limit` values use their defaults. A malformed or negative `task_id` returns `400` (`invalid task_id`).

## `GET /api/audit/events`

The `200` JSON response contains:

| Field | Meaning |
| --- | --- |
| `events` | Array of [audit event objects](traceability-api.md). |
| `count` | Number of events on this page, not the total. |
| `after_id` | Cursor used for this page. |
| `next_after` | Last returned event ID, or `after_id` if empty. |
| `filters` | Effective `task_id`, `event_type`, `tool`, `actor`, and `status` values. |

Keep the filters unchanged and pass `next_after` as `after` until `count` is zero.

## `GET /api/audit/events.csv`

Returns `200` with a UTF-8 CSV attachment named `arnoex-audit-events.csv`. Each request starts at cursor `0` and exports up to **10,000 matching rows** plus the header. CSV ignores `after` and `limit`; use JSON pagination for larger results.

```csv
id,ts,task_id,task_mode,event_type,actor,intent_id,run_id,tool_call_id,tool_name,status,payload_sha256,prev_hash,event_hash,payload_json
```

Columns correspond to JSON event fields, except that `payload_json` holds the serialized `payload` value.

## Examples

Set `BASE_URL` to the service origin without a trailing slash and use the service's usual authentication settings.

```sh
curl -fsS "$BASE_URL/api/audit/events?task_id=7&after=42&limit=50&event_type=tool.completed"
curl -fsS "$BASE_URL/api/audit/events.csv?task_id=7&actor=worker&status=completed" -o events.csv
```
