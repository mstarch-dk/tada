import assert from "node:assert/strict";
import { test } from "node:test";
import { period, table } from "../src/table.ts";

const booking = { room: "Blue", start: "2026-03-02T10:00:00Z", end: "2026-03-02T11:30:00Z", title: "Planning" };

test("period names the day once", () => {
  assert.equal(period(booking), "2026-03-02 10:00–11:30");
});

test("period names both days of a booking past midnight", () => {
  assert.equal(period({ ...booking, end: "2026-03-03T01:00:00Z" }), "2026-03-02 10:00–2026-03-03 01:00");
});

test("table has a row for each booking", () => {
  assert.equal(
    table("Blue", [booking]),
    "<h1>Blue</h1><table><tr><td>2026-03-02 10:00–11:30</td><td>Planning</td></tr></table>",
  );
});

test("table shows a title with HTML as text", () => {
  assert.match(table("Blue", [{ ...booking, title: "<b>x</b>" }]), /<td>&lt;b&gt;x&lt;\/b&gt;<\/td>/);
});

test("table says that a room is free", () => {
  assert.equal(table("Blue", []), "<h1>Blue</h1><p>No bookings.</p>");
});
