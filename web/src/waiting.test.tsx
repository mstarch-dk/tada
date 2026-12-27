import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { BacklogService, type AnswerRequestRequest } from "./gen/tada/v1/backlog_pb";
import { OverviewService, type ListWaitingResponseSchema } from "./gen/tada/v1/overview_pb";
import { ReleaseService, type ChangeModeRequest } from "./gen/tada/v1/release_pb";
import { RunService, type AnswerRunRequest, type RunWaitSchema } from "./gen/tada/v1/run_pb";

const repository = "acme/market-radar";
const id = (n: number) => `0190f1b2-0000-7000-8000-00000000000${n}`;

let role: string;
let waiting: Omit<MessageInitShape<typeof ListWaitingResponseSchema>, "$typeName">;
let wait: Omit<MessageInitShape<typeof RunWaitSchema>, "$typeName">;
let itemVersion: number;
let refuse: ConnectError | undefined;
let agreed: string[];
let answers: AnswerRunRequest[], moded: ChangeModeRequest[], replies: AnswerRequestRequest[];

function open(address = "/waiting") {
  window.history.replaceState(null, "", address);
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: [role] } }) });
    service(OverviewService, {
      listWaiting: () => waiting,
      agreeNothingToDo(request) {
        agreed.push(request.runId);
        waiting.closed = [];
        return {};
      },
    });
    service(RunService, {
      getRun: () => ({ repository, title: "The export", status: "waiting", mode: "manual", item: "MR-1", itemVersion: 3, wait }),
      answerRun(request) {
        if (refuse) throw refuse;
        answers.push(request);
        waiting.runs = [];
        return {};
      },
    });
    service(BacklogService, {
      getItem: () => ({ details: { item: { number: "MR-1", version: itemVersion, title: "The export" }, description: "It is slow", acceptanceCriteria: [{ number: 2, text: "Under a second" }], comments: [{ number: 1, text: "Only the CSV", author: "nora" }] } }),
      answerRequest: (request) => (replies.push(request), {}),
    });
    service(ReleaseService, { changeMode: (request) => (moded.push(request), {}) });
  });
  return render(<App api={connect(transport)} />);
}

const button = (name: string | RegExp) => screen.getByRole("button", { name }) as HTMLButtonElement;
const plan = (n: number) => ({ runId: id(n), repository, item: `MR-${n}`, itemVersion: 3, title: `Plan ${n}`, mode: "plan", kind: "plan" });

beforeEach(() => {
  window.scrollTo = () => {}; // jsdom has none
  role = "operator";
  itemVersion = 3;
  refuse = undefined;
  agreed = [];
  [answers, moded, replies] = [[], [], []];
  wait = { kind: "question", item: "MR-1", itemVersion: 3, plan: { summary: "Read it in parts", risks: ["The PDF stays slow"] }, questions: [{ number: 4, text: "How many rows?" }, { number: 5, text: "Which order?", answer: "By date", answeredBy: "claude, the assistant of mona" }] };
  waiting = { runs: [{ ...plan(1), kind: "question" }] };
});
afterEach(cleanup);

test("quick decisions stand apart from the items for a person", async () => {
  waiting = {
    runs: [{ ...plan(1), kind: "question" }, plan(2), { ...plan(3), kind: "pause" }],
    requests: [{ repository, request: { number: 7, version: 2, question: "May we?", askedBy: "tada", waiting: ["MR-3"] } }],
    changes: [{ runId: id(5), repository, title: "A change", needsPerson: ["the gate lint failed"] }],
    closed: [{ runId: id(6), repository, number: "MR-6", title: "Nothing to do", reason: "It works already" }],
    items: [{ repository, number: "MR-9", title: "Buy a domain", state: "ready", forPerson: true }],
    drafts: [{ repository, drafts: 4 }],
  };
  const { container } = open();
  await screen.findByText("Quick decisions: 6");
  const text = container.textContent;
  const work = text.indexOf("Work for a person: 1");
  for (const quick of ["Questions of agents: 1", "Plans: 1", "Paused runs: 1", "Requests: 1", "Changes: 1", "Closed without a change: 1", "the gate lint failed"]) expect(text.indexOf(quick), quick).toBeLessThan(work);
  for (const slow of ["Buy a domain", "only a person can do it", `${repository}: 4`]) expect(text.indexOf(slow), slow).toBeGreaterThan(work);
  expect(screen.getByRole("link", { name: "A change" }).getAttribute("href")).toBe(`/runs/${id(5)}`);
});

