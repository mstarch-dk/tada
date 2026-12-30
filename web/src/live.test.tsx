import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { BacklogService } from "./gen/tada/v1/backlog_pb";
import { ChangeService, type GetChangeResponseSchema } from "./gen/tada/v1/change_pb";
import { OverviewService, type ListWaitingResponseSchema } from "./gen/tada/v1/overview_pb";
import { RunService, type GetRunResponseSchema } from "./gen/tada/v1/run_pb";

const repository = "acme/market-radar";
const id = "0190f1b2-0000-7000-8000-000000000001";
const other = "0190f1b2-0000-7000-8000-000000000002";
type Of<T extends Parameters<typeof Object>[0]> = Omit<T, "$typeName">;
type Run = Of<MessageInitShape<typeof GetRunResponseSchema>>;
type Change = Of<MessageInitShape<typeof GetChangeResponseSchema>>;
type Waits = Of<MessageInitShape<typeof ListWaitingResponseSchema>>;

const baseline = { id: "a", name: "baseline", attempt: 1, status: "succeeded" };
const agent = (events: bigint) => ({ id: "b", name: "implement", attempt: 1, status: "running", agent: { events } });
const works: Run = { title: "The export", repository, status: "running", item: "MR-1", itemVersion: 3, canPause: true, steps: [baseline, agent(3n)] };
const gates: Run = { ...works, steps: [baseline, { ...agent(9n), status: "succeeded", agent: { events: 9n, reason: "finished" } }, { id: "c", name: "gates", attempt: 1, status: "running" }] };
const plans = (summary: string, itemVersion = 3): Run => ({ ...works, status: "waiting", canPause: false, itemVersion, wait: { kind: "plan", item: "MR-1", itemVersion, plan: { summary } } });
const ended: Run = { ...gates, status: "succeeded", canPause: false };
const change = (tree: string): Change => ({ tree, product: "acme/product", files: [{ path: "a.go", kind: "changed", addedLines: 1 }] });
const plan = (runId: string, item: string, itemVersion = 3) => ({ runId, repository, item, itemVersion, title: `Plan of ${item}`, kind: "plan" });

let run: Run, changed: Change, waiting: Waits;
let refuse: ConnectError | undefined;
/** Each request for a run or for what waits: whether the page sent it by itself. */
let asked: boolean[];
let hidden: boolean;

async function open(address = `/runs/${id}`) {
  window.history.replaceState(null, "", address);
  const ask = <T,>(answer: () => T) => (_: unknown, context: { requestHeader: Headers }) => {
    asked.push(context.requestHeader.has("Tada-Unattended"));
    if (refuse) throw refuse;
    return answer();
  };
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: ["admin"] } }) });
    service(RunService, { getRun: ask(() => run) });
    service(ChangeService, { getChange: () => changed });
    service(OverviewService, { listWaiting: ask(() => waiting) });
    service(BacklogService, { getItem: () => ({ details: { item: { number: "MR-1", version: 3 }, description: "It is slow" } }) });
  });
  render(<App api={connect(transport)} />);
  await pass(1000);
}

const pass = (milliseconds: number) => act(() => vi.advanceTimersByTimeAsync(milliseconds));
const minute = () => pass(60_000);
const turn = async (away: boolean) => {
  hidden = away;
  document.dispatchEvent(new Event("visibilitychange"));
  await pass(1000);
};
const text = () => document.querySelector("main")!.textContent!;
const box = (label: string) => screen.getByLabelText(label) as HTMLTextAreaElement;
const write = (label: string, value: string) => fireEvent.change(box(label), { target: { value } });
const show = async () => {
  fireEvent.click(screen.getByRole("button", { name: "Show what is new" }));
  await pass(1000);
};

