# Traceability API Reference

This document describes the traceability endpoints added to ARNOEX and the
`audit_events` table that backs them. All routes are under the server's normal
authentication middleware.

## 1. `GET /api/tasks/{id}/audit`

Returns append-only audit events for one task in ascending `id` order.

Query parameters:

| Name | Type | Default | Description |
| --- | --- | --- | --- |
| `after` | integer | `0` | Return only events whose `id` is greater than this cursor |
| `limit` | integer | `200` | Maximum events to return (DB clamps to 1000) |
| `event_type` | string | empty | Optional exact filter on `event_type` |
| `tool` | string | empty | Optional exact filter on `tool_name` |
| `since` | RFC3339 time | empty | Optional inclusive lower bound on event `ts` |
| `until` | RFC3339 time | empty | Optional inclusive upper bound on event `ts` |
| `actor` | string | empty | Optional exact filter on `actor` |
| `status` | string | empty | Optional exact filter on `status` |

Response fields:

| Field | Description |
| --- | --- |
| `task_id` | Numeric task id |
| `mode` | Stored task mode (`pentest` or `shell`) |
| `policy` | Mode policy descriptor (same shape as `/api/security/mode-policy` items) |
| `events` | Array of audit event objects |
| `count` | Number of returned events |
| `after_id` | Cursor used for this query |
| `next_after` | Last returned event id, or `after_id` when empty |
| `filters` | Echo of the optional `event_type` / `tool` filters |

Each audit event contains:

```json
{
  "id": 42,
  "ts": "2026-12-19T23:50:00.1234567Z",
  "task_id": 7,
  "task_mode": "pentest",
  "event_type": "tool.completed",
  "actor": "worker",
  "intent_id": 31,
  "run_id": "intent-31-1766169000000000000",
  "tool_call_id": "call-1",
  "tool_name": "waf_probe",
  "status": "completed",
  "payload": {"journal_id": 12, "output_sha256": "…", "is_error": false},
  "payload_sha256": "…",
  "prev_hash": "…",
  "event_hash": "…"
}
```

Status codes: `200` on success, `400` for an invalid task id, `404` when the
task does not exist, `500` for database failures.

## 2. `GET /api/tasks/{id}/trace`

Returns a combined trace view for one task:

```json
{
  "task": {
    "id": 7,
    "name": "example",
    "mode": "pentest",
    "status": "running",
    "description": "…",
    "goal": "…",
    "parent_ref": "",
    "created_at": "2026-12-19T23:50:00Z"
  },
  "policy": {"mode": "pentest", "display_mode": "standard"},
  "audit_events": [],
  "audit_count": 0,
  "tool_journal": [],
  "journal_count": 0,
  "chain": {
    "verified": true,
    "events": 0,
    "head_hash": "0000000000000000000000000000000000000000000000000000000000000000"
  }
}
```

Query parameter `limit` defaults to `200`; it is applied independently to both
`audit_events` and `tool_journal` (latest rows for the journal, earliest rows
for audit events). `chain` is the result of verifying the entire global audit
ledger.

## 3. `GET /api/tasks/{id}/export`

Returns a self-describing JSON bundle:

```json
{
  "format": "arnoex-trace-export/v1",
  "exported_at": "2026-12-19T23:50:00Z",
  "bundle": {
    "task": {},
    "policy": {},
    "audit_events": [],
    "audit_count": 0,
    "tool_journal": [],
    "journal_count": 0,
    "checkpoints": [],
    "checkpoint_count": 0,
    "chain": {}
  },
  "manifest": {
    "sha256": "…",
    "event_count": 0,
    "journal_count": 0,
    "checkpoint_count": 0,
    "chain_ok": true
  }
}
```

`manifest.sha256` is SHA-256 over the canonical JSON encoding of the object
containing `format`, `exported_at`, and `bundle` (before `manifest` is added).
`chain_ok` mirrors `bundle.chain.verified`.

## 3.1 Signed audit checkpoints

### `POST /api/audit/checkpoint`

Verifies the current audit chain and, only when valid, signs a checkpoint of
the current head. The response contains `created: true` and the checkpoint:

```json
{
  "created": true,
  "checkpoint": {
    "id": 1,
    "ts": "2026-12-20T00:00:00Z",
    "last_event_id": 120,
    "event_count": 120,
    "head_hash": "…",
    "key_id": "…",
    "version": 1,
    "signature": "…"
  }
}
```

The server returns `409` with `created: false` if the chain verification fails.
After saving the checkpoint it appends an `audit.checkpoint.created` audit
event.

### `GET /api/audit/checkpoints?limit=50&after=0`

Returns `{ "count": n, "checkpoints": [...], "after_id": 0, "next_after": n }`
ordered by checkpoint id; `after` is an exclusive id cursor.
Optional `since` / `until` RFC3339 bounds filter checkpoints by `ts` inclusively.

### `POST /api/audit/checkpoints/verify`

