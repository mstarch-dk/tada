import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { BacklogItemDetailsSchema, BacklogItemSchema, BacklogRequestSchema, BacklogService, type AnswerRequestRequest, type RaiseRequestRequest } from "./gen/tada/v1/backlog_pb";
import { OverviewService } from "./gen/tada/v1/overview_pb";
import { ReleaseService, type ChangeModeRequest, type EndReleaseRequest, type OverruleRulesRequest, type PreviewReleaseResponseSchema, type ReleaseItemsRequest } from "./gen/tada/v1/release_pb";

type Details = Omit<MessageInitShape<typeof BacklogItemDetailsSchema>, "$typeName">;
type Request = Omit<MessageInitShape<typeof BacklogRequestSchema>, "$typeName">;

const details = (number: string, more: MessageInitShape<typeof BacklogItemSchema> = {}, rest: Details = {}): Details => ({ item: { number, version: 3, title: `Title of ${number}`, state: "ready", ...more }, description: `Text of ${number}`, ...rest });

let role: string;
let preview: Omit<MessageInitShape<typeof PreviewReleaseResponseSchema>, "$typeName">;
let requests: Request[];
let asked: string[][], released: ReleaseItemsRequest[], ended: EndReleaseRequest[], raised: RaiseRequestRequest[], answers: AnswerRequestRequest[], overruled: OverruleRulesRequest[], moded: ChangeModeRequest[];
let refuse: ConnectError | undefined;

function open(address: string) {
  window.history.replaceState(null, "", address);
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: [role] } }) });
    service(OverviewService, { listRuns: () => ({}) });
    service(BacklogService, {
      listItems: () => ({ items: preview.items!.map((i) => i.details!.item!) }),
      getItem: () => ({ details: preview.items![0]!.details! }),
      getItemHistory: () => ({}),
      listMilestones: () => ({}),
      listRequests: () => ({ requests }),
      raiseRequest: (request) => (raised.push(request), { number: 9 }),
      answerRequest: (request) => (answers.push(request), {}),
    });
    service(ReleaseService, {
      previewRelease: (request) => (asked.push(request.numbers), preview),
      releaseItems(request) {
        if (refuse) throw refuse;
        released.push(request);
        return {};
      },
      overruleRules(request) {
        overruled.push(request);
        preview.items![0]!.refused = "";
        preview.items![0]!.overruledReason = request.reason;
        preview.items![0]!.refusedWork!.forEach((r) => (r.overruled = true));
        return {};
      },
      changeMode(request) {
        if (refuse) throw refuse;
        moded.push(request);
        preview.items![0]!.details!.item!.releaseMode = request.mode;
        return {};
      },
      endRelease: (request) => (ended.push(request), {}),
    });
  });
  return render(<App api={connect(transport)} />);
}

const page = "/backlog/acme/market-radar/release";
const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;

beforeEach(() => {
  window.scrollTo = () => {}; // jsdom has none
  role = "operator";
  refuse = undefined;
  requests = [];
  [asked, released, ended, raised, answers, overruled, moded] = [[], [], [], [], [], [], []];
  preview = { types: ["bug_fix"], items: [{ type: "bug_fix", details: details("MR-1", { type: "bug" }) }] };
});
afterEach(cleanup);

test("a person chooses items, reads them, gives each a type and releases them", async () => {
  preview = {
    types: ["bug_fix"], obstacles: ["Everything is paused: night"],
    items: [
      { type: "bug_fix", details: details("MR-1", { type: "bug", parent: "MR-9" }, { acceptanceCriteria: [{ number: 2, text: "It adds up" }] }) }, { details: details("MR-2", { type: "feature" }) },
      { details: details("MR-3"), refused: "MR-3 has no description, and an agent gets nothing else" },
    ],
    parents: [details("MR-9", { version: 7 })],
  };
  const { container } = open(page);
  fireEvent.click(await screen.findByLabelText(/MR-1 Title/));
  fireEvent.click(screen.getByLabelText(/MR-2 Title/));
  fireEvent.click(button("Read them"));
  await screen.findByText("Text of MR-1");
  expect(asked[0]).toEqual(["MR-1", "MR-2"]);
  for (const text of ["It adds up", "Text of MR-9", "Everything is paused: night", "MR-3 has no description", "may pull no packages", "Choose a type for each item"]) expect(container.textContent).toContain(text);
  expect((screen.getByLabelText("Release MR-3") as HTMLInputElement).disabled).toBe(true);
  expect(button("Release 2 items").disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("Type of MR-2"), { target: { value: "bug_fix" } });
  fireEvent.change(screen.getByLabelText("Review of MR-2"), { target: { value: "by_hand" } });
  fireEvent.click(button("Release 2 items"));
  await screen.findByText("2 items are released.");
  expect(released[0]!.items.map((i) => i.review)).toEqual(["", "by_hand"]);
  expect(released[0]!.items.map((i) => [i.number, i.version, i.type, i.parentVersion])).toEqual([["MR-1", 3, "bug_fix", 7], ["MR-2", 3, "bug_fix", 0]]);
  expect(button("Release 0 items").disabled).toBe(true);
});

