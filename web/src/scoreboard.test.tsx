import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { GetScoreboardResponseSchema, ScoreboardService } from "./gen/tada/v1/scoreboard_pb";

afterEach(cleanup);

function open(address: string, answer: MessageInitShape<typeof GetScoreboardResponseSchema>) {
  const asked: number[] = [];
  window.history.replaceState(null, "", address);
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: ["viewer"] } }) });
    service(ScoreboardService, {
      getScoreboard({ days }) {
        asked.push(days);
        return create(GetScoreboardResponseSchema, answer);
      },
    });
  });
  render(<App api={connect(transport)} />);
  return asked;
}

test("the scoreboard shows results, intervals, what stands apart, and a ranking", async () => {
  const asked = open("/models?days=30", {
    leastItems: 10,
    scores: [
      {
        role: "implementer", model: "model-a\u202e", type: "bug_fix", unchanged: 8, edited: 1, reverted: 1, notFinished: 2, apart: 3, unclear: 1,
        costApartMicroeuro: 500_000n, accepted: { value: 0.75, hasInterval: true, low: 0.43, high: 0.91 },
        costPerAccepted: { value: 1_230_000, hasInterval: true, low: 900_000, noHigh: true }, secondsPerAccepted: { value: 600, hasInterval: true, low: 540, high: 720 },
      },
      { role: "implementer", model: "model-b", type: "bug_fix", unchanged: 12, accepted: { value: 1, hasInterval: true, low: 0.76, high: 1 } },
      { role: "implementer", model: "model-b", type: "refactoring", edited: 1, costPerAccepted: { value: 100_000 } },
    ],
    rankings: [{ type: "bug_fix", byAccepted: ["model-b", "model-a"], acceptedClose: true }, { type: "refactoring" }],
  });
  await screen.findByText("Implementer, bug fix");
  expect(asked).toEqual([30]);
  const page = document.querySelector("main")!.textContent;
  for (const text of [
    "easy work flatters one of them", "75 %43 % to 91 %", "12 with a result", "€1.23€0.90 or more", "10 min9 min to 12 min", "3 not because of the model",
    "1 failed, and nobody has said why", "€0.50 of runs that failed for another reason", "Most accepted: 1. model-b, 2. model-a", "it can be chance",
    "No ranking: it needs two models with at least 10 items", "€0.10too few items for an interval",
  ]) {
    expect(page).toContain(text);
  }
  expect(document.querySelectorAll(".hidden-character").length).toBe(1);
  expect(document.querySelectorAll("main button, main input, main form").length).toBe(0); // it only informs
});

test("without work of a model, the page says so", async () => {
  const asked = open("/models", {});
  await screen.findByText(/No model has worked on an item/);
  expect(asked).toEqual([180]);
});

test("each version of a model has its own row, and a provider stands above its models", async () => {
  const use = { calls: 40n, outages: 2n, otherFailures: 1n, retries: 5n, medianSeconds: 12.4, cached: 0.75, costMicroeuro: 1_500_000n };
  const row = { role: "implementer", model: "deepseek", provider: "openscale", type: "bug_fix" };
  open("/models", {
    scores: [{ ...row, version: "V-1", unchanged: 1 }, { ...row, version: "V-2", unchanged: 2 }, { ...row, versionUnknown: true, unchanged: 3 }],
    providers: [{ provider: "openscale", total: { ...use, calls: 41n }, models: [{ model: "deepseek", version: "V-2", use }, { model: "qwen", use: { calls: 1n } }] }],
  });
  await screen.findByText("Providers");
  const rows = [...document.querySelectorAll("tbody tr")].map((r) => r.textContent);
  expect(rows).toHaveLength(6);
  expect(rows[0]).toContain("deepseekversion V-1from openscale1 with a result");
  expect(rows[1]).toContain("version V-2from openscale2 with a result");
  expect(rows[2]).toContain("version not known");
  expect(rows[3]).toBe("openscale4121512 s75 %€1.50");
  expect(rows[4]).toBe("deepseekversion V-24021512 s75 %€1.50");
  expect(rows[5]).toContain("qwen1");
});