Checks every stored checkpoint against the dedicated audit HMAC key, the event
hash at `last_event_id`, and the event count up to that event. It also returns
the current ledger `chain` verification report. A missing key is an error; an
empty checkpoint set returns `verified: false` with a reason.

## 4. `POST /api/audit/verify`

Walks the complete global `audit_events` table in `id` order and checks each
event's payload hash, previous-hash link, and event hash. Response:

```json
{
  "verified": true,
  "events": 120,
  "first_id": 1,
  "last_id": 120,
  "head_hash": "…"
}
```

When a check fails, `verified` is `false`, `broken_at_id` is the first invalid
row, and `reason` names the failed check (`payload_sha256 mismatch`,
`prev_hash mismatch`, or `event_hash mismatch`).

## 4.1 `GET /api/audit/events`

Cursor-paginated global ledger view for operator actions and all task events:

| Name | Type | Default | Description |
| --- | --- | --- | --- |
| `after` | integer | `0` | exclusive event id cursor |
| `limit` | integer | `200` | page size (DB clamps to 1000) |
| `task_id` | integer | `0` | optional positive task filter; `0`/omitted means all |
| `event_type` | string | empty | optional exact event type filter |
| `tool` | string | empty | optional exact tool name filter |
| `actor` | string | empty | optional exact actor filter |
| `status` | string | empty | optional exact status filter |
| `since` | RFC3339 time | empty | optional inclusive lower bound on `ts` |
| `until` | RFC3339 time | empty | optional inclusive upper bound on `ts` |

Response:

```json
{
  "count": 1,
  "events": [],
  "after_id": 0,
  "next_after": 1,
  "filters": {"task_id": 0, "event_type": "audit.chain.verified", "tool": ""}
}
```

### `GET /api/audit/events.csv`

Exports the same filtered global event stream as CSV
(`text/csv; charset=utf-8`), capped at 10,000 rows per request. Supports
`task_id`, `event_type`, `tool`, `actor`, `status`, `since`, `until` filters. Columns:

```text
id, ts, task_id, task_mode, event_type, actor, intent_id, run_id,
tool_call_id, tool_name, status, payload_sha256, prev_hash, event_hash, payload_json
```

### `GET /api/tasks/{id}/audit.csv`

Same CSV columns as the global export, scoped to one task. Supports
`event_type`, `tool`, `actor`, and `status` filters; invalid task id returns
`400`. The frontend download filename is `arnoex-task-<id>-audit.csv`.

## 5. `GET /api/security/mode-policy`

Returns a versioned description of the two task modes:

```json
{
  "policy_version": 1,
  "modes": [
    {
      "mode": "pentest",
      "display_mode": "standard",
      "label": "常规任务（外部攻击面）",
      "intranet_content": false,
      "persistent_session": false,
      "tunnel_lateral_domain": false,
      "external_web_attack": true,
      "requires_explicit_mode": false
    },
    {
      "mode": "shell",
      "display_mode": "unrestricted",
      "label": "无限制（隔离演练）",
      "intranet_content": true,
      "persistent_session": true,
      "tunnel_lateral_domain": true,
      "external_web_attack": true,
      "requires_explicit_mode": true
    }
  ]
}
```

## 6. Audit ledger table

Schema version 14 adds `audit_events`:

```text
id             INTEGER PRIMARY KEY AUTOINCREMENT
ts             TEXT NOT NULL
task_id        INTEGER NOT NULL DEFAULT 0
task_mode      TEXT NOT NULL DEFAULT ''
event_type     TEXT NOT NULL
actor          TEXT NOT NULL DEFAULT ''
intent_id      INTEGER NOT NULL DEFAULT 0
run_id         TEXT NOT NULL DEFAULT ''
tool_call_id   TEXT NOT NULL DEFAULT ''
tool_name      TEXT NOT NULL DEFAULT ''
status         TEXT NOT NULL DEFAULT ''
payload_json   TEXT NOT NULL DEFAULT '{}'
payload_sha256 TEXT NOT NULL DEFAULT ''
prev_hash      TEXT NOT NULL
event_hash     TEXT NOT NULL UNIQUE
```

Events currently written by the server:

```text
task.created
tool.started
tool.completed / tool.failed / tool.interrupted
audit.checkpoint.created
audit.chain.verified
audit.checkpoints.verified
approval.requested
approval.auto_decided
approval.decided
finding.recorded
finding.evidence_bound
finding.report.updated
finding.retest.started
finding.retest.result
finding.retest.finished
recovery.completed
```

`event_hash` is `SHA-256(prev_hash + "\n" + ts + task_id + task_mode +
event_type + actor + intent_id + run_id + tool_call_id + tool_name + status +
payload_sha256 + "\n")` over UTF-8 strings. The first event uses 64 zero bytes
as `prev_hash`.

Schema version 15 also adds `audit_checkpoints` (`id`, `ts`, `last_event_id`,
`event_count`, `head_hash`, `key_id`, `version`, `signature`). The HMAC key is
stored in `keyDir/audit.key` (mode 0600) and never inside the SQLite database or
the browsable workspace.

