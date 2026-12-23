import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { PlanSchema, PlanService, type ApprovePlanRequest } from "./gen/tada/v1/plan_pb";

let role: string;
let plan: Omit<MessageInitShape<typeof PlanSchema>, "$typeName">;
let approved: ApprovePlanRequest[];
let refuse: ConnectError | undefined;

function open() {
  window.history.replaceState(null, "", "/backlog/acme/market-radar/MR-2/plan");
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: [role] } }) });
    service(PlanService, {
      getPlan: () => ({ plan }),
      approvePlan(request) {
        if (refuse) throw refuse;
        approved.push(request);
        plan = { ...plan, approvedBy: "mona", approvedAt: { seconds: 1n } };
        return { plan };
      },
    });
  });
  return render(<App api={connect(transport)} />);
}

const button = () => screen.getByRole("button", { name: "Approve the plan" }) as HTMLButtonElement;
const hostile = `<img src=x onerror="document.title='owned'"> [click](javascript:alert(1)) \u202Edrow`;

beforeEach(() => {
  window.scrollTo = () => {}; // jsdom has none
  document.title = "tada";
  role = "operator";
  refuse = undefined;
  approved = [];
  plan = {
    number: "MR-2", version: 7, title: "Discounts", state: "draft", specification: "MR-1", about: "Three steps.", faults: ["MR-4: it has no criteria"],
    items: [
      { number: "MR-3", version: 3, title: "A table", state: "draft", description: "Why.", work: "database_migration", lines: 90, covers: [1, 2], criteria: ["It works"], forPerson: true },
      { number: "MR-4", version: 5, title: "Count", state: "draft", work: "small_feature", lines: 10, waitsFor: ["MR-3"], editedByPerson: true },
      { number: "MR-6", version: 2, title: "Mine", state: "ready", addedByPerson: true },
    ],
    notCovered: [{ number: 3, text: "Taxes", reason: "Later" }, { number: 4, text: "Rounding" }],
  };
});
afterEach(cleanup);

test("a person reads the plan and approves exactly what they have seen", async () => {
  const { container } = open();
  await screen.findByText("MR-4: it has no criteria");
  for (const text of ["Faults: 1", "database migration, about 90 lines, covers parts 1, 2", "waits for MR-3", "edited by a person", "added by a person", "Part 4 forgotten", "It releases nothing"]) expect(container.textContent).toContain(text);
  fireEvent.click(button());
  await screen.findByText(/No agent changes this plan any more/);
  expect(approved[0]!.seen.map((s) => [s.number, s.version])).toEqual([["MR-2", 7], ["MR-3", 3], ["MR-4", 5]]);
  expect(screen.queryByRole("button", { name: "Approve the plan" })).toBeNull();
});

test("a plan that changed meanwhile is shown again and not approved", async () => {
  open();
  await screen.findByText("Three steps.");
  refuse = new ConnectError("the plan MR-2 was changed since you read it", Code.Aborted);
  plan = { ...plan, about: "Four steps." };
  fireEvent.click(button());
  await screen.findByText("Four steps.");
  screen.getByText("Nothing was approved.");
  expect(approved).toEqual([]);
});

test("each round shows what it changed, and whether it ended normally", async () => {
  plan.rounds = [
    {
      number: 2, runId: "0193b0c0-0000-7000-8000-000000000000", request: "Smaller items", startedBy: "mona", faultsBefore: 2, faultsAfter: 1, outcome: "stopped", reason: "a person stopped it",
      changes: [
        { number: "MR-4", title: "Count", moved: true, editedByPerson: true, fields: [{ name: "expected lines", before: "300", after: "10" }] },
        { number: "MR-5", title: "Old", removed: true, reason: "MR-4 does it" }, { number: "MR-7", title: "New", added: true },
      ],
    },
    { number: 1, changedParts: "New or changed: part 3.", outcome: "succeeded" },
  ];
  const { container } = open();
  await screen.findByText("Smaller items");
  for (const text of ["Round 2", "did not end normally", "a person stopped it", "Faults: 2 before, 1 after", "3 items changed", "a person had edited it", "300 → 10", "Reason: MR-4 does it", "No request: only the specification was changed", "New or changed: part 3."]) expect(container.textContent).toContain(text);
});

test("an agent that works on it loses its rights, and the page says so", async () => {
  plan.rounds = [{ number: 1, request: "Go" }];
  plan.specificationChanged = true;
  open();
  await screen.findByText(/An approval ends what it may change/);
  screen.getByText(/has a new text since the last round/);
  expect(button().disabled).toBe(false);
});

test("a viewer sees the plan and cannot approve it", async () => {
  role = "viewer";
  open();
  await screen.findByText("You need the role operator to approve a plan.");
  expect(screen.queryByRole("button", { name: "Approve the plan" })).toBeNull();
});

test("text of agents and of requests is only text", async () => {
  plan = {
    ...plan, title: hostile, about: hostile, faults: [hostile], notCovered: [{ number: 1, text: hostile, reason: hostile }],
    items: [{ number: hostile, title: hostile, state: "draft", description: hostile, work: hostile, criteria: [hostile], waitsFor: [hostile] }],
    rounds: [{ number: 1, request: hostile, changedParts: hostile, reason: hostile, outcome: "failed", changes: [{ number: hostile, title: hostile, removed: true, reason: hostile, fields: [{ name: hostile, before: hostile, after: "x" }] }] }],
  };
  const { container } = open();
  await waitFor(() => expect(container.querySelectorAll("mark").length).toBeGreaterThan(12));
  expect(container.querySelector("img, script, a[href^='javascript']")).toBeNull();
  expect(container.textContent).not.toContain("\u202E");
  expect(document.title).toBe("tada");
});
