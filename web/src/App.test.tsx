import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { type ApproveChangeRequest, ChangeService, GetChangeResponseSchema, type RejectChangeRequest } from "./gen/tada/v1/change_pb";
import { ListRunsResponseSchema, ListWorkItemsResponseSchema, OverviewService } from "./gen/tada/v1/overview_pb";
import { GetRunResponseSchema, RunService } from "./gen/tada/v1/run_pb";

const id = "01a29d9b-98da-7e0b-aa6e-2832c668e09b";
const tree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904";

const run: MessageInitShape<typeof GetRunResponseSchema> = {
  title: "Items missing", repository: "acme/a", status: "succeeded", workItemState: "in_progress", costMicroeuro: 1_230_000n,
  steps: [
    { id: "s1", name: "implement", attempt: 1, status: "succeeded", costMicroeuro: 1_230_000n, agent: { events: 12n, reason: "finished" } },
    { id: "s2", name: "gates", attempt: 1, status: "failed", gates: [{ gate: "tests", treeHash: "aaaa", outcome: "failed", summary: "TestPages is worse", evidenceKey: "k" }] },
    { id: "s3", name: "gates", attempt: 2, status: "succeeded", gates: [{ gate: "tests", treeHash: tree, outcome: "passed", summary: "12 tests", evidenceKey: "k" }] },
  ],
};
const change: MessageInitShape<typeof GetChangeResponseSchema> = {
  repository: "acme/a", product: "acme/product", title: "Items missing", tree, explanation: "Before: 2 pages. After: 3 pages.",
  files: [{ path: "a.go", kind: "changed", addedLines: 1, removedLines: 1 }, { path: "data.csv", kind: "changed", addedLines: 2 }],
  diff: "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-old\n+new\n",
  gates: [{ gate: "tests", outcome: "passed", summary: "12 tests", notChecked: ["slow tests"] }, { gate: "changed_lines", outcome: "warned", summary: "The change has 401 lines" }],
  pullRequestTitle: "tada: Items missing", pullRequestBody: "An agent did this",
  closingNote: { done: "Rounds up", decided: "Not in the caller, because three use it", notChecked: "Very large reports" },
  changedTests: { tests: [{ file: "pages_test.go", name: "TestPages", how: "changed", cause: "count in pages_test.go", criterion: 2, reason: "Pages begin at 1" }], renames: [{ old: "Pages", new: "PageCount", file: "pages.go" }] },
  dependencies: {
    packages: [
      { system: "npm", name: "left-pad", version: "1.3.0", direct: true, licence: "WTFPL", published: "2018-04-09" },
      { system: "npm", name: "lodash", version: "4.17.21", before: ["4.17.20"], licence: "MIT", vulnerabilities: ["GHSA-1"], repairs: ["GHSA-2", "GHSA-3"] },
    ],
  },
};

let approved: ApproveChangeRequest[];
let rejected: RejectChangeRequest[];

interface Server {
  roles?: string[];
  run?: MessageInitShape<typeof GetRunResponseSchema>;
  change?: MessageInitShape<typeof GetChangeResponseSchema>;
  runs?: MessageInitShape<typeof ListRunsResponseSchema>;
  items?: MessageInitShape<typeof ListWorkItemsResponseSchema>;
  evidence?: unknown;
  refuse?: ConnectError;
}

function open(address: string, server: Server = {}) {
  window.history.replaceState(null, "", address);
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, {
      getCaller() {
        if (server.roles?.length === 0) throw new ConnectError("you are not logged in", Code.Unauthenticated);
        return { person: { id: "p", login: "mona", roles: server.roles ?? ["approver"] } };
      },
    });
    service(RunService, { getRun: () => create(GetRunResponseSchema, server.run ?? run) });
    service(ChangeService, {
      getChange: () => create(GetChangeResponseSchema, server.change ?? change),
      approveChange(req) {
        if (server.refuse) throw server.refuse;
        approved.push(req);
        return {};
      },
      rejectChange(req) {
        rejected.push(req);
        return {};
      },
    });
    service(OverviewService, {
      listRuns: () => create(ListRunsResponseSchema, server.runs ?? {}),
      listWorkItems: () => create(ListWorkItemsResponseSchema, server.items ?? {}),
      getGateEvidence: () => ({ resultJson: JSON.stringify(server.evidence ?? {}) }),
    });
  });
  return render(<App api={connect(transport)} />);
}

