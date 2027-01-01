import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { BacklogService, GetBacklogSettingsResponseSchema, ReviewPolicySchema, type ChangeBacklogSettingsRequest } from "./gen/tada/v1/backlog_pb";
import { ChangeService } from "./gen/tada/v1/change_pb";
import { ReleaseService, type ChangeReviewRequest } from "./gen/tada/v1/release_pb";
import { RunService } from "./gen/tada/v1/run_pb";
import { ReviewControl, reviewText } from "./review";

afterEach(cleanup);

const hostile = 'label <img src=x onerror="alert(1)">';

function open(role: string) {
  const saved: ChangeBacklogSettingsRequest[] = [];
  window.history.replaceState(null, "", "/backlog/acme/market-radar/reviews");
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: [role] } }) });
    service(BacklogService, {
      getBacklogSettings: () => create(GetBacklogSettingsResponseSchema, { settings: { prefix: "MR", version: 4, defaultMode: "plan", doneDefaults: ["Tested"], reviewPolicy: "never", reviewRules: [{ label: "legacy", policy: "always" }] } }),
      changeBacklogSettings: (request) => (saved.push(request), {}),
    });
  });
  return { ...render(<App api={connect(transport)} />), saved };
}

const choose = (label: string, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } });

test("an administrator changes the default and the rules, and nothing else is lost", async () => {
  const { saved } = open("admin");
  await screen.findByText("Rules");
  expect(screen.getByText<HTMLButtonElement>("Save").disabled).toBe(true);
  choose("If no rule matches", "high_risk");
  choose("Add a rule for", "test_addition");
  choose("Review", "never");
  fireEvent.click(screen.getByText("Add the rule"));
  choose("Add a rule for", "label");
  choose("Label", " legacy ");
  choose("Review", "high_risk");
  fireEvent.click(screen.getByText("Add the rule"));
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText(/^Saved/);
  expect(saved[0]!.settings).toMatchObject({ prefix: "MR", version: 4, defaultMode: "plan", doneDefaults: ["Tested"], reviewPolicy: "high_risk" });
  expect(saved[0]!.settings!.reviewRules.map((r) => [r.type, r.label, r.policy])).toEqual([["test_addition", "", "never"], ["", "legacy", "high_risk"]]);
});

test("others only see them", async () => {
  open("operator");
  await screen.findByText("An administrator can change them.");
  expect(screen.queryByText("Save")).toBeNull();
  expect(screen.queryByText("Remove")).toBeNull();
});

test("a person changes the review of an item, and takes that back", async () => {
  const sent: ChangeReviewRequest[] = [];
  let changed = 0;
  const api = connect(createRouterTransport(({ service }) => service(ReleaseService, { changeReview: (request) => (sent.push(request), {}) })));
  const show = (from: string, roles = ["operator"]) => <ReviewControl api={api} repository="acme/a" number="MR-1" version={3} review={create(ReviewPolicySchema, { policy: "always", from })} roles={roles} busy={false} onChanged={() => changed++} />;
  const { container, rerender } = render(show(hostile));
  expect(container.querySelector("img")).toBeNull();
  expect(screen.getByLabelText<HTMLSelectElement>("Review of MR-1").value).toBe("repository");
  choose("Review of MR-1", "never");
  screen.getByText(/only the gates look at the change/);
  fireEvent.click(screen.getByText("Change the review"));
  await waitFor(() => expect(changed).toBe(1));
  rerender(show("item"));
  expect(screen.getByLabelText<HTMLSelectElement>("Review of MR-1").value).toBe("always");
  choose("Review of MR-1", "repository");
  fireEvent.click(screen.getByText("Change the review"));
  await waitFor(() => expect(changed).toBe(2));
  expect(sent.map((r) => [r.number, r.version, r.policy, r.onlyStricter])).toEqual([["MR-1", 3, "never", false], ["MR-1", 3, "repository", false]]);
  rerender(show("item", ["viewer"]));
  expect(screen.queryByLabelText("Review of MR-1")).toBeNull();
});

test("the reason of a policy is in words", () => {
  const of = (policy: string, from: string) => reviewText(create(ReviewPolicySchema, { policy, from }));
  expect(of("high_risk", "repository")).toBe("if the risk tier is high (as in the whole repository)");
  expect(of("never", "type bug_fix")).toBe("never (by the rule for the type of work bug_fix)");
  expect(reviewText(undefined)).toBe("as the repository decides");
});

test("who may ask for a review in a repository is saved with the rest", async () => {
  const { saved } = open("admin");
  await screen.findByText("Who may ask for a review");
  choose("In this repository", "person");
  choose("For refactoring", "assistant");
  choose("For bug fix", "person");
  choose("For bug fix", "");
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText(/^Saved/);
  expect(saved[0]!.settings).toMatchObject({ reviewPolicy: "never", reviewAskers: "person" });
  expect(saved[0]!.settings!.reviewAskerRules.map((r) => [r.type, r.askers])).toEqual([["refactoring", "assistant"]]);
});

const first = "0190f1b2-0000-7000-8000-000000000001";
const waits = { title: "The export", repository: "acme/market-radar", status: "succeeded", change: "undecided", item: "MR-1" };

function openRun(role: string, run: object, problem = "") {
  const asked: string[][] = [];
  window.scrollTo = () => {}; // jsdom has none
  window.history.replaceState(null, "", `/runs/${first}`);
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: [role] } }) });
    service(ChangeService, { getChange: () => ({ tree: "abc" }) });
    service(RunService, {
      getRun: () => run,
      previewReview: () => ({ problem, tree: "abc", model: "claude <b>", provider: "anthropic", mostMicroeuro: 2000000n, reviewMicroeuro: 800000n, round: 1, rounds: 2 }),
      askForReview: (request) => (asked.push([request.runId, request.tree, String(request.forAssistant)]), { runId: "second" }),
    });
  });
  render(<App api={connect(transport)} />);
  return asked;
}

test("a person sees the highest price before a review starts", async () => {
  const asked = openRun("operator", waits);
  fireEvent.click(await screen.findByText("Let a reviewer look"));
  await screen.findByText("2.0000 EUR");
  screen.getByText(/claude <b>/);
  expect(asked).toEqual([]);
  fireEvent.click(screen.getByText("Start the review"));
  await waitFor(() => expect(asked).toEqual([[first, "abc", "false"]]));
});

test("a refused review says why", async () => {
  openRun("operator", waits, "there can be no more");
  fireEvent.click(await screen.findByText("Let a reviewer look"));
  await screen.findByText(/there can be no more/);
  expect(screen.queryByText("Start the review")).toBeNull();
});

test("no second review while one works, and none from a viewer", async () => {
  openRun("operator", { ...waits, reviewRounds: [{ runId: "second", number: 1, person: "mona", assistant: "claude", status: "running" }] });
  await screen.findByText(/mona \(assistant claude\)/);
  expect(screen.queryByText("Let a reviewer look")).toBeNull();
  cleanup();
  openRun("viewer", waits);
  await screen.findByText("The export");
  expect(screen.queryByText("Let a reviewer look")).toBeNull();
});
