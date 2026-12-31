import { Code, ConnectError, createRouterTransport, type Interceptor } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { BacklogService, type CreateItemRequest, type EditItemsRequest } from "./gen/tada/v1/backlog_pb";
import { OverviewService } from "./gen/tada/v1/overview_pb";
import { PlanningService, type ProposeCriteriaRequest, type TiePlanningToItemRequest } from "./gen/tada/v1/planning_pb";

const item = { number: "S-1", version: 3, title: "Export", state: "ready", acceptanceCriteriaCount: 1 };
const id = "01a29d9b-98da-7e0b-aa6e-2832c668e09b";

let called: string[];
let asked: ProposeCriteriaRequest[];
let created: CreateItemRequest[];
let edited: EditItemsRequest[];
let tied: TiePlanningToItemRequest[];
let looks: number;
let obstacle: string;
let refuse: boolean;
let answer: object;

function open(address: string) {
  window.history.replaceState(null, "", address);
  const record: Interceptor = (next) => (call) => (called.push(call.method.name), next(call));
  const transport = createRouterTransport(
    ({ service }) => {
      service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: ["operator"] } }) });
      service(OverviewService, { listRuns: () => ({}) });
      service(BacklogService, {
        listItems: () => ({ items: [item] }),
        getItem: () => ({ details: { item, acceptanceCriteria: [{ number: 1, text: "It has a header" }], work: { costMicroeuro: 5000n, planningCostMicroeuro: 12_300n } } }),
        getItemHistory: () => ({}),
        listMilestones: () => ({}),
        listRequests: () => ({}),
        createItem: (sent) => (created.push(sent), { item: { ...item, number: "S-2" } }),
        editItems(sent) {
          edited.push(sent);
          if (refuse) throw new ConnectError("Somebody was faster", Code.Aborted);
          return {};
        },
      });
      service(PlanningService, {
        getCriteriaOffer: () => ({ obstacle, model: "claude-x", highestCostMicroeuro: 200_000n, spentMicroeuro: 50_000n, limitMicroeuro: 1_000_000n }),
        proposeCriteria: (sent) => (asked.push(sent), { id }),
        getCriteriaProposals: () => (++looks < 2 ? {} : { done: true, costMicroeuro: 1200n, ...answer }),
        tiePlanningToItem: (sent) => (tied.push(sent), {}),
      });
    },
    { transport: { interceptors: [record] } },
  );
  return render(<App api={connect(transport)} />);
}

beforeEach(() => {
  window.scrollTo = () => {}; // jsdom has none
  document.title = "tada";
  [called, asked, created, edited, tied] = [[], [], [], [], []];
  [looks, obstacle, refuse] = [0, "", false];
  answer = { proposals: [{ criterion: "One line for each invoice.", check: "Count them" }, { criterion: "An empty month works", check: "Export one" }], questions: ["Which format?"] };
});
afterEach(cleanup);

// The first page of a file takes more than the usual second on a busy machine.
const button = (name: string | RegExp) => screen.findByRole("button", { name }, { timeout: 4000 });
const field = (name: string | RegExp) => screen.getByLabelText<HTMLTextAreaElement>(name);
const ask = async () => {
  fireEvent.click(await button("Propose criteria, for at most 0.2000 EUR"));
  await screen.findByText(/This question cost 0\.0012 EUR/, {}, { timeout: 4000 });
};

test("the form of a new item asks after a click, and adds only what the person takes over", async () => {
  open("/backlog/acme/shop/new?parent=S-1");
  await button(/^Propose criteria/);
  fireEvent.change(field(/^Title/), { target: { value: "Export" } });
  fireEvent.change(field(/^Description/), { target: { value: "One file a month" } });
  fireEvent.change(field(/^Acceptance criteria/), { target: { value: "My own" } });
  await new Promise((done) => setTimeout(done, 50)); // whatever the page would do by itself
  expect(called.filter((name) => !/^(Get|List)[A-Z]/.test(name))).toEqual([]);
  await ask();
  expect(asked).toMatchObject([{ repository: "acme/shop", number: "", title: "Export", description: "One file a month", parent: "S-1", criteria: ["My own"] }]);
  screen.getByText("Which format?");
  expect(field(/^Acceptance criteria/).value).toBe("My own");

  expect(field("Proposal 1").value).toBe("One line for each invoice. Check: Count them");
  fireEvent.change(field("Proposal 1"), { target: { value: "One line for each\npaid invoice" } });
  fireEvent.click(await button("Take over proposal 1"));
  await waitFor(() => expect(field(/^Acceptance criteria/).value).toBe("My own\nOne line for each paid invoice"));
  fireEvent.click(await button("Drop proposal 1"));
  expect(screen.queryByLabelText("Proposal 1")).toBeNull();
  expect(created).toEqual([]);

  fireEvent.click(await button("Create"));
  await waitFor(() => expect(tied).toMatchObject([{ repository: "acme/shop", number: "S-2", ids: [id] }]));
  expect(created[0]!.change!.acceptanceCriteria).toMatchObject({ add: ["My own", "One line for each paid invoice"], replace: false });
});

test("the page of an item adds one criterion, and keeps the proposal when that is refused", async () => {
  open("/backlog/acme/shop/S-1");
  await screen.findByText("0.0123 EUR");
  await ask();
  expect(asked).toMatchObject([{ number: "S-1", title: "" }]);
  expect(edited).toEqual([]);
  refuse = true;
  fireEvent.click(await button("Take over proposal 1"));
  await screen.findByText(/Somebody was faster/);
  expect(screen.getAllByLabelText(/^Proposal \d/)).toHaveLength(2);
  refuse = false;
  await waitFor(() => expect(screen.getByRole<HTMLButtonElement>("button", { name: "Take over proposal 1" }).disabled).toBe(false));
  fireEvent.click(await button("Take over proposal 1"));
  await waitFor(() => expect(screen.getAllByLabelText(/^Proposal \d/)).toHaveLength(1));
  expect(edited).toHaveLength(2);
  expect(edited[1]!.change!.acceptanceCriteria).toMatchObject({ add: ["One line for each invoice. Check: Count them"], remove: [], replace: false, set: [] });
});

test("a hostile answer is only text", async () => {
  const attack = `<img src=x onerror="document.title='owned'">`;
  answer = { proposals: [{ criterion: `${attack}\u202e`, check: attack }], questions: [`${attack} javascript:alert(1)`] };
  const { container } = open("/backlog/acme/shop/S-1");
  await ask();
  expect(field("Proposal 1").value).toBe(`${attack}<U+202E>. Check: ${attack}`);
  screen.getByText(`${attack} javascript:alert(1)`);
  expect(container.querySelectorAll("img, script, iframe, a[href^='javascript']")).toHaveLength(0);
  expect(document.title).not.toContain("owned");
  expect(edited).toEqual([]);
});

test("the page says why there are no proposals", async () => {
  obstacle = "no model is set for the role criteria";
  open("/backlog/acme/shop/S-1");
  await screen.findByText(new RegExp(obstacle));
  expect(screen.queryByRole("button", { name: /^Propose criteria/ })).toBeNull();
  cleanup();
  obstacle = "";
  answer = { problem: "the budget for planning is used up" };
  open("/backlog/acme/shop/S-1");
  await ask();
  screen.getByText(/No proposals: the budget for planning is used up\./);
});