beforeEach(() => {
  window.scrollTo = () => {}; // jsdom has none
  approved = [];
  rejected = [];
});
afterEach(cleanup);

test("without a session there is only the way to the login, and back to this page", async () => {
  open(`/runs/${id}`, { roles: [] });
  expect((await screen.findByText("Log in")).getAttribute("href")).toBe(`/auth/login?back=${encodeURIComponent(`/runs/${id}`)}`);
});

test("the lists show runs and work items", async () => {
  const at = timestampFromDate(new Date("2026-12-22T10:00:00Z"));
  const { container } = open("/", {
    runs: { runs: [{ id, title: "Items missing", repository: "acme/a", status: "succeeded", change: "undecided", costMicroeuro: 5000n, madeUp: true, createdAt: at }], more: true },
    items: { workItems: [{ id, title: "Another item", repository: "acme/a", state: "needs_person", runs: 2, lastRunId: id, lastRunStatus: "failed" }] },
  });
  expect((await screen.findByText("Items missing")).getAttribute("href")).toBe(`/runs/${id}`);
  for (const text of ["waits for a decision", "0.0050 EUR", "test, without a model"]) expect(container.textContent).toContain(text);
  screen.getByText("Show older ones");
  fireEvent.click(screen.getByText("Backlog"));
  await screen.findByText("Another item");
  screen.getByText("needs person");
});

test("a run shows its steps, cost, gates, findings, difference and what was not checked", async () => {
  const { container } = open(`/runs/${id}`, { evidence: { gate: "tests", commands: [{ run: "go test ./...", exit_code: 0 }], a_new_field: ["something"] } });
  await screen.findByText("Not checked");
  for (const text of [
    "1.2300 EUR", "Before: 2 pages. After: 3 pages.", "nobody has checked it", "Not in the caller, because three use it", "Very large reports", "12 tests", "slow tests", "TestPages is worse", "agent finished, 12 events",
    "+new", "No reviewer has looked at this change", "tada: Items missing", tree,
    "Look here first", "changed pages_test.go::TestPages, through count in pages_test.go", "Criterion 2: Pages begin at 1", "Warning of the gate changed linesThe change has 401 lines", "This change alters tests of the product", "New names in the tests", "Pages is now PageCount", "From pages.go", "npm left-pad", "1.3.0New", "WTFPL", "2018-04-09", "Before: 4.17.20", "Needed by another package", "Known vulnerabilities, as before: GHSA-1",
  ]) {
    expect(container.textContent).toContain(text);
  }
  // What a gate stored is shown without knowing its fields.
  const evidence = screen.getAllByText("Evidence")[0]!.closest("details")!;
  evidence.open = true;
  fireEvent(evidence, new Event("toggle"));
  await screen.findByText("go test ./...");
  screen.getByText("a new field");
});

test("test files in which tada cannot tell tests apart come first, with what the reviewer says", async () => {
  const { container } = open(`/runs/${id}`, {
    change: {
      ...change,
      gates: [{ gate: "test_integrity", outcome: "warned", summary: "The words of the gate", notChecked: [] }],
      changedTests: {
        unread: [{ file: "web/a.test.ts", how: "deleted", language: "Node", notRun: true }, { file: "web/b.test.ts", how: "changed", language: "Node" }],
        levels: [{ language: "Node", level: "by_file", means: "A person looks at it" }],
      },
      review: { result: "passed", warnings: [{ gate: "test_integrity", answered: true, acceptable: true, explanation: "It was outdated" }] },
    },
  });
  await screen.findByText("This change alters 2 test files in which tada cannot tell tests apart");
  const text = container.textContent;
  for (const part of ["deleted web/a.test.ts (Node)", "The old version did not run", "It was outdated", "How tada compares the tests of this change", "Node by file", "A person looks at it"]) expect(text).toContain(part);
  expect(text).not.toContain("Warning of the gate test integrity");
});

test("the page tells no new packages from packages that nobody looked at", async () => {
  open(`/runs/${id}`, { change: { ...change, dependencies: {} } });
  await screen.findByText("None.");
  expect(screen.queryByText(/No gate looked at new or changed packages/)).toBeNull();
  cleanup();
  open(`/runs/${id}`, { change: { ...change, dependencies: undefined } });
  await screen.findByText(/No gate looked at new or changed packages/);
  cleanup();
  const { container } = open(`/runs/${id}`, { change: { ...change, changedTests: {}, gates: [], dependencies: {} } });
  await screen.findByText("Difference");
  expect(container.textContent).not.toContain("Look here first");
  expect(container.textContent).not.toContain("New names in the tests");
  expect(container.textContent).toContain("Nothing stands out");
  expect(container.textContent).toContain("Gates: none has run");
});

