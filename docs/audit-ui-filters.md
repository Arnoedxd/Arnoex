# Audit trace filters

The page opens on **审计事件** (`events`, selected task). Other tabs are **全局事件** (`global`, across tasks), **工具日志** (`journal`, tool log), **检查点** (`checkpoints`, audit checkpoints), and **模式与能力** (`policy`, modes and capabilities). Query parameters populate filters without selecting a tab.

## URL parameters

| Parameter | Effect |
| --- | --- |
| `task` | Selects the trace by task ID. If absent, the page keeps the current task or selects the first available task. |
| `event_filter` | Searches loaded task events. |
| `event_since` | Keeps task events at or after this timestamp. |
| `event_until` | Keeps task events at or before this timestamp. |
| `cp_filter` | Searches loaded checkpoints by ID, timestamp, head hash, key ID, signature, last event ID, or event count. |
| `cp_since` | Keeps checkpoints at or after this timestamp. |
| `cp_until` | Keeps checkpoints at or before this timestamp. |
| `global_filter` | Searches loaded global events. |
| `g_event_type` | Sends `event_type` to the global events API. |
| `g_actor` | Sends `actor` to the global events API. |
| `g_status` | Sends `status` to the global events API. |

Text searches trim the query and match case-insensitive substrings. Both event searches check event type, tool name, actor, status, intent ID, and task ID. Time filters compare `ts` locally using JavaScript `Date`; blank or invalid bounds are ignored. Example: `?task=42&event_filter=error&event_since=2026-01-01T09:00`.

## Load more

Pagination cursors belong to API requests, not the page URL.

- **Task events (200) and checkpoints (50):** Each list sends the last loaded ID as `after`, or `0` if empty. The cursor uses the full list before local filtering, not the last visible row or the response’s `next_after`.
- **Global events (200):** A reset sends `after=0` and replaces the list. Subsequent requests append rows and use the previous response’s `next_after`, retaining the request cursor if omitted.

Each list checks the number of rows returned before local filtering. A short page ends pagination; a full page permits another request.
