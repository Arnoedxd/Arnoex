import assert from "node:assert/strict";
import test from "node:test";
import { matchesAuditEvent, shortHash } from "../src/lib/trace-format.ts";

test("shortHash preserves 16 characters and abbreviates 17", () => {
  assert.equal(shortHash("0123456789abcdef"), "0123456789abcdef");
  assert.equal(shortHash("01234567890abcdef"), "0123456789…abcdef");
});

test("matchesAuditEvent matches numeric and string intent IDs", () => {
  assert.equal(matchesAuditEvent({ intent_id: 0 }, "0"), true);
  assert.equal(matchesAuditEvent({ intent_id: "batch-17" }, "batch-17"), true);
});

test("matchesAuditEvent rejects an unrelated filter", () => {
  assert.equal(matchesAuditEvent({ status: "pending", intent_id: 17 }, "failed"), false);
});

test("matchesAuditEvent trims surrounding whitespace and ignores case", () => {
  assert.equal(matchesAuditEvent({ status: "Pending" }, "  pEnDING\t"), true);
});