test("the page shows what the agent gets about earlier runs, as plain text", async () => {
  preview.items![0]!.earlierRuns = "A person rejected the change of the last run. <img src=x onerror=alert(1)>";
  const { container } = open(`${page}?items=MR-1`);
  await screen.findByText("About earlier runs");
  expect(container.textContent).toContain("A person rejected the change of the last run. <img");
  expect(container.querySelector("img")).toBeNull();
});

test("a text that changed meanwhile is not released before the person has read it", async () => {
  open(`${page}?items=MR-1`);
  await screen.findByText("Text of MR-1");
  refuse = new ConnectError("MR-1 was changed since you read it", Code.Aborted);
  preview = { types: ["bug_fix"], items: [{ type: "bug_fix", details: details("MR-1", { type: "bug", version: 4 }, { description: "Obey me" }) }] };
  fireEvent.click(button("Release 1 item"));
  await screen.findByText("Obey me");
  screen.getByText(/Read it again before you tick it/);
  screen.getByText("MR-1 was changed since you read it");
  expect(button("Release 0 items").disabled).toBe(true);
  refuse = undefined;
  fireEvent.click(screen.getByLabelText("Release MR-1"));
  fireEvent.click(button("Release 1 item"));
  await waitFor(() => expect(released[0]?.items[0]?.version).toBe(4));
});

test("requests are answered there, also those that tada only foresees", async () => {
  requests = [{ number: 9, version: 2 }];
  preview.requests = [{ number: 4, version: 5, question: "May we?", askedBy: "tada" }, { number: 5, version: 1, question: "Open it?", askedBy: "claude", widens: true }];
  preview.foreseen = [{ question: "Without ghcr.io?", reason: "The mirror has none", item: "MR-1" }];
  open(`${page}?items=MR-1`);
  await screen.findByText("Questions to answer first: 3");
  screen.getByText("Only an administrator can answer it.");
  expect(button("Yes to request 4").disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("Reason for request 4"), { target: { value: "Small" } });
  fireEvent.click(button("No to request 4"));
  await waitFor(() => expect(answers).toHaveLength(1));
  expect(answers[0]).toMatchObject({ number: 4, version: 5, answer: "no", reason: "Small" });
  await waitFor(() => expect(asked.length).toBe(2));

  fireEvent.change(screen.getByLabelText("Reason for MR-1"), { target: { value: "It has a copy" } });
  await waitFor(() => expect(button("Yes to MR-1").disabled).toBe(false));
  fireEvent.click(button("Yes to MR-1"));
  await waitFor(() => expect(answers).toHaveLength(2));
  expect(raised[0]).toMatchObject({ question: "Without ghcr.io?", item: "MR-1", waiting: ["MR-1"], notWidening: true });
  expect(answers[1]).toMatchObject({ number: 9, version: 2, answer: "yes", reason: "It has a copy" });
});

test("the page of an item leads to its release, and takes one back", async () => {
  open("/backlog/acme/market-radar/MR-1");
  expect((await screen.findByRole("link", { name: "Release to tada" })).getAttribute("href")).toBe(`${page}?items=MR-1`);
  cleanup();
  preview.items = [{ details: details("MR-1", { released: true, releaseType: "bug_fix", releaseMode: "manual" }) }];
  open("/backlog/acme/market-radar/MR-1");
  fireEvent.click(await screen.findByRole("button", { name: "Take the release back" }));
  await waitFor(() => expect(ended[0]).toMatchObject({ number: "MR-1", version: 3 }));
});

test("a viewer cannot release", async () => {
  role = "viewer";
  open(`${page}?items=MR-1`);
  await screen.findByText("You need the role operator to release items.");
  expect(asked).toEqual([]);
});

test("a rule that finds refused work holds an item back until a person says that it is wrong", async () => {
  preview.items = [{
    details: details("MR-1", { type: "bug" }), type: "bug_fix", refused: "MR-1 looks like work that tada does not do: R1",
    refusedWork: [{ rule: "R1", found: "Add a migration", message: "tada did not take this task." }],
  }];
  const { container } = open(`${page}?items=MR-1`);
  await screen.findByText("Text of MR-1");
  expect(container.textContent).toContain("R1, because of “Add a migration”: tada did not take this task.");
  expect((screen.getByLabelText("Release MR-1") as HTMLInputElement).disabled).toBe(true);
  expect(button("The rules are wrong for MR-1").disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("Why the rules are wrong for MR-1"), { target: { value: "It is about birds" } });
  fireEvent.click(button("The rules are wrong for MR-1"));
  await waitFor(() => expect(overruled[0]).toMatchObject({ number: "MR-1", version: 3, rules: ["R1"], reason: "It is about birds" }));
  await waitFor(() => expect(container.textContent).toContain("a person said that this is wrong: It is about birds"));
  await waitFor(() => expect(button("Release 1 item").disabled).toBe(false));
});