beforeEach(() => {
  vi.useFakeTimers();
  window.scrollTo = () => {}; // jsdom has none
  vi.spyOn(document, "hidden", "get").mockImplementation(() => hidden);
  [run, changed, waiting, refuse, asked, hidden] = [works, {}, { runs: [plan(id, "MR-1")] }, undefined, [], false];
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

test("the page of a run shows a step, a wait and the end within a minute", async () => {
  await open();
  expect(text()).toContain("The run works: implement, attempt 1");
  run = gates;
  await minute();
  expect(text()).toContain("The run works: gates, attempt 1");
  run = plans("Read it in parts");
  await minute();
  for (const now of ["The run waits for your yes to its plan", "Read it in parts"]) expect(text()).toContain(now);
  run = works; // somebody else said yes
  await minute();
  expect(text()).toContain("The run works: implement");
  [run, changed] = [ended, change("aaaa")];
  await minute();
  expect(text()).toContain("The change waits for your decision");
  expect(screen.queryByText("Show what is new")).toBeNull();
});

test("only the first request is one of the person, and after the end there are no more", async () => {
  await open();
  await minute();
  expect(asked[0]).toBe(false);
  expect(asked.length).toBeGreaterThan(1);
  expect(asked.slice(1)).not.toContain(false);
  run = { ...ended, status: "failed" };
  await minute();
  const before = asked.length;
  await pass(3_600_000);
  expect(asked).toHaveLength(before);
});

test.each([`/runs/${id}`, "/waiting"])("in a hidden tab, %s asks for nothing, and at once when the person comes back", async (address) => {
  await open(address);
  await turn(true);
  const before = asked.length;
  await pass(3_600_000);
  expect(asked).toHaveLength(before);
  await turn(false);
  expect(asked).toHaveLength(before + 1);
  await minute();
  expect(asked.length).toBeGreaterThan(before + 1);
});

test("an answer that comes when the tab is hidden already asks for no other one", async () => {
  await open();
  let answer = (_: Run) => {};
  run = new Promise<Run>((resolve) => (answer = resolve)) as unknown as Run;
  await pass(30_000);
  await turn(true);
  const before = asked.length;
  run = gates;
  answer(gates);
  await pass(3_600_000);
  expect(asked).toHaveLength(before);
});

test("a message that a person writes stays while the same agent works, and the page goes on", async () => {
  await open();
  write("Message for the agent", "Look at zero");
  const field = box("Message for the agent");
  run = { ...works, steps: [baseline, agent(8n)] };
  await minute();
  expect(text()).toContain("8 events");
  expect(box("Message for the agent")).toBe(field);
  expect(field.value).toBe("Look at zero");
});

test("a message stays when its agent has finished, and the page says what happens now", async () => {
  await open();
  write("Message for the agent", "Look at zero");
  run = gates;
  await minute();
  expect(box("Message for the agent").value).toBe("Look at zero");
  expect(screen.getByRole("status").textContent).toContain("There is something new: The run works: gates, attempt 1");
  [run, changed] = [ended, change("aaaa")];
  await minute();
  expect(box("Message for the agent").value).toBe("Look at zero");
  expect(screen.getByRole("status").textContent).toContain("The change waits for your decision");
  await show();
  expect(screen.queryByRole("status")).toBeNull();
  screen.getByRole("button", { name: "Approve this tree" });
});

test("another plan never comes under the button of the one that a person reads", async () => {
  run = plans("Read it in parts");
  await open();
  run = plans("Delete the export", 4);
  await minute();
  expect(text()).toContain("Read it in parts");
  expect(text()).not.toContain("Delete the export");
  await show();
  expect(text()).toContain("Delete the export");
});

test("a change that is shown for approval is exchanged only after a click", async () => {
  // As when the change came between the two requests of the page: the run still counts as active.
  changed = change("aaaa");
  await open();
  screen.getByRole("button", { name: "Approve this tree" });
  changed = change("bbbb");
  await minute();
  expect(screen.getByRole("status").textContent).toContain("The change is another one now");
  fireEvent.click(screen.getByRole("button", { name: "Approve this tree" }));
  expect(screen.getByRole("button", { name: /^Approve aaaa/ })).toBeTruthy();
  await show();
  fireEvent.click(screen.getByRole("button", { name: "Approve this tree" }));
  expect(screen.getByRole("button", { name: /^Approve bbbb/ })).toBeTruthy();
  // The same tree, judged in another way, is no quiet exchange either.
  changed = { ...change("bbbb"), problems: ["A gate failed"] };
  await minute();
  expect(text()).not.toContain("A gate failed");
  screen.getByRole("status");
});

test("when tada does not answer, the page stays, says so, and goes on later", async () => {
  await open();
  refuse = new ConnectError("no answer", Code.Unavailable);
  await minute();
  expect(screen.getByRole("alert").textContent).toContain("no answer");
  expect(text()).toContain("The run works: implement");
  [refuse, run] = [undefined, gates];
  await minute();
  expect(screen.queryByRole("alert")).toBeNull();
  expect(text()).toContain("The run works: gates");
  // Without a session there is no use in asking again.
  refuse = new ConnectError("log in again", Code.Unauthenticated);
  await minute();
  const before = asked.length;
  await minute();
  expect(asked).toHaveLength(before);
  screen.getByText("Log in again");
});

test("an answer from before a click on Refresh does not come after it", async () => {
  await open();
  let answer = (_: Run) => {};
  const old = new Promise<Run>((resolve) => (answer = resolve));
  run = old as unknown as Run;
  await pass(30_000);
  run = gates;
  fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
  await pass(1000);
  answer(works);
  await pass(1000);
  expect(text()).toContain("The run works: gates");
});

test("Waiting for me shows a new entry, also while a plan is open there", async () => {
  await open("/waiting");
  fireEvent.click(screen.getByRole("button", { name: "Read MR-1" }));
  run = plans("Read it in parts");
  await pass(1000);
  fireEvent.click(screen.getByRole("button", { name: "Close MR-1" }));
  fireEvent.click(screen.getByRole("button", { name: "Read MR-1" }));
  await pass(1000);
  write("Comment for the agent", "Leave the PDF");
  waiting = { runs: [plan(other, "MR-2"), plan(id, "MR-1")], changes: [{ runId: other, repository, title: "A new change" }] };
  await minute();
  for (const now of ["Quick decisions: 3", "Plan of MR-2", "A new change"]) expect(text()).toContain(now);
  expect(box("Comment for the agent").value).toBe("Leave the PDF");
  expect(screen.queryByRole("status")).toBeNull();
});

test.each([["changed", [plan(id, "MR-1", 4)]], ["went away", []]])("an open entry that %s stays until the person asks", async (_, runs) => {
  run = plans("Read it in parts");
  await open("/waiting");
  fireEvent.click(screen.getByRole("button", { name: "Read MR-1" }));
  await pass(1000);
  write("Comment for the agent", "Leave the PDF");
  waiting = { runs: [...runs, plan(other, "MR-2")] };
  await minute();
  expect(box("Comment for the agent").value).toBe("Leave the PDF");
  expect(screen.getByRole("status").textContent).toContain(`Quick decisions now: ${runs.length + 1}`);
  await show();
  expect(text()).toContain("Plan of MR-2");
});

test("a reason for a request, and the question about all plans, keep what they are about", async () => {
  const request = { number: 7, version: 2, question: "May we?", askedBy: "tada" };
  waiting = { requests: [{ repository, request }], runs: [plan(id, "MR-1"), plan(other, "MR-2")] };
  await open("/waiting");
  write("Reason for request 7", "No need");
  waiting = { ...waiting, requests: [{ repository, request: { ...request, version: 3, question: "May we delete it?" } }] };
  await minute();
  expect(text()).not.toContain("May we delete it?");
  expect(box("Reason for request 7").value).toBe("No need");
  await show();
  write("Reason for request 7", "");
  fireEvent.click(screen.getByRole("button", { name: `All 2 plans of ${repository} go` }));
  waiting = { ...waiting, runs: [...waiting.runs!, plan("0190f1b2-0000-7000-8000-000000000003", "MR-3")] };
  await minute();
  screen.getByRole("button", { name: "Yes, all 2 go" });
  screen.getByRole("status");
});