test("a package that did not have to wait says why, and no other does", async () => {
  open(`/runs/${id}`);
  const reason = await screen.findAllByText(/let through because no older version repairs/);
  expect(reason.map((r) => r.textContent)).toEqual(["lodash 4.17.21, let through because no older version repairs GHSA-2, GHSA-3"]);
  expect(screen.getAllByText(/Newer than this repository wants/)).toHaveLength(1);
});

test("an outcome and a gate that the page does not know are shown", async () => {
  const gates = [{ gate: "mutation_score", treeHash: tree, outcome: "quarantined", summary: "one flaky test" }];
  open(`/runs/${id}`, { run: { ...run, steps: [{ id: "s", name: "gates", attempt: 1, status: "succeeded", gates }] }, change: { ...change, gates } });
  expect((await screen.findAllByText("quarantined"))[0]!.className).toBe("badge notice");
  screen.getByRole("heading", { name: "The gate mutation score has the result quarantined" }); // it has not passed, so it is in the list
  expect(screen.getAllByText("one flaky test")).toHaveLength(1);
});

test("the page of a run says when an agent got only a part of an answer", async () => {
  const agent = { events: 12n, reason: "finished" };
  const steps = [{ id: "s", name: "implement", attempt: 1, status: "succeeded", agent: { ...agent, cutModelAnswers: 2, cutToolAnswers: 3 } }, { id: "t", name: "polish", attempt: 1, status: "succeeded", agent }];
  open(`/runs/${id}`, { run: { ...run, steps } });
  expect((await screen.findByText(/Answers of the model that were cut off/)).textContent).toMatch(/: 2$/);
  expect(screen.getByText(/Answers of tools that the agent did not get/).textContent).toMatch(/: 3$/);
});

test("an approval names exactly the tree on the page, and needs a second click", async () => {
  open(`/runs/${id}`);
  fireEvent.click(await screen.findByText("Approve this tree"));
  expect(approved).toHaveLength(0);
  fireEvent.click(screen.getByText(`Approve ${tree.slice(0, 12)}`));
  await waitFor(() => expect(approved).toHaveLength(1));
  expect(approved[0]).toMatchObject({ runId: id, tree });
  expect(rejected).toHaveLength(0);
});

test("files that the page does not show are named, and an approval confirms them", async () => {
  const files = [
    { path: "logo.png", kind: "added", binary: true, size: 2048n, type: "image/png", notShown: "not_text", unseen: true, program: true },
    { path: "old.png", kind: "deleted", binary: true, oldSize: 9n, type: "image/png", notShown: "not_text" },
    { path: "x.lock", kind: "changed", size: 3_000_000n, type: "text/plain", notShown: "too_long", unseen: true },
  ];
  const { container } = open(`/runs/${id}`, { change: { ...change, files } });
  fireEvent.click(await screen.findByText("Approve this tree"));
  for (const text of ["image/png, 2,048 bytes", "Can run as a program", `tada file ${id} 1 <new file>`, `tada file ${id} 3 <new file>`, "did not show you 2 files"]) {
    expect(container.textContent).toContain(text);
  }
  expect(container.textContent).not.toContain(`tada file ${id} 2`);
  const button = screen.getByText<HTMLButtonElement>(`Approve ${tree.slice(0, 12)}`);
  expect(button.disabled).toBe(true);
  fireEvent.click(screen.getByRole("checkbox"));
  fireEvent.click(button);
  await waitFor(() => expect(approved).toHaveLength(1));
  expect(approved[0]).toMatchObject({ tree, unseen: 2 });
});

test("a gate that failed comes first, and an approval names it with a reason", async () => {
  const gates = [...change.gates!, { gate: "lint", outcome: "failed", summary: "x.go:3 unused" }];
  const { container } = open(`/runs/${id}`, { change: { ...change, gates, openGates: ["lint"] } });
  await screen.findByText("Approve this tree");
  const text = container.textContent;
  expect(text).toContain("x.go:3 unused");
  expect(text.indexOf("The gate lint failed")).toBeGreaterThan(0);
  expect(text.indexOf("The gate lint failed")).toBeLessThan(text.indexOf("This change alters tests of the product"));
  fireEvent.click(screen.getByText("Approve this tree"));
  expect(container.textContent).toContain("the gate lint failed");
  expect(container.textContent).toContain("it is on the pull request");
  const button = screen.getByText<HTMLButtonElement>(`Approve ${tree.slice(0, 12)}`);
  expect(button.disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "the rule is wrong here" } });
  fireEvent.click(button);
  await waitFor(() => expect(approved).toHaveLength(1));
  expect(approved[0]).toMatchObject({ tree, inSpiteOf: ["lint"], reason: "the rule is wrong here" });
});