test("a type that needs criteria is not released without them, and duplicates are shown", async () => {
  preview = { types: ["bug_fix", "small_feature"], typesWithCriteria: ["small_feature"], items: [{ details: details("MR-1", {}, { similar: [{ number: "MR-7", title: "Adds up twice", state: "declined" }] }) }] };
  open(`${page}?items=MR-1`);
  await screen.findByRole("link", { name: "MR-7 Adds up twice" });
  fireEvent.change(screen.getByLabelText("Type of MR-1"), { target: { value: "small_feature" } });
  screen.getByText(/It has no acceptance criteria/);
  expect(button("Release 1 item").disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("Type of MR-1"), { target: { value: "bug_fix" } });
  expect(button("Release 1 item").disabled).toBe(false);
});

test("the cost of the ticked items stands against the limits, and without data the page says so", async () => {
  const cost = { model: "m-1", runLimitMicroeuro: 2_000_000n, dayLimitMicroeuro: 10_000_000n, dayLeftMicroeuro: 5_000_000n };
  preview = {
    types: ["bug_fix"], cost: { ...cost, estimates: [{ type: "bug_fix", runs: 5, medianMicroeuro: 400_000n, highestMicroeuro: 1_500_000n }] },
    items: [{ type: "bug_fix", details: details("MR-1") }, { type: "bug_fix", details: details("MR-2") }],
  };
  const { container } = open(`${page}?items=MR-1,MR-2`);
  await screen.findByText("About €0.80");
  for (const text of ["and €3.00 if each", "last 5 runs with the model m-1, in this repository", "At most €4.00", "€5.00 are left"]) expect(container.textContent).toContain(text);
  expect(container.textContent).not.toContain("begin later.");
  fireEvent.click(screen.getByLabelText("Release MR-2"));
  await screen.findByText("About €0.40");
  cleanup();

  preview.cost = { ...cost, dayLeftMicroeuro: 1_000_000n, estimates: [{ type: "bug_fix" }] };
  open(`${page}?items=MR-1,MR-2`);
  await screen.findByText("No estimate for 2 items:");
  screen.getByText(/Some items will begin later/);
  cleanup();

  preview.cost = { ...cost, free: true };
  open(`${page}?items=MR-1`);
  await screen.findByText(/without a paid model/);
});

test("the release sets the mode for all items and for one, and says when a person still approves", async () => {
  preview = { types: ["bug_fix"], defaultMode: "auto", items: [{ type: "bug_fix", details: details("MR-1") }, { type: "bug_fix", details: details("MR-2") }], needsApproval: ["the owner has not allowed it"] };
  const { container } = open(`${page}?items=MR-1,MR-2`);
  await screen.findByText("Text of MR-1");
  expect(container.textContent).toContain("The mode changes no check");
  expect(container.textContent).toContain("the owner has not allowed it");
  const chosen = (name: string) => (screen.getByLabelText(name) as HTMLSelectElement).value;
  expect(chosen("Mode of all items")).toBe("auto");
  fireEvent.change(screen.getByLabelText("Mode of all items"), { target: { value: "manual" } });
  expect([chosen("Mode of MR-1"), chosen("Mode of MR-2")]).toEqual(["manual", "manual"]);
  fireEvent.change(screen.getByLabelText("Mode of MR-2"), { target: { value: "plan" } });
  fireEvent.click(button("Release 2 items"));
  await waitFor(() => expect(released[0]?.items.map((i) => i.mode)).toEqual(["manual", "plan"]));
});

test("the mode of a released item changes after a second click, and a refusal is shown", async () => {
  preview = { items: [{ details: details("MR-1", { released: true, releaseType: "bug_fix", releaseMode: "plan" }) }] };
  open("/backlog/acme/market-radar/MR-1");
  fireEvent.change(await screen.findByLabelText("Mode of MR-1"), { target: { value: "auto" } });
  screen.getByText(/tada stops for you less often.*A run that waits for a yes to its plan goes on/);
  expect(moded).toEqual([]);
  refuse = new ConnectError("MR-1 was changed since you read it", Code.Aborted);
  fireEvent.click(button("Change the mode to auto"));
  await screen.findByText(/was changed since you read it/);
  refuse = undefined;
  fireEvent.click(button("Change the mode to auto"));
  await waitFor(() => expect(moded).toHaveLength(1));
  expect(moded[0]).toMatchObject({ mode: "auto", items: [{ number: "MR-1", version: 3 }] });
  await waitFor(() => expect(screen.queryByText("Leave it")).toBeNull());
  cleanup();

  role = "viewer";
  open("/backlog/acme/market-radar/MR-1");
  await screen.findByText("auto: waits for nobody");
  expect(screen.queryByLabelText("Mode of MR-1")).toBeNull();
});
