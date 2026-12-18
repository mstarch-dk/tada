import assert from "node:assert/strict";
import { test } from "node:test";
import { fetchRate, UnavailableError } from "../src/rates.ts";

/**
 * Returns a rate service that is unavailable for the first few calls. How many
 * depends on how busy it is, which FLAKY_SEED simulates (default 0).
 */
function busyService(): () => Promise<number> {
  const seed = Number(process.env.FLAKY_SEED ?? "0");
  assert.ok(Number.isSafeInteger(seed) && seed >= 0, "FLAKY_SEED must be a whole number");
  let refusals = seed % 4;
  return async () => {
    if (refusals > 0) {
      refusals--;
      throw new UnavailableError("rate service unavailable");
    }
    return 7.46;
  };
}

test("fetchRate gets a rate from a busy service", async () => {
  assert.equal(await fetchRate(busyService()), 7.46);
});

test("fetchRate does not retry permanent errors", async () => {
  let calls = 0;
  const denied = new Error("access denied");
  await assert.rejects(
    fetchRate(async () => {
      calls++;
      throw denied;
    }),
    denied,
  );
  assert.equal(calls, 1);
});
