import assert from "node:assert/strict";
import { test } from "node:test";
import { fetchBookings } from "../src/api.ts";

test("fetchBookings asks for the room", async () => {
  let asked = "";
  const bookings = await fetchBookings("Blue/2", async (url) => {
    asked = url;
    return new Response("[]");
  });
  assert.equal(asked, "/rooms/Blue%2F2/bookings");
  assert.deepEqual(bookings, []);
});

test("fetchBookings reports an error of the API", async () => {
  await assert.rejects(
    fetchBookings("Blue", async () => new Response("", { status: 503 })),
    /503/,
  );
});
