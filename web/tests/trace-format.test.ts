import assert from "node:assert/strict";
import test from "node:test";
import { matchesAuditEvent, shortHash } from "../src/lib/trace-format.ts";

test("shortHash abbreviates long hashes and handles empty values", () => {
  assert.equal(shortHash(undefined), "-");
  assert.equal(shortHash(null), "-");
  assert.equal(shortHash("short"), "short");
  assert.equal(
    shortHash("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
    "0123456789…abcdef",
  );
});

test("matchesAuditEvent filters by type, tool, actor, status and intent id", () => {
  const event = {
    event_type: "tool.completed",
    tool_name: "sqli_probe",
    actor: "worker",
    status: "completed",
    intent_id: 42,
  };
  assert.equal(matchesAuditEvent(event, ""), true);
  assert.equal(matchesAuditEvent(event, "  "), true);
  assert.equal(matchesAuditEvent(event, "TOOL.COMPLETED"), true);
  assert.equal(matchesAuditEvent(event, "sqli"), true);
  assert.equal(matchesAuditEvent(event, "Work"), true);
  assert.equal(matchesAuditEvent(event, "completed"), true);
  assert.equal(matchesAuditEvent(event, "42"), true);
  assert.equal(matchesAuditEvent(event, "approval"), false);
  assert.equal(matchesAuditEvent({ ...event, task_id: 7 }, "7"), true);
  assert.equal(matchesAuditEvent({ task_id: 0 }, "0"), true);
});

test("matchesAuditEvent handles missing fields", () => {
  assert.equal(matchesAuditEvent({ event_type: "task.created", actor: "operator" }, "task"), true);
  assert.equal(matchesAuditEvent({ event_type: "task.created", actor: "operator" }, "worker"), false);
});