## 7. Tool capability registry

Schema version 16 adds `tool_capabilities`:

```text
tool_key      TEXT PRIMARY KEY
domain        TEXT NOT NULL DEFAULT 'external'
required_mode TEXT NOT NULL DEFAULT 'any'   -- any | pentest | shell
note          TEXT NOT NULL DEFAULT ''
updated_at    DATETIME
```

### `GET /api/security/tool-capabilities`

Returns all explicit capability classifications with `count`, `capabilities`,
and a short `unknown_policy` note.

### `PUT /api/security/tool-capabilities/{key}`

Body:

```json
{"domain":"intranet","required_mode":"shell","note":"classified tool"}
```

Accepted `required_mode` values and aliases:

```text
any / all / empty          -> any
pentest / standard / normal -> pentest
shell / unrestricted / lab  -> shell
disabled / disable / off / none / false -> disabled
```

The final tool resolver checks both the intranet namespace fallback and this
registry: a tool whose `required_mode` does not equal the task's stored mode is
dropped for that task. Each successful update appends a
`security.tool_capability.updated` audit event containing the tool key, new
mode, previous mode, domain and note hash.
`required_mode=disabled` drops the tool for every task mode (useful for
temporarily disabling a standard external probe without removing its code).

## 8. Full-ledger export and independent verifier

### `GET /api/audit/export`

Returns `arnoex-audit-ledger-export/v1`:

```json
{
  "format": "arnoex-audit-ledger-export/v1",
  "exported_at": "2026-12-20T00:00:00Z",
  "events": [],
  "checkpoints": [],
  "manifest": {
    "sha256": "…",
    "event_count": 0,
    "last_event_id": 0,
    "head_hash": "0000…",
    "checkpoint_count": 0
  }
}
```

Unlike the per-task export, this document includes the complete audit ledger,
so every event hash and checkpoint anchor can be independently recomputed.
Generation is capped at 100,000 events per export (`413` when exceeded).
Checkpoint rows are paged through completely (up to 10,000) rather than
stopping at the first 200; `POST /api/audit/checkpoints/verify` likewise checks
all stored checkpoints up to 50,000.

### `GET /api/audit/export.zip`

Zips the same full-ledger document as `audit-export.json` together with a
`README.txt`, `verify.ps1` and `verify.sh` wrappers for the offline verifier.
It also includes `SHA256SUMS` with a `<hex>  <filename>` line for each of those
four files so recipients can check archive integrity before running the
verifier.
Both `verify.ps1` and `verify.sh` validate `SHA256SUMS` before invoking
`go run ./cmd/arnoex-verify`; the shell wrapper uses `sha256sum` or `shasum`
and exits `2` when neither is installed.
Unzip inside the repository or pass the repository root as the first argument
to the wrapper:

```powershell
.\verify.ps1 -RepoRoot . [-KeyFile audit.key]
```

```sh
./verify.sh . [audit.key]
```

Response headers:

```text
Content-Type: application/zip
Content-Disposition: attachment; filename="arnoex-audit-ledger-YYYYMMDD-HHMMSS.zip"
```

### CLI

```bash
go run ./cmd/arnoex-verify -input audit-export.json \
  -key-file /path/to/keyDir/audit.key
```

`-input -` reads from stdin. `-key-file` is optional; without it the verifier
checks manifest, full event chain, checkpoint anchors and counts, and reports
`signature_check_skipped: true`. With the key it additionally verifies every
checkpoint HMAC. Exit code is `0` when verified, `1` when the document fails
verification, `2` for usage/IO/schema errors.
`-input` may also be an `audit-export.zip` archive; the verifier then checks
`SHA256SUMS` and every listed member before verifying the inner JSON, and
reports `zip_checksums_ok: true`.

## 9. Pinned task policy snapshot

Schema version 18 adds `task_policy_snapshots`:

```text
task_id        INTEGER PRIMARY KEY (references tasks, cascade delete)
policy_version INTEGER NOT NULL
mode           TEXT NOT NULL
policy_json    TEXT NOT NULL
created_at     DATETIME NOT NULL
```

The snapshot is written in the same transaction as task creation and cannot be
updated (trigger `trg_task_policy_snapshot_immutable`). It pins the task mode,
`policy_version`, intranet/external flags at creation time.

### `GET /api/tasks/{id}/policy`

Returns:

```json
{
  "task_id": 7,
  "mode": "pentest",
  "current_policy": {"policy_version": 1, "display_mode": "standard"},
  "policy_snapshot": {
    "task_id": 7,
    "policy_version": 1,
    "mode": "pentest",
    "intranet_content": false,
    "external_web_attack": true,
    "persistent_session": false,
    "tunnel_lateral_domain": false,
    "policy": {},
    "created_at": "..."
  }
}
```

`GET /api/tasks/{id}/trace` and `/api/tasks/{id}/export` also include
`policy_snapshot` in their bundle.
