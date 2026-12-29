import test from "node:test";
import assert from "node:assert/strict";
import { allocate, repayments } from "../lib/splits.ts";

test("equal shares conserve cents and distribute the remainder in selection order", () => {
  assert.deepEqual(allocate(1001, ["a", "b", "c"], "equal", {}), { a: 334, b: 334, c: 333 });
  assert.equal(allocate(100, ["a", "a"], "equal", {}), null);
  assert.equal(allocate(100, [], "equal", {}), null);
});

test("suggested transfers offset purchases across the group without double counting", () => {
  const balances = [
    { id: "a", balance: 775 }, { id: "b", balance: -300 },
    { id: "c", balance: -475 }, { id: "d", balance: 0 },
  ];
  assert.deepEqual(repayments(balances), [
    { from: "c", to: "a", cents: 475 }, { from: "b", to: "a", cents: 300 },
  ]);
  assert.equal(balances[0].balance, 775);
});

test("custom amounts must match the receipt exactly", () => {
  const ids = ["a", "b"];
  assert.deepEqual(allocate(1001, ids, "amount", { a: "7", b: "3.01" }), { a: 700, b: 301 });
  assert.equal(allocate(1001, ids, "amount", { a: "7", b: "3.00" }), null);
  assert.equal(allocate(1001, ids, "amount", { a: "-1", b: "11.01" }), null);
});

test("a person who owes multiple payers clears their balance exactly once", () => {
  assert.deepEqual(repayments([
    { id: "a", balance: -1001 }, { id: "b", balance: 301 }, { id: "c", balance: 700 },
  ]), [
    { from: "a", to: "c", cents: 700 }, { from: "a", to: "b", cents: 301 },
  ]);
  assert.deepEqual(repayments([{ id: "a", balance: 0 }]), []);
});
