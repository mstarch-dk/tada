import assert from "node:assert/strict";
import { test } from "node:test";
import { formatCents, roundCents } from "../src/money.ts";

test("formatCents prints two decimals", () => {
  assert.equal(formatCents(0), "0.00");
  assert.equal(formatCents(5), "0.05");
  assert.equal(formatCents(1250), "12.50");
});

test("formatCents keeps the sign of negative amounts", () => {
  assert.equal(formatCents(-1250), "-12.50");
});

test("roundCents rounds half a cent away from zero", () => {
  assert.equal(roundCents(12.5), 13);
  assert.equal(roundCents(-12.5), -13);
  assert.equal(roundCents(12.4), 12);
});