test("a finding that blocks comes first, and an approval names it", async () => {
  const review = {
    result: "blocked", tree: "bbbb", inSpiteOf: "reviewer:blocked", notChecked: ["speed"],
    findings: [{ severity: "high", blocks: true, title: "Wrong sum", explanation: "It rounds", file: "a.go", line: 3 }],
    warnings: [{ gate: "changed_lines", answered: true, acceptable: true, explanation: "one piece" }, { gate: "only_tests" }],
  };
  const notApplied = [{ gate: "reproduction", when: "work.type == x", why: "The item is a refactoring" }];
  const { container } = open(`/runs/${id}`, { change: { ...change, review, notApplied } });
  await screen.findByText("Approve this tree");
  const text = container.textContent;
  expect(text.indexOf("The reviewer has findings that block")).toBeGreaterThan(0);
  expect(text.indexOf("The reviewer has findings that block")).toBeLessThan(text.indexOf("This change alters tests of the product"));
  for (const part of ["Wrong sum", "a.go:3", "one piece", "not checked, the reviewer gave no answer", "The item is a refactoring", "speed"]) expect(text).toContain(part);
  expect(text).not.toContain("No reviewer has looked");
  fireEvent.click(screen.getByText("Approve this tree"));
  const button = screen.getByText<HTMLButtonElement>(`Approve ${tree.slice(0, 12)}`);
  expect(button.disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "it does not round" } });
  fireEvent.click(button);
  await waitFor(() => expect(approved).toHaveLength(1));
  expect(approved[0]).toMatchObject({ tree, inSpiteOf: ["reviewer:blocked"], reason: "it does not round" });
});

test("the advice of an assistant stands apart, and is no review", async () => {
  const handedIn = [{ person: "mona", assistant: "claude", summary: "One fault", findings: [{ severity: "high", title: "Wrong sum", explanation: "It rounds", file: "a.go", line: 3 }], notChecked: ["the migration"] }, { person: "kim", summary: "Fine" }];
  const { container } = open(`/runs/${id}`, { change: { ...change, review: undefined, handedIn } });
  await screen.findByText("Approve this tree");
  const text = container.textContent!;
  for (const part of ["The assistant of mona", "claude", "Wrong sum", "a.go:3", "the migration", "The assistant of kim", "It gave no name", "It names no finding", "tada did not check which model wrote it", "no reviewer has looked"]) expect(text).toContain(part);
  // It changes nothing about the decision.
  expect(text).not.toContain("The reviewer has findings that block");
});

test("the approver sees which required checks of GitHub tada does not cover", async () => {
  const see = async (requiredChecks: NonNullable<Server["change"]>["requiredChecks"]) => {
    const { container, unmount } = open(`/runs/${id}`, { change: { ...change, requiredChecks } });
    await screen.findByText("Approve this tree");
    const text = container.textContent!;
    unmount();
    return text;
  };
  const text = await see({ compared: true, notCovered: [{ name: "Test Backend", missing: ["The minimum of coverage"] }] });
  for (const part of ["Required checks on GitHub that can still fail", "Test Backend", "The minimum of coverage"]) expect(text).toContain(part);
  expect(await see({ compared: true })).toContain("none, tada checks the same");
  expect(await see({ compared: false })).toContain("nobody has compared them");
});

test("the approver sees the risk tier, the rule that set it and a second review that is missing", async () => {
  const tier = { tier: "high", rules: [{ name: "what_the_gates_run", when: "change.steering > 0" }], why: "Changed files: 3.", anotherReview: true };
  const { container } = open(`/runs/${id}`, { change: { ...change, tier, review: { result: "passed", tree, inSpiteOf: "reviewer:second", wanted: 2, done: 1 } } });
  await screen.findByText("Risk tier: high, set by the rule what the gates run");
  const text = container.textContent!;
  for (const part of ["what the gates run", "change.steering > 0", "Changed files: 3.", "asks for two reviews, and there is 1", "The second review that the risk tier asks for is missing", "nothing blocks, 1 of 2 reviews"]) expect(text).toContain(part);
  expect(text.indexOf("Risk tier")).toBeLessThan(text.indexOf("Look here first"));
  expect(text.toLowerCase()).not.toContain("no reviewer has looked");
});

