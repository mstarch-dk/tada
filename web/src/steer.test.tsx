import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { ChangeService } from "./gen/tada/v1/change_pb";
import { OverviewService } from "./gen/tada/v1/overview_pb";
import { RunService, type GetRunResponseSchema } from "./gen/tada/v1/run_pb";

const id = "0190f1b2-0000-7000-8000-000000000001";
type Run = Omit<MessageInitShape<typeof GetRunResponseSchema>, "$typeName">;

const steps = [
  { id: "a", name: "baseline", attempt: 1, status: "succeeded" },
  { id: "b", name: "implement", attempt: 1, status: "running", agent: { events: 3n } },
];
const works: Run = { title: "The export", repository: "acme/market-radar", status: "running", item: "MR-1", canPause: true, steps };
const paused: Run = { ...works, status: "waiting", canPause: false, steps: [], wait: { kind: "pause", item: "MR-1", pause: { askedBy: "mona", reason: "Wait for the <b>design</b>" } } };

let role: string;
let run: Run;
let refuse: ConnectError | undefined;
let calls: unknown[];

function open(address = `/runs/${id}`) {
  window.history.replaceState(null, "", address);
  const did = (name: string, then?: Run) => (request: { runId: string; message?: string; reason?: string; text?: string }) => {
    if (refuse) throw refuse;
    calls.push([name, request.runId, request.message ?? request.reason ?? request.text]);
    run = then ?? run;
    return {};
  };
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: [role] } }) });
    service(ChangeService, { getChange: () => ({}) });
    service(OverviewService, { listWaiting: () => ({ runs: [{ runId: id, repository: "acme/market-radar", item: "MR-1", title: "The export", kind: "pause" }] }) });
    service(RunService, {
      getRun: () => run,
      sendMessage: did("message"),
      pauseRun: did("pause", { ...works, canPause: false, pause: { askedBy: "mona", reason: "" } }),
      resumeRun: did("resume", works),
      interruptRun: did("interrupt", { ...works, status: "failed", canPause: false, steps: [] }),
    });
  });
  return render(<App api={connect(transport)} />);
}

const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;

beforeEach(() => {
  window.scrollTo = () => {}; // jsdom has none
  [role, run, refuse, calls] = ["operator", works, undefined, []];
});
afterEach(cleanup);

test("a message goes to the agent, and a refusal keeps its text", async () => {
  open();
  const box = (await screen.findByLabelText("Message for the agent")) as HTMLTextAreaElement;
  expect(button("Send the message").disabled).toBe(true);
  expect(screen.getByText(/somebody else approves the change/)).toBeTruthy();
  fireEvent.change(box, { target: { value: "Look at zero" } });
  refuse = new ConnectError("no agent works in this run now", Code.FailedPrecondition);
  fireEvent.click(button("Send the message"));
  await screen.findByText(/no agent works/);
  expect(box.value).toBe("Look at zero");
  refuse = undefined;
  fireEvent.click(button("Send the message"));
  await expect.poll(() => calls).toEqual([["message", id, "Look at zero"]]);
});

test("a run is paused and goes on, and a pause can be taken back", async () => {
  open();
  fireEvent.change(await screen.findByLabelText("Reason"), { target: { value: "Another way?" } });
  fireEvent.click(button("Pause the run"));
  await screen.findByText(/wants the run to pause/);
  fireEvent.click(button("Do not pause it"));
  await screen.findByRole("button", { name: "Pause the run" });
  expect(calls).toEqual([["pause", id, "Another way?"], ["resume", id, ""]]);
});

test("a paused run says who and why, and goes on with a message", async () => {
  run = paused;
  const { container } = open();
  await screen.findByText("The run is paused");
  expect(container.textContent).toContain("Wait for the <b>design</b>");
  expect(screen.queryByRole("button", { name: "Pause the run" })).toBeNull();
  fireEvent.change(screen.getByLabelText("Message for the next agent"), { target: { value: "Go left" } });
  fireEvent.click(button("Go on, with this message"));
  await expect.poll(() => calls).toEqual([["resume", id, "Go left"]]);
});

test("an interrupt ends the run, so the page asks again", async () => {
  open();
  fireEvent.click(await screen.findByRole("button", { name: "Interrupt the agent" }));
  expect(calls).toEqual([]);
  expect(screen.getByText(/pause the run instead/)).toBeTruthy();
  fireEvent.click(button("Yes, interrupt it"));
  await expect.poll(() => calls).toEqual([["interrupt", id, ""]]);
});

test("a viewer sees who stepped in, and can do nothing", async () => {
  role = "viewer";
  run = { ...works, interventions: [{ person: "mona", what: "pause", step: "implement 1", reason: "Another way?" }, { person: "mona", assistant: "claude", what: "answer" }] };
  const { container } = open();
  await screen.findByText("What people did");
  for (const text of ["mona asked for a pause at implement 1", "Another way?", "claude, the assistant of mona, answered the agent before the first step", "You need the role operator"]) expect(container.textContent).toContain(text);
  for (const name of ["Pause the run", "Send the message", "Interrupt the agent"]) expect(screen.queryByRole("button", { name })).toBeNull();
});

test("a paused run stands on Waiting for me", async () => {
  open("/waiting");
  await screen.findByText("Paused runs: 1");
  expect(screen.getByRole("link", { name: "The export" }).getAttribute("href")).toBe(`/runs/${id}`);
});
