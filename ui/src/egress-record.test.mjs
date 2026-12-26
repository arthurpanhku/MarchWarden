import test from "node:test";
import assert from "node:assert/strict";
import { groupEgressRecords } from "./egress-record.mjs";

test("admission, monitor deviations and transport results remain separate", () => {
  const records = [
    { category: "allowed", stage: "admission", outcome: "allowed", allowed: true },
    { category: "monitored", stage: "admission", outcome: "would_block", allowed: true },
    { category: "connection_failed", stage: "connect", outcome: "failed", allowed: false },
    { category: "connected", stage: "connect", outcome: "connected", allowed: true },
    { category: "dns_failed", stage: "dns_result", outcome: "failed", allowed: false },
  ];
  const groups = groupEgressRecords(records);
  assert.deepEqual(groups.refused, []);
  assert.deepEqual(groups.allowed, [records[0]]);
  assert.deepEqual(groups.monitored, [records[1]]);
  assert.deepEqual(groups.connection_failed, [records[2]]);
  assert.deepEqual(groups.connected, [records[3]]);
  assert.deepEqual(groups.dns_failed, [records[4]]);
});

test("legacy and unknown records stay visible without invented outcomes", () => {
  const records = [{ allowed: true }, { allowed: false }, { category: "future", stage: "future" }, { stage: "unknown", allowed: true }];
  const groups = groupEgressRecords(records);
  assert.deepEqual(groups.allowed, [records[0]]);
  assert.deepEqual(groups.refused, [records[1]]);
  assert.deepEqual(groups.other, records.slice(2));
  assert.deepEqual(groups.connected, []);
});