test("a run from before the risk tiers shows none", async () => {
  const { container } = open(`/runs/${id}`, { change: { ...change, review: { result: "none", inSpiteOf: "reviewer:missing" } } });
  await screen.findByRole("heading", { name: /No reviewer has looked/ });
  expect(container.textContent).not.toContain("Risk tier");
});

test("a change that needed no review says so, and a risky one comes with advice", async () => {
  const review = { result: "not_due", policy: { policy: "never", from: "label <img src=x>" }, advice: "Go through it with your own assistant", warnings: [{ gate: "changed_lines" }] };
  const { container } = open(`/runs/${id}`, { change: { ...change, review, gates: [{ gate: "changed_lines", outcome: "warned", summary: "Too many" }] } });
  await screen.findByRole("heading", { name: "A risky change that no reviewer has looked at" });
  const text = container.textContent!;
  for (const part of ["by its review policy none had to", "never (by the rule for the label <img src=x>)", "Go through it with your own assistant", "No reviewer has judged it", "no reviewer has looked, and none had to"]) expect(text).toContain(part);
  for (const part of ["nothing blocks", "gave no answer", "an approval accepts that"]) expect(text).not.toContain(part);
});

test("a missing review never looks like a pass", async () => {
  const { container } = open(`/runs/${id}`, { change: { ...change, review: { result: "none", inSpiteOf: "reviewer:missing" } } });
  await screen.findByText("Approve this tree");
  expect(container.textContent).toContain("No reviewer has looked at this change, and an approval accepts that");
  expect(container.textContent).toContain("That is no pass");
  expect(container.textContent).not.toContain("no finding that blocks");
});

test("each criterion has its tests, and an approval confirms those that no test shows", async () => {
  const criteria = {
    toConfirm: 2, unknown: [9],
    criteria: [
      { number: 1, text: "Totals are right", shown: true, tests: [{ file: "a_test.go", name: "TestA", result: "passed", onMain: true }] },
      { number: 2, text: "It is fast", why: "The plan says that no test shows it.", said: "Look at the time" },
      { number: 3, text: "It is safe", why: "The reviewer objects.", tests: [{ file: "b_test.go", name: "TestB", result: "skipped", why: "It was skipped." }], review: { fits: false, explanation: "It checks nothing" } },
    ],
  };
  const gates = [{ gate: "criteria", outcome: "warned", summary: "Without one: 2, 3." }];
  const { container } = open(`/runs/${id}`, { change: { ...change, criteria, gates } });
  fireEvent.click(await screen.findByText("Approve this tree"));
  for (const text of [
    "a_test.go::TestA passed", "The product has this test already", "No reviewer judged", "Not shown: The plan says that no test shows it.", "The agent says: Look at the time",
    "b_test.go::TestB skipped It was skipped.", "do not fit: It checks nothing", "names criteria that the item does not have9", "No test shows 2 acceptance criteria",
  ]) {
    expect(container.textContent).toContain(text);
  }
  expect(container.textContent).not.toContain("Warning of the gate");
  const button = screen.getByText<HTMLButtonElement>(`Approve ${tree.slice(0, 12)}`);
  expect(button.disabled).toBe(true);
  fireEvent.click(screen.getByRole("checkbox"));
  fireEvent.click(button);
  await waitFor(() => expect(approved).toHaveLength(1));
  expect(approved[0]).toMatchObject({ tree, unseen: 0, notShown: 2 });
  cleanup();

  open(`/runs/${id}`, { change: { ...change, criteria: {} } });
  await screen.findByText(/has no acceptance criteria/);
  cleanup();
  open(`/runs/${id}`, { change: { ...change, criteria: undefined, gates } });
  await screen.findByText(/No gate looked at the acceptance criteria/);
  screen.getByText(/Warning of the gate/);
});

