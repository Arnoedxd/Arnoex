# Audit events CSV quickstart

Choose the scope of your export:

- `GET /api/audit/events.csv` includes all tasks and events without a task. Set `task_id` to a positive integer to select one task, or omit it or use `0` for all events.
- `GET /api/tasks/{id}/audit.csv` exports one task. Use a positive integer for `{id}`. The path determines the task, so the server ignores the `task_id` query parameter.

## Filter and download

Both endpoints combine optional filters with AND. `event_type`, `tool` (matches `tool_name`), `actor`, and `status` match exactly after trimming whitespace. Blank values disable the filter.

Use `since` for the start time and `until` for the end time. Each accepts an RFC 3339 timestamp with a time zone and optional fractional seconds. Invalid timestamps or invalid task IDs return HTTP 400.

Set `BASE_URL` to the service origin without a trailing slash and use the service's usual authentication settings.

```sh
curl -fsS "$BASE_URL/api/audit/events.csv?since=2026-01-01T00:00:00Z&until=2026-01-02T00:00:00Z" -o events.csv
curl -fsS "$BASE_URL/api/tasks/7/audit.csv?event_type=tool.completed&status=completed" -o task-7.csv
```

## Check the CSV

Both endpoints return a UTF-8 attachment named `arnoex-audit-events.csv`. The examples use `-o` to save each export under a distinct local name.

Each export contains a header and up to **10,000 matching rows** in ascending `id` order. CSV ignores `after` and `limit`. If you receive 10,000 rows, narrow the time range or use [JSON pagination](audit-events-api.md) to retrieve all matches.

The 15 columns appear in this order:

```csv
id,ts,task_id,task_mode,event_type,actor,intent_id,run_id,tool_call_id,tool_name,status,payload_sha256,prev_hash,event_hash,payload_json
```