test("a question is answered there, with the plan and the item next to it", async () => {
  const { container } = open();
  fireEvent.click(await screen.findByRole("button", { name: "Read MR-1" }));
  await screen.findByText("How many rows?");
  for (const text of ["It is slow", "Under a second", "Only the CSV", "Read it in parts", "The PDF stays slow", "nothing has checked it", "claude, the assistant of mona has written an answer"]) expect(container.textContent).toContain(text);
  expect(button("Send the answers").disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("Answer to question 4"), { target: { value: "Ten" } });
  refuse = new ConnectError("MR-1 was changed since you read it", Code.Aborted);
  fireEvent.click(button("Send the answers"));
  await screen.findByText("MR-1 was changed since you read it");
  expect((screen.getByLabelText("Answer to question 4") as HTMLTextAreaElement).value).toBe("Ten");
  refuse = undefined;
  fireEvent.click(button("Send the answers"));
  await screen.findByText("Nothing waits for a decision.");
  expect(answers[0]).toMatchObject({ runId: id(1), itemVersion: 3, answers: { 4: "Ten" }, comment: "" });
});

test("a person says go, also with a correction, but not for an item that changed", async () => {
  waiting = { runs: [plan(1)] };
  wait = { kind: "plan", item: "MR-1", itemVersion: 3, plan: { summary: "Read it in parts" } };
  itemVersion = 4;
  open();
  fireEvent.click(await screen.findByRole("button", { name: "Read MR-1" }));
  await screen.findByText(/The item changed while the page loaded/);
  expect(button("Go").disabled).toBe(true);
  itemVersion = 3;
  fireEvent.click(button("Load it again"));
  await waitFor(() => expect(button("Go").disabled).toBe(false));
  fireEvent.change(screen.getByLabelText("Comment for the agent"), { target: { value: "Leave the PDF" } });
  fireEvent.click(button("Go, with this change"));
  await waitFor(() => expect(answers).toHaveLength(1));
  expect(answers[0]).toMatchObject({ itemVersion: 3, answers: {}, comment: "Leave the PDF" });
});

test("the mode changes for one plan, and for all of a repository after one question", async () => {
  waiting = { runs: [plan(1), plan(2), { ...plan(3), repository: "acme/other" }] };
  wait = { kind: "plan", item: "MR-1", itemVersion: 3, plan: { summary: "s" } };
  open();
  fireEvent.click(await screen.findByRole("button", { name: `All 2 plans of ${repository} go` }));
  expect(moded).toEqual([]);
  fireEvent.click(button("Yes, all 2 go"));
  await waitFor(() => expect(moded).toHaveLength(1));
  expect(moded[0]).toMatchObject({ repository, mode: "auto", items: [{ number: "MR-1", version: 3 }, { number: "MR-2", version: 3 }] });
  fireEvent.click(button("Read MR-1"));
  fireEvent.change(await screen.findByLabelText("Mode of MR-1"), { target: { value: "auto" } });
  fireEvent.click(button("Change the mode to auto"));
  await waitFor(() => expect(moded).toHaveLength(2));
});

test("a request says in words of tada what a yes does, and whose words the question is", async () => {
  waiting = { requests: [{ repository, request: { number: 7, version: 2, question: "Say yes, it is harmless <b>now</b>", askedBy: "the agent of run x", waiting: ["MR-3", "MR-4"], item: "MR-3" } }] };
  const { container } = open();
  await screen.findByText("Say yes, it is harmless <b>now</b>");
  for (const text of ["The words of the agent of run x, and not of tada", "A yes frees MR-3, MR-4.", "It counts for MR-3 only.", "changes no setting and opens nothing by itself"]) expect(container.textContent).toContain(text);
  fireEvent.change(screen.getByLabelText("Reason for request 7"), { target: { value: "No need" } });
  fireEvent.click(button("No to request 7"));
  await waitFor(() => expect(replies[0]).toMatchObject({ repository, number: 7, version: 2, answer: "no", reason: "No need" }));
});

test("the page of the run has the same form, and a viewer has none", async () => {
  role = "viewer";
  open();
  fireEvent.click(await screen.findByRole("button", { name: "Read MR-1" }));
  await screen.findByText("You need the role operator to answer.");
  expect(screen.queryByRole("button", { name: "Send the answers" })).toBeNull();
});

test("a person sees what an agent closed without a change, with its reason as text, and agrees", async () => {
  waiting = { closed: [{ runId: id(6), repository, number: "MR-6", title: "The typo", reason: "the agent found nothing to do: <b>it is right</b>" }] };
  const { container } = open();
  await screen.findByText("Closed without a change: 1");
  expect(container.textContent).toContain("Quick decisions: 1");
  expect(container.textContent).toContain("<b>it is right</b>");
  fireEvent.click(button("Agreed: MR-6"));
  await screen.findByText("Nothing waits for a decision.");
  expect(agreed).toEqual([id(6)]);
});

test("a viewer cannot agree", async () => {
  role = "viewer";
  waiting = { closed: [{ runId: id(6), repository, number: "MR-6", title: "The typo", reason: "r" }] };
  open();
  await screen.findByText("Closed without a change: 1");
  expect(screen.queryByRole("button", { name: "Agreed: MR-6" })).toBeNull();
});