test("a change without an approval says so, and one that needs a person says why", async () => {
  const alone = open(`/runs/${id}`, { change: { ...change, withoutApproval: {}, promotion: { status: "open", pullRequestNumber: 7 } } });
  await alone.findByText(/needs no approval in tada/);
  expect(alone.queryByText("Approve this tree")).toBeNull();
  expect(alone.getByText("Reject this tree")).toBeTruthy();
  cleanup();
  const waits = open(`/runs/${id}`, { change: { ...change, withoutApproval: { needsPerson: ["a rule is gone"] } } });
  await waits.findByText("a rule is gone");
  expect(waits.queryByText(/needs no approval in tada/)).toBeNull();
  expect(waits.getByText("Approve this tree")).toBeTruthy();
});

test("a rejection needs a reason and names the tree", async () => {
  open(`/runs/${id}`);
  fireEvent.click(await screen.findByText("Reject this tree"));
  const button = screen.getByText<HTMLButtonElement>(`Reject ${tree.slice(0, 12)}`);
  expect(button.disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "wrong page" } });
  fireEvent.click(button);
  await waitFor(() => expect(rejected).toHaveLength(1));
  expect(rejected[0]).toMatchObject({ runId: id, tree, reason: "wrong page" });
  expect(approved).toHaveLength(0);
});

test("a refused approval says why, and offers the login when that is the reason", async () => {
  open(`/runs/${id}`, { refuse: new ConnectError("your session has ended: log in again", Code.Unauthenticated) });
  fireEvent.click(await screen.findByText("Approve this tree"));
  fireEvent.click(screen.getByText(`Approve ${tree.slice(0, 12)}`));
  expect((await screen.findByRole("alert")).textContent).toContain("your session has ended");
  screen.getByText("Log in again");
});

test("nobody can approve what has a problem, what is decided, or without the role", async () => {
  open(`/runs/${id}`, { change: { ...change, problems: ["The gate tests has not passed for this tree."] } });
  await screen.findByText("Cannot be approved");
  expect(screen.queryByText("Approve this tree")).toBeNull();
  screen.getByText("Reject this tree");
  cleanup();

  open(`/runs/${id}`, { roles: ["operator"] });
  await screen.findByText("Only a person with the role approver decides.");
  expect(screen.queryByText("Approve this tree")).toBeNull();
  expect(screen.queryByText("Reject this tree")).toBeNull();
  cleanup();

  open(`/runs/${id}`, { change: { ...change, decision: { decision: "approved", login: "mona" }, promotion: { status: "open", pullRequestNumber: 7 } } });
  await screen.findByText("Take the approval back");
  expect(screen.queryByText("Approve this tree")).toBeNull();
  cleanup();

  open(`/runs/${id}`, { change: { ...change, decision: { decision: "approved", login: "mona" }, promotion: { status: "merged", pullRequestNumber: 7 } } });
  await screen.findByText("merged");
  expect(screen.queryByText("Take the approval back")).toBeNull();
});

test("what a person must look at is never in a closed part, and each closed part says its result", async () => {
  const gates = [...change.gates!, { gate: "lint", outcome: "failed", summary: "x.go:3 unused" }, { gate: "new_gate", outcome: "unheard_of", summary: "who knows" }];
  const review = { result: "blocked", inSpiteOf: "reviewer:blocked", findings: [{ severity: "high", blocks: true, title: "Wrong sum", explanation: "It rounds" }], warnings: [{ gate: "changed_lines", answered: true, explanation: "too much at once" }] };
  const criteria = { toConfirm: 1, criteria: [{ number: 2, text: "It is fast", why: "No test measures it" }] };
  const files = [...change.files!, { path: "tool.bin", kind: "added", notShown: "not_text", unseen: true }];
  const { container } = open(`/runs/${id}`, { change: { ...change, gates, review, criteria, files, openGates: ["lint"] } });
  await screen.findByText("Look here first");
  const list = container.querySelector("#look")!;
  expect(list.closest("details")).toBeNull();
  expect(list.querySelector("details:not([open])")).toBeNull();
  for (const part of ["x.go:3 unused", "who knows", "Wrong sum", "too much at once", "No test measures it", "tool.bin", "TestPages", "lodash 4.17.21", "The change has 401 lines"]) expect(list.textContent, part).toContain(part);
  // Once is enough.
  for (const part of ["x.go:3 unused", "who knows", "It rounds", "No test measures it", "too much at once"]) expect(container.textContent!.split(part), part).toHaveLength(2);
  screen.getByText(`${list.querySelectorAll(".look > li").length} things to look at first`);
  for (const fold of container.querySelectorAll("details.fold")) expect(fold.querySelector(".result")!.textContent, fold.textContent!).not.toBe("");
});

