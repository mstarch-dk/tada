import assert from "node:assert/strict";
import { test } from "node:test";
import { type Invoice, largestFirst, render, totals } from "../src/invoice.ts";

const invoice: Invoice = {
  number: "2026-0042",
  taxPercent: 25,
  lines: [
    { description: "Bolt M8", quantity: 100, unitCents: 12 },
    { description: "Delivery", quantity: 1, unitCents: 4900 },
  ],
};

test("totals adds tax to the net amount", () => {
  assert.deepEqual(totals(invoice), { net: 6100, tax: 1525, gross: 7625 });
});

test("totals rounds tax once per invoice", () => {
  const lines = Array.from({ length: 3 }, () => ({
    description: "Nut M8",
    quantity: 1,
    unitCents: 10,
  }));
  // 25% of 30 is 7.5; rounding each line first would give 3 * 3 = 9.
  assert.equal(totals({ number: "1", taxPercent: 25, lines }).tax, 8);
});

test("largestFirst orders lines by amount", () => {
  assert.deepEqual(
    largestFirst(invoice.lines).map((line) => line.description),
    ["Delivery", "Bolt M8"],
  );
});

test("render prints lines and totals", () => {
  assert.equal(
    render(invoice),
    [
      "Invoice 2026-0042",
      "Delivery                       49.00",
      "Bolt M8                        12.00",
      "Net                            61.00",
      "Tax 25%                        15.25",
      "Total                          76.25",
    ].join("\n"),
  );
});
