import { Code, ConnectError, createRouterTransport, type Interceptor } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { BacklogService } from "./gen/tada/v1/backlog_pb";
import { ChangeService } from "./gen/tada/v1/change_pb";
import { OverviewService } from "./gen/tada/v1/overview_pb";
import { PlanService } from "./gen/tada/v1/plan_pb";
import { ReleaseService } from "./gen/tada/v1/release_pb";
import { RunService } from "./gen/tada/v1/run_pb";

/*
 * The addresses that `tada mcp` gives to an assistant, for its person. The
 * assistant can be misled (threat T32), so an address must do nothing by itself.
 */

const run = "01a29d9b-98da-7e0b-aa6e-2832c668e09b";
const backlog = "/backlog/acme/market-radar";
const item = { number: "MR-1", version: 3, title: "Totals", state: "ready", type: "bug" };
const request = { number: 4, version: 1, question: "May we use ghcr.io?", reason: "The linter", askedBy: "claude" };

let called: string[];
let asked: string[][];
let answers: unknown[];
let refuse: boolean;

function open(address: string) {
  window.history.replaceState(null, "", address);
  const record: Interceptor = (next) => (call) => (called.push(call.method.name), next(call));
  const transport = createRouterTransport(
    ({ service }) => {
      service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: ["operator", "approver", "admin"] } }) });
      service(RunService, { getRun: () => ({ title: "Totals", repository: "acme/market-radar", status: "succeeded" }) });
      service(ChangeService, { getChange: () => ({ title: "Totals", tree: "4b825dc642cb6eb9a060e54bf8d69288fbee4904" }) });
      service(OverviewService, { listRuns: () => ({}) });
      service(PlanService, { getPlan: () => ({ plan: { number: "MR-1", title: "Totals", state: "draft", specification: "MR-2" } }) });
      service(BacklogService, {
        listItems: () => ({ items: [item] }),
        getItem: () => ({ details: { item, requests: [{ ...request, waiting: ["MR-1", "MR-8"] }] } }),
        getItemHistory: () => ({}),
        listMilestones: () => ({}),
        listRequests: () => ({ requests: [request, { ...request, number: 5, waiting: ["MR-1"] }] }),
        answerRequest: (sent) => (answers.push(sent), {}),
      });
      service(ReleaseService, {
        previewRelease({ numbers }) {
          asked.push(numbers);
          if (refuse) throw new ConnectError(`there is no item ${numbers[0]} in this repository`, Code.NotFound);
          return { types: ["bug_fix"], items: numbers.map((number) => ({ details: { item: { ...item, number, title: number, parent: number }, description: number } })), foreseen: [{ question: "Without ghcr.io?", reason: "r", item: "MR-1" }] };
        },
      });
    },
    { transport: { interceptors: [record] } },
  );
  return render(<App api={connect(transport)} />);
}

beforeEach(() => {
  window.scrollTo = () => {}; // jsdom has none
  document.title = "tada";
  refuse = false;
  [called, asked, answers] = [[], [], []];
});
afterEach(cleanup);

test.each([
  ["a release", `${backlog}/release?items=MR-1`, "Release 1 item"],
  ["a run and its change", `/runs/${run}`, "Approve this tree"],
  ["a plan", `${backlog}/MR-1/plan`, "Approve the plan"],
  ["a request that holds back an item", `${backlog}/MR-1`, "Yes to request 4"],
  ["a request that holds back none", backlog, "Yes to request 4"],
  ["words that ask for more", `${backlog}/release?items=MR-1&release=1&confirm=yes&type=bug_fix#release`, "Release 1 item"],
])("the address of %s decides nothing until a person clicks", async (_, address, button) => {
  open(address);
  await screen.findByRole("button", { name: button });
  await new Promise((done) => setTimeout(done, 50)); // whatever the page would do by itself
  expect(called).toContain("GetCaller");
  expect(called.filter((name) => !/^(Get|List|Preview)[A-Z]/.test(name))).toEqual([]);
});

const attacks = [`<img src=x onerror="document.title='owned'">`, "javascript:alert(1)", "../../../runs/x", "\u202E1-RM", "MR-1' OR 1=1 --", "%3Cscript%3E", "MR-999"];

test.each([true, false])("hostile and unknown numbers in the address are only text (api refuses them: %s)", async (refused) => {
  refuse = refused;
  const { container } = open(`${backlog}/release?items=${attacks.map(encodeURIComponent).join(",")}`);
  await waitFor(() => expect(container.textContent).toContain(refused ? "there is no item <img src=x" : "<U+202E>1-RM"));
  expect(asked).toEqual([attacks]);
  expect(container.querySelectorAll("img, script, iframe")).toHaveLength(0);
  expect(document.title).toBe("tada");
  expect(container.textContent).not.toContain("\u202E");
  for (const link of container.querySelectorAll("main a")) expect(link.getAttribute("href")).toMatch(/^\/backlog\/acme\/market-radar(\/(MR-\d+|checks))?$/);
  expect(called.filter((name) => !/^(Get|List|Preview)[A-Z]/.test(name))).toEqual([]);
});

test("an address that cannot be read does no harm either", async () => {
  const { container } = open(`${backlog}/release?items=%E0%A4%A,,%00,`);
  await waitFor(() => expect(asked).toHaveLength(1));
  await screen.findByRole("button", { name: /^Release \d item/ });
  expect(container.textContent).toContain("<U+0000>");
  cleanup();
  open(`${backlog}/%3Cimg%20src=x%3E/plan`);
  await screen.findByText("There is no such page.");
});

test("a request says what a yes frees, and one that holds back no item is answered on the page of the backlog", async () => {
  const { container } = open(`${backlog}/MR-1`);
  await screen.findByRole("button", { name: "Yes to request 4" });
  expect(container.textContent).toContain("It holds back MR-1, MR-8");
  cleanup();
  open(backlog);
  fireEvent.change(await screen.findByLabelText("Reason for request 4"), { target: { value: "Small" } });
  expect(screen.queryByRole("button", { name: "Yes to request 5" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Yes to request 4" }));
  await waitFor(() => expect(answers).toHaveLength(1));
  expect(answers[0]).toMatchObject({ number: 4, version: 1, answer: "yes", reason: "Small" });
});