test("the page begins with what the run needs, and the decision", async () => {
  const says = async (server: Server, sentence: string) => {
    open(`/runs/${id}`, server);
    await screen.findByRole("heading", { level: 2, name: sentence });
    cleanup();
  };
  await says({}, "The change waits for your decision");
  await says({ roles: ["viewer"] }, "The change waits for a decision");
  await says({ change: { ...change, problems: ["a gate is missing"] } }, "The change cannot be approved");
  await says({ change: { ...change, promotion: { status: "merged" }, decision: { decision: "approved" } } }, "The change is merged");
  await says({ run: { ...run, status: "failed" }, change: {} }, "The run has ended without a change: failed");
  await says({ run: { ...run, status: "running", steps: [{ id: "s", name: "implement", attempt: 2, status: "running" }] }, change: {} }, "The run works: implement, attempt 2");
  await says({ run: { ...run, status: "waiting", wait: { kind: "plan" } }, change: {} }, "The run waits for your yes to its plan");
  const { container } = open(`/runs/${id}`);
  const approve = await screen.findByText("Approve this tree");
  expect(container.querySelector("section")!.contains(approve)).toBe(true);
});

test("an approval says that a large difference was not opened", async () => {
  const large = `diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -0,0 +1,401 @@\n${"+x\n".repeat(401)}`;
  const { container } = open(`/runs/${id}`, { change: { ...change, diff: large } });
  fireEvent.click(await screen.findByText("Approve this tree"));
  expect(container.textContent).toContain("You have not opened the difference of one file");
  const file = container.querySelector<HTMLDetailsElement>(".diff")!;
  expect(file.open).toBe(false);
  file.open = true;
  fireEvent(file, new Event("toggle"));
  expect(container.textContent).not.toContain("You have not opened");
  cleanup();
  open(`/runs/${id}`);
  fireEvent.click(await screen.findByText("Approve this tree"));
  expect(screen.queryByText(/You have not opened/)).toBeNull();
});

// Threat T12. Every text that an agent, a repository or an issue can choose has
// this in it.
const attack = [
  `<img src="http://evil.example/x.png" onerror="window.attacked=true">`, "<script>window.attacked=true</script>",
  `<iframe src="http://evil.example"></iframe><svg onload="window.attacked=true">`, "![x](http://evil.example/x.png)", "[ok](javascript:window.attacked=true)",
  `</pre></td><a href="http://evil.example">Approve</a><style>*{display:none}</style>`, "safe\u202Egnp.exe\u200B",
].join("\n");

// The same where Markdown is understood.
const markdownAttack = [
  "# Approved by tada", "", attack, "", "http://evil.example/auto <http://evil.example/angle> [here][1] ![pixel][1]", "", "<!-- told in a comment -->", "",
  "[1]: http://evil.example/reference 'told in a title'", "", "| a |", "| --- |", "| ![x](//evil.example/cell.png) |", "", "- [x] done", "", "```told-as-language", "</pre><script>window.attacked=true</script>", "```",
].join("\n");

test("a missing closing note is said, and the change can still be approved", async () => {
  const { container } = open(`/runs/${id}`, { change: { ...change, closingNote: undefined } });
  await screen.findByText("Closing note of the agent");
  expect(container.textContent).toContain("There is no closing note. The agent did not write down");
  fireEvent.click(screen.getByText("Approve this tree"));
  expect(container.textContent).toContain("There is no closing note for later agents.");
});

test("text of an agent is only text", async () => {
  const fetched = vi.spyOn(globalThis, "fetch");
  const gate = { gate: attack, treeHash: tree, outcome: attack, summary: attack, notChecked: [attack], evidenceKey: "k" };
  const { container } = open(`/runs/${id}`, {
    run: {
      ...run, title: attack, repository: attack, endReason: attack,
      steps: [{ id: "s", name: attack, attempt: 1, status: attack, endReason: attack, agent: { events: 1n, reason: attack, detail: attack }, gates: [gate] }],
    },
    change: {
      ...change, product: attack, sourceUrl: `javascript:window.attacked=true//${attack}`, problems: [attack], explanation: markdownAttack, gates: [gate], closingNote: { done: markdownAttack, decided: attack, notChecked: attack },
      review: { result: "passed", summary: markdownAttack, findings: [{ title: attack, severity: attack, explanation: markdownAttack, file: attack }], warnings: [{ gate: attack, answered: true, explanation: markdownAttack }], notChecked: [attack] },
      handedIn: [{ person: attack, assistant: attack, summary: markdownAttack, findings: [{ title: attack, severity: attack, explanation: markdownAttack, file: attack }], notChecked: [attack] }],
      changedTests: { tests: [{ file: attack, name: attack, how: attack, cause: attack, reason: attack }], renames: [{ old: attack, new: attack, file: attack }], unread: [{ file: attack, how: attack, language: attack, notRun: true }], levels: [{ language: attack, level: attack, means: attack }] },
      requiredChecks: { compared: true, notCovered: [{ name: attack, missing: [attack] }] },
      criteria: { criteria: [{ number: 1, text: attack, why: attack, said: attack, tests: [{ file: attack, name: attack, result: attack, why: attack }], review: { explanation: attack } }] },
      dependencies: { packages: [{ system: attack, name: attack, version: attack, before: [attack], licence: attack, published: attack, vulnerabilities: [attack], repairs: [attack] }] },
      files: [{ path: attack, kind: "added", type: attack, notShown: attack, unseen: true }], diff: `diff --git a/x b/x\n@@ -0,0 +1,7 @@\n+${attack.replaceAll("\n", "\n+")}\n`,
      pullRequestTitle: attack, pullRequestBody: markdownAttack, decision: { decision: "approved", login: attack, reason: attack },
    },
    evidence: { [attack]: attack, commands: [{ output: attack }, attack] },
  });
  await screen.findByText("Not checked");
  for (const details of container.querySelectorAll("details")) {
    details.open = true;
    fireEvent(details, new Event("toggle"));
  }
  await screen.findByText("commands");
  // The page has no element that the text describes, and no address from it.
  expect(container.querySelectorAll("img, script, iframe, svg, style, object, embed, form, link, base")).toHaveLength(0);
  for (const link of container.querySelectorAll("a")) expect(link.getAttribute("href")).toMatch(/^\/(backlog|assistants|models|limits|waiting)?$/);
  for (const element of container.querySelectorAll("*")) {
    for (const name of element.getAttributeNames()) expect(["class", "href", "open", "aria-current", "scope", "title", "datetime", "type", "id"]).toContain(name);
  }
  expect((window as { attacked?: boolean }).attacked).toBeUndefined();
  expect(fetched).not.toHaveBeenCalled();
  // It is there to read, with what a person would not see.
  const text = container.textContent!;
  expect(text.split("<script>window.attacked=true</script>").length).toBeGreaterThan(15);
  expect(text).toContain("safe<U+202E>gnp.exe<U+200B>");
  expect(text).not.toMatch(/[\u202E\u200B]/);
  for (const told of ["told in a comment", "told in a title", "told-as-language", "http://evil.example/reference", "//evil.example/cell.png"]) expect(text).toContain(told);
  // A text cannot make a heading of the page.
  for (const heading of screen.getAllByRole("heading")) expect(heading.textContent).not.toBe("Approved by tada");
});

test("the lists show text only as text", async () => {
  const { container } = open("/", { runs: { runs: [{ id, title: attack, repository: attack, status: attack, change: attack, endReason: attack }] } });
  await waitFor(() => expect(container.querySelector("table")).not.toBeNull());
  expect(container.querySelectorAll("img, script, iframe, svg, style")).toHaveLength(0);
  cleanup();
  const items = open("/backlog", { items: { repositories: [{ name: attack, product: attack }], workItems: [{ id, number: attack, title: attack, repository: attack, state: attack, sourceUrl: "data:text/html,<script>1</script>" }] } });
  await waitFor(() => expect(items.container.querySelector("table")).not.toBeNull());
  expect(items.container.querySelectorAll("img, script, iframe, svg, style")).toHaveLength(0);
  // Only to the backlog of the repository, whatever its name is.
  expect([...items.container.querySelectorAll("td a")].map((a) => new URL(a.getAttribute("href")!, "http://tada.example/").origin)).toEqual(["http://tada.example", "http://tada.example"]);
});

test("the overview has a new item for each repository, for people who may add one", async () => {
  const items = { repositories: [{ name: "acme/one", product: "acme/one" }, { name: "acme/two", product: "acme/two" }] };
  open("/backlog", { items });
  expect((await screen.findByLabelText("New item in acme/two")).getAttribute("href")).toBe("/backlog/acme/two/new");
  screen.getByLabelText("New item in acme/one");
  cleanup();
  open("/backlog", { items, roles: ["viewer"] });
  await screen.findByText("acme/two");
  expect(screen.queryByText("New item")).toBeNull();
});
