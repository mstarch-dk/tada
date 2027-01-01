import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { TimestampSchema, ValueSchema } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import {
  BacklogItemDetailsSchema, BacklogItemSchema, BacklogRequestSchema, BacklogService, HistoryEntrySchema, MilestoneSchema, type CreateItemRequest, type EditItemsRequest, type ListItemsRequest, type TakeItemRequest,
} from "./gen/tada/v1/backlog_pb";
import { OverviewService } from "./gen/tada/v1/overview_pb";

type Item = MessageInitShape<typeof BacklogItemSchema>;
type Details = Omit<MessageInitShape<typeof BacklogItemDetailsSchema>, "$typeName">;

const run = "01a29d9b-98da-7e0b-aa6e-2832c668e09b";
const item = (number: string, more: Item = {}): Item => ({ id: `id ${number}`, number, version: 3, title: `Title of ${number}`, state: "ready", ready: true, ...more });
const change = (field: string, changedBy: string, after = "x") => create(HistoryEntrySchema, { field, changedBy, after: create(ValueSchema, { kind: { case: "stringValue", value: after } }) });

let edits: EditItemsRequest[];
let created: CreateItemRequest[];
let taken: TakeItemRequest[];
let listed: ListItemsRequest[];
let server: { role: string; items: Item[]; details: Details; history: ReturnType<typeof change>[]; requests: MessageInitShape<typeof BacklogRequestSchema>[]; milestones: MessageInitShape<typeof MilestoneSchema>[]; undecided: string[]; refuse?: ConnectError; refuseNew?: ConnectError; refuseList?: ConnectError; slow?: Promise<void> };

/** What `server` says, for the page at the address where the browser is. */
function show() {
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: [server.role] } }) });
    service(OverviewService, { listRuns: () => ({ runs: server.undecided.map((workItemId) => ({ id: run, workItemId })) }) });
    service(BacklogService, {
      listItems(request) {
        listed.push(request);
        if (server.refuseList) throw server.refuseList;
        return { items: server.items };
      },
      listRequests: () => ({ requests: server.requests }),
      listMilestones: () => ({ milestones: server.milestones }),
      getItem: () => ({ details: server.details }),
      getItemHistory: () => ({ entries: server.history }),
      editItems(request) {
        if (server.refuse) throw server.refuse;
        edits.push(request);
        return {};
      },
      async createItem(request) {
        await server.slow;
        if (server.refuseNew) throw server.refuseNew;
        created.push(request);
        return { item: item(`MR-${8 + created.length}`) };
      },
      takeItem(request) {
        taken.push(request);
        return {};
      },
    });
  });
  return render(<App api={connect(transport)} />);
}

function open(address: string, change: Partial<typeof server> = {}) {
  Object.assign(server, change);
  window.history.replaceState(null, "", address);
  return show();
}

const backlog = "/backlog/acme/market-radar";

/** A field with suggestions. Its name is that of its label. */
const box = (name: string) => screen.getByRole<HTMLInputElement>("combobox", { name });
const type = (name: string, value: string) => {
  fireEvent.focus(box(name));
  fireEvent.change(box(name), { target: { value } });
};
const press = (name: string, ...keys: string[]) => keys.forEach((key) => fireEvent.keyDown(box(name), { key }));
const options = () => [...document.querySelectorAll<HTMLElement>("[role=option]")]; // not those of a select
const suggested = () => options().map((option) => option.textContent);
const marked = () => options().find((option) => option.getAttribute("aria-selected") === "true")!;
const chosenIn = (name: string) => [...(screen.queryByRole("list", { name })?.querySelectorAll("li > span") ?? [])].map((e) => e.textContent);

beforeEach(() => {
  window.scrollTo = () => {}; // jsdom has none
  edits = [];
  created = [];
  taken = [];
  listed = [];
  server = { role: "operator", items: [], details: { item: item("MR-1") }, history: [change("created", "mona")], requests: [], milestones: [], undecided: [] };
});
afterEach(cleanup);

test("the map shows epics, items and dependencies, what waits for a person, and what is blocked by what", async () => {
  const { container } = open(backlog, {
    items: [
      item("MR-1", { children: 4 }), item("MR-2", { parent: "MR-1", state: "in_progress", ready: false }), item("MR-3", { parent: "MR-1", blocked: true, ready: false, openBlockers: ["MR-2"], openRequests: [4] }),
      item("MR-4", { parent: "MR-1", state: "needs_info", ready: false }), item("MR-5", { parent: "MR-1", state: "done", ready: false }), item("MR-6"), item("MR-7", { state: "in_progress", ready: false }),
    ],
    requests: [{ number: 4, question: "May it use registry X?", waiting: ["MR-3"] }], undecided: ["id MR-7"],
  });
  await screen.findByText("Waits for a person: 3");
  expect([...container.querySelectorAll(".counts > div")].map((e) => e.textContent!.trim())).toEqual([" Done1", " In progress1", " Waits for a person2", " Can begin1", " Blocked1"].map((s) => s.trim()));
  for (const text of ["May it use registry X?", "nobody has answered. It holds back MR-3", "information is missing", "its change waits for a decision", "In progress. Holds back 1: MR-3", "1 of 4 done", "waits for MR-2, request 4"]) {
    expect(container.textContent).toContain(text);
  }
  const card = (number: string) => [...container.querySelectorAll(".card")].find((c) => c.querySelector("strong")!.textContent === number)!;
  expect(card("MR-3").className).toContain("blocked");
  expect(container.querySelectorAll(".arrow")).toHaveLength(1);
  // What belongs together is shown when somebody points at it.
  fireEvent.focus(card("MR-2").querySelector("a")!);
  expect(card("MR-4").className).toContain("faded");
  expect(card("MR-3").className).not.toContain("faded");
  // Finished ones only when asked for.
  expect(card("MR-5")).toBeUndefined();
  fireEvent.click(screen.getByLabelText("Show finished items"));
  await waitFor(() => expect(card("MR-5")).toBeDefined());
  // Answering and releasing are not here (TASK-29.6).
  expect([...container.querySelectorAll("button")].map((b) => b.textContent)).toEqual(["Log out", "Refresh"]);
});

test("the page of an item shows its fields, history, runs, pull requests and cost", async () => {
  const { container } = open(`${backlog}/MR-1`, {
    details: {
      item: item("MR-1", { type: "bug", priority: "high", labels: ["money"], dueDate: "2026-12-31", takenBy: "claude, the assistant of mona", milestone: "m-1", rank: 5 }), description: "Why", plan: "First this", notes: "Seen",
      finalSummary: "It works", acceptanceCriteria: [{ number: 2, text: "It adds up", met: true }], definitionOfDone: [{ number: 1, text: "Documented" }], links: [{ kind: "blocked_by", number: "MR-2", title: "Before", state: "done" }],
      requests: [{ number: 4, question: "May we?", askedBy: "mona", answer: "no", answeredBy: "ada", answerReason: "too risky" }], questions: [{ number: 1, text: "Which one?", askedBy: "mona", answer: "The first", answeredBy: "ada" }],
      comments: [{ number: 1, text: "Looks good", author: "ada" }], references: ["docs/a.md"], documentation: ["docs/b.md"], decisions: ["ADR-0038"], changedFiles: ["a.go"], sourceUrl: "https://example.org/1",
      closingNotes: [{ runId: run, done: "Rounds once", decided: "Late, for the cents", notChecked: "Other <b>currencies</b>", approvedBy: "ada" }],
      similar: [{ number: "MR-7", title: "Adds up twice", state: "declined" }],
      work: {
        runs: [{ id: run, status: "failed", endReason: "the tests failed", startedBy: "mona", costMicroeuro: 1_500_000n }], costMicroeuro: 1_500_000n,
        pullRequests: [{ number: 7, status: "merged", author: "octo-dev", completes: true }, { number: 8, status: "open", runId: run }],
      },
    },
    milestones: [{ key: "m-1", title: "Phase 1" }], history: [change("created", "mona"), change("acceptance.2", "claude, the assistant of ada", "met")],
  });
  await screen.findByText("Why");
  for (const text of [
    "bug", "high", "money", "2026-12-31", "claude, the assistant of mona", "Phase 1", "First this", "Seen", "It works", "It adds up", "Documented", "MR-2 Before", "May we?", "too risky", "Which one?", "The first", "Looks good",
    "docs/a.md", "docs/b.md", "ADR-0038", "a.go", "https://example.org/1", "1.5000 EUR", "the tests failed", "octo-dev, completes the item", "by tada", "acceptance criterion 2", "History: 2 changes",
  ]) {
    expect(container.textContent).toContain(text);
  }
  for (const gone of ["Release", "Answer the request"]) expect(screen.queryByText(gone)).toBeNull();
});

test("each change names the version on the page, and only what was changed", async () => {
  open(`${backlog}/MR-1`, { details: { item: item("MR-1", { labels: ["a", "b"], priority: "low" }), acceptanceCriteria: [{ number: 5, text: "It adds up" }], links: [{ kind: "related", number: "MR-3", title: "x", state: "ready" }] } });
  const next = async (count: number) => {
    await waitFor(() => expect(edits).toHaveLength(count));
    expect(edits.at(-1)).toMatchObject({ repository: "acme/market-radar", items: [{ number: "MR-1", version: 3 }] });
    await waitFor(() => expect(screen.getByText<HTMLButtonElement>("Refresh").disabled).toBe(false));
    return JSON.parse(JSON.stringify(edits.at(-1)!.change, (key, value) => (key === "$typeName" ? undefined : value)));
  };
  fireEvent.click(await screen.findByLabelText(/It adds up/));
  expect((await next(1)).acceptanceCriteria.check).toEqual([5]);
  fireEvent.click(screen.getAllByText("Edit")[0]!);
  fireEvent.change(screen.getByLabelText("Priority"), { target: { value: "high" } });
  fireEvent.click(screen.getByLabelText("Remove a from Labels"));
  type("Labels", "c, with a comma");
  fireEvent.click(screen.getByLabelText(/^Public/));
  fireEvent.click(screen.getByText("Save"));
  const facts = await next(2);
  expect(facts).toMatchObject({ priority: "high", public: true, labels: { add: ["c, with a comma"], remove: ["a"] } });
  for (const name of ["type", "milestone", "rank", "forPerson", "assignees"]) expect(facts).not.toHaveProperty(name);
  type("Item", "mr-2");
  fireEvent.click(screen.getByLabelText("Add the link"));
  expect((await next(3)).blockedBy.add).toEqual(["MR-2"]);
  fireEvent.click(screen.getByLabelText("Remove the link to MR-3"));
  expect((await next(4)).related.remove).toEqual(["MR-3"]);
  fireEvent.click(screen.getByText("Decline it"));
  fireEvent.change(screen.getByLabelText(/^Reason/), { target: { value: "too expensive" } });
  fireEvent.click(screen.getByText("Change the state"));
  expect(await next(5)).toMatchObject({ state: "declined", declineReason: "too expensive" });
  fireEvent.click(screen.getByText("Take it"));
  await waitFor(() => expect(taken).toHaveLength(1));
  expect(taken[0]).toMatchObject({ number: "MR-1", version: 3, takeOver: false });
});

test("completing with open criteria, or what somebody else has, needs a second look", async () => {
  open(`${backlog}/MR-1`, { details: { item: item("MR-1", { acceptanceCriteriaCount: 2, acceptanceCriteriaMet: 1, takenBy: "claude, the assistant of mona", state: "in_progress" }) } });
  fireEvent.click(await screen.findByText("Complete it"));
  const button = screen.getByText<HTMLButtonElement>("Change the state");
  expect(button.disabled).toBe(true);
  expect(screen.getByText<HTMLButtonElement>("Cancel").disabled).toBe(false);
  fireEvent.click(screen.getByLabelText(/Taken by claude, the assistant of mona. 1 acceptance criterion is open./));
  fireEvent.click(button);
  await waitFor(() => expect(edits).toHaveLength(1));
  expect(edits[0]!.change).toMatchObject({ state: "done", force: true, takeOver: true });
});

test("a write that came too late says who was faster, and keeps the text", async () => {
  open(`${backlog}/MR-1`, { details: { item: item("MR-1"), notes: "old" } });
  fireEvent.click(await screen.findByLabelText("Edit: Notes"));
  const text = () => screen.getByLabelText<HTMLTextAreaElement>("Notes").value;
  fireEvent.change(screen.getByLabelText("Notes"), { target: { value: "my long note" } });
  server.refuse = new ConnectError("MR-1 was changed since you read it", Code.Aborted);
  server.history = [...server.history, change("notes", "claude, the assistant of mona"), change("priority", "claude, the assistant of mona"), change("title", "ada")];
  server.details = { item: item("MR-1", { version: 5 }), notes: "the note of ada" };
  fireEvent.click(screen.getByText("Save"));
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain("Somebody was faster, so nothing was saved.");
  expect(alert.textContent).toContain("Changed by claude, the assistant of mona: notes, priority");
  expect(alert.textContent).toContain("Changed by ada: title");
  expect(text()).toBe("my long note");
  // Nothing newer is loaded before the person wants it.
  expect(screen.queryByText("the note of ada")).toBeNull();
  fireEvent.click(screen.getByText("Show it as it is now"));
  await screen.findByText("the note of ada");
  screen.getByText("This was changed since you began to write.");
  expect(text()).toBe("my long note");
  server.refuse = undefined;
  fireEvent.click(screen.getByText("Save"));
  await waitFor(() => expect(edits).toHaveLength(1));
  expect(edits[0]!.items[0]!.version).toBe(5);

  // Another refusal shows its reason, and no advice about somebody else.
  server.refuse = new ConnectError("this would make a circle of parents", Code.InvalidArgument);
  await waitFor(() => expect(screen.getByText<HTMLButtonElement>("Refresh").disabled).toBe(false));
  fireEvent.click(screen.getByText("Decline it"));
  fireEvent.change(screen.getByLabelText(/^Reason/), { target: { value: "r" } });
  fireEvent.click(screen.getByText("Change the state"));
  expect((await screen.findByRole("alert")).textContent).toContain("this would make a circle of parents");
});

test("an item moves within its priority, and a move that came too late says so", async () => {
  open(`${backlog}?view=list`, { items: [item("MR-1", { priority: "high" }), item("MR-2", { rank: 10 }), item("MR-3", { rank: 20, version: 8 }), item("MR-4", { rank: 30 })] });
  expect((await screen.findByLabelText<HTMLButtonElement>("Move MR-2 up")).disabled).toBe(true);
  fireEvent.click(screen.getByLabelText("Move MR-3 down"));
  await waitFor(() => expect(edits).toHaveLength(1));
  expect(edits[0]).toMatchObject({ items: [{ number: "MR-3", version: 8 }], change: { rank: 1030 } });
  server.refuse = new ConnectError("MR-4 was changed since you read it", Code.Aborted);
  await waitFor(() => expect(screen.getByLabelText<HTMLButtonElement>("Move MR-4 up").disabled).toBe(false));
  fireEvent.click(screen.getByLabelText("Move MR-4 up"));
  expect((await screen.findByRole("alert")).textContent).toContain("The order was not changed as you wanted. MR-4 was changed since you read it");
  cleanup();
  open(`${backlog}?view=list&q=x`, { refuse: undefined });
  await screen.findByText(/Remove the filters to change the order/);
  expect(screen.queryByLabelText("Move MR-3 down")).toBeNull();
});

const inAddress = () => Object.fromEntries(new URLSearchParams(window.location.search));

test("the address has every filter, and a reload shows the same list", async () => {
  open(`${backlog}?view=list`, { items: [item("MR-1")], milestones: [{ key: "m-1", title: "Phase 1" }] });
  await screen.findByLabelText("Move MR-1 up");
  fireEvent.change(screen.getByLabelText("Assigned to"), { target: { value: " mona " } });
  fireEvent.change(screen.getByLabelText("Taken by"), { target: { value: "tada" } });
  fireEvent.change(screen.getByLabelText("Label"), { target: { value: "ui" } });
  // A choice takes along what was typed before.
  fireEvent.change(screen.getByLabelText("Type"), { target: { value: "bug" } });
  expect(inAddress()).toEqual({ view: "list", assignee: "mona", taken: "tada", label: "ui", type: "bug" });
  fireEvent.change(screen.getByLabelText("Priority"), { target: { value: "high" } });
  fireEvent.change(screen.getByLabelText("Can begin or blocked"), { target: { value: "blocked" } });
  fireEvent.change(screen.getByLabelText("State"), { target: { value: "in_progress" } });
  type("Milestone", "phase");
  press("Milestone", "Enter");
  fireEvent.change(screen.getByLabelText("Search"), { target: { value: "total" } });
  fireEvent.submit(screen.getByLabelText("Search"));
  const wanted = {
    search: "total", states: ["in_progress"], milestone: "m-1", labels: ["ui"], assignee: "mona", takenBy: "tada", types: ["bug"], priorities: ["high"], onlyReady: false, onlyBlocked: true, onlyMine: false,
  };
  await waitFor(() => expect(listed.at(-1)).toMatchObject(wanted));
  cleanup();
  listed = [];
  show();
  await waitFor(() => expect(listed.at(-1)).toMatchObject(wanted));
  expect(screen.getByLabelText<HTMLInputElement>("Taken by").value).toBe("tada");
  expect(screen.getByLabelText<HTMLSelectElement>("Can begin or blocked").value).toBe("blocked");
});

test("my work is one click away, also from the map, and says when there is none", async () => {
  open(backlog, { items: [item("MR-1", { assignees: ["mona", "@claude"], takenBy: "claude, the assistant of mona" })] });
  fireEvent.click(await screen.findByText("My work"));
  await screen.findByText(/taken by claude, the assistant of mona · assigned to mona, @claude/);
  expect(listed.at(-1)).toMatchObject({ onlyMine: true, assignee: "", takenBy: "" }); // the server knows who asks
  expect(screen.getByText("My work").getAttribute("aria-current")).toBe("page");
  expect(screen.getByText("List and order").getAttribute("aria-current")).toBeNull();
  expect(screen.queryByLabelText("Move MR-1 up")).toBeNull();
  cleanup();
  open(`${backlog}?view=list&mine=1`, { items: [] });
  await screen.findByText("You have taken no open item, and none is assigned to you.");
});

test("active filters are removed one by one or all at once, and the keyboard goes on from there", async () => {
  open(`${backlog}?view=list&mine=1&type=bug&work=ready&milestone=m-1&taken=mona`, { items: [], milestones: [{ key: "m-1", title: "Phase 1" }] });
  await screen.findByText("No item fits all the filters.");
  const names = () => [...screen.getByRole("group", { name: "Active filters" }).querySelectorAll("button")].map((b) => b.textContent);
  await waitFor(() => expect(names()).toEqual(["My work ×", "Milestone: Phase 1 ×", "Taken by: mona ×", "Type: bug ×", "Can begin ×", "Remove all"]));
  fireEvent.click(screen.getByLabelText("Remove the filter Taken by: mona"));
  expect(inAddress()).toEqual({ view: "list", mine: "1", type: "bug", work: "ready", milestone: "m-1" });
  await waitFor(() => expect(document.activeElement).toBe(screen.getByLabelText("Remove the filter Type: bug")));
  expect(screen.getByLabelText<HTMLInputElement>("Taken by").value).toBe("");
  fireEvent.click(screen.getByLabelText("Remove the filter Can begin"));
  await waitFor(() => expect(document.activeElement).toBe(screen.getByLabelText("Remove the filter Type: bug")));
  fireEvent.click(screen.getByText("Remove all"));
  expect(inAddress()).toEqual({ view: "list" });
  await waitFor(() => expect(names()).toEqual([]));
  expect(document.activeElement).toBe(screen.getByRole("group", { name: "Active filters" }));
  await screen.findByText("There are no open items.");
});

const tick = (number: string) => fireEvent.click(screen.getByLabelText(new RegExp(`^Select ${number} `)));
const button = (name: string | RegExp) => screen.getByRole<HTMLButtonElement>("button", { name });
const outcome = () => document.querySelector(".outcome")!.textContent;

test("several items get a milestone, a priority and labels together, and the page says before how many change and how", async () => {
  open(`${backlog}?view=list`, {
    items: [item("MR-1", { priority: "high", labels: ["old", "ui"] }), item("MR-2", { version: 7, priority: "low", milestone: "m-2", labels: ["ui"] }), item("MR-3", { milestone: "m-1", priority: "high", labels: ["ui"] }), item("MR-4")],
    milestones: [{ key: "m-1", title: "Phase 1" }, { key: "m-2", title: "Phase 2" }, { key: "m-3", title: "Phase 0", archived: true }],
  });
  await screen.findByLabelText("Select MR-1 Title of MR-1");
  const all = screen.getByLabelText<HTMLInputElement>("Select all 4 items");
  for (const number of ["MR-1", "MR-2", "MR-3"]) tick(number);
  expect(screen.getByRole("group", { name: "Selected items" }).textContent).toContain("3 items selected");
  expect([all.checked, all.indeterminate]).toEqual([false, true]);
  fireEvent.click(button("Change them together"));
  expect(document.activeElement).toBe(screen.getByRole("heading", { name: "Change 3 items together" }));
  expect(outcome()).toBe("Nothing is chosen yet, so nothing changes.");
  expect(button("Change 0 items").disabled).toBe(true);
  expect(screen.queryByRole("option", { name: "Phase 0" })).toBeNull();
  const field = (name: string) => screen.getAllByLabelText<HTMLSelectElement>(name).find((e) => e.closest("section"))!; // the filters have the same names
  fireEvent.change(field("Priority"), { target: { value: "=high" } });
  expect(outcome()).toBe("1 of 3 items will change.Priority: high instead of low (1 item)");
  fireEvent.change(field("Milestone"), { target: { value: "=m-1" } });
  type("Add labels", "ui");
  press("Add labels", "Enter");
  type("Add labels", "new"); // counts, although nobody pressed Enter
  fireEvent.click(box("Remove labels"));
  type("Remove labels", "ol");
  expect(suggested()).toEqual(["old"]);
  press("Remove labels", "ArrowDown", "Enter");
  expect(outcome()).toBe(
    "3 of 3 items will change.Milestone: Phase 1 instead of none (1 item), Phase 2 (1 item)Priority: high instead of low (1 item)Add the label ui: all of them have it alreadyAdd the label new: 3 itemsRemove the label old: 1 item",
  );
  expect(document.getElementById(button("Change 3 items").getAttribute("aria-describedby")!)!.textContent).toBe(outcome());
  expect(edits).toHaveLength(0);
  fireEvent.click(button("Change 3 items"));
  await waitFor(() => expect(edits).toHaveLength(1));
  expect(edits[0]).toMatchObject({
    repository: "acme/market-radar", items: [{ number: "MR-1", version: 3 }, { number: "MR-2", version: 7 }, { number: "MR-3", version: 3 }], change: { milestone: "m-1", priority: "high", labels: { add: ["ui", "new"], remove: ["old"] } },
  });
  const said = await screen.findByText("3 items were changed.");
  await waitFor(() => expect(document.activeElement).toBe(said));
  expect(screen.queryByRole("region", { name: "Change the selected items" })).toBeNull();
  await waitFor(() => expect(screen.getByLabelText<HTMLInputElement>(/^Select MR-1/).checked).toBe(false));
});

test("only what was chosen is sent, a field can be emptied, and one label cannot come and go", async () => {
  open(`${backlog}?view=list`, { items: [item("MR-1", { milestone: "m-1", labels: ["ui"] }), item("MR-2", { labels: ["ui"] })], milestones: [{ key: "m-1", title: "Phase 1" }] });
  fireEvent.click(await screen.findByLabelText("Select all 2 items"));
  fireEvent.click(button("Change them together"));
  type("Add labels", "ui");
  type("Remove labels", "ui");
  expect(screen.getByRole("alert").textContent).toContain("To add and to remove at the same time: ui.");
  expect(button("Change 2 items").disabled).toBe(true);
  type("Add labels", "");
  type("Remove labels", "typo");
  expect(outcome()).toBe("0 of 2 items will change.Remove the label typo: none of them has it");
  expect(button("Change 0 items").disabled).toBe(true);
  fireEvent.change(screen.getAllByLabelText("Milestone").find((e) => e.tagName === "SELECT")!, { target: { value: "=" } });
  expect(outcome()).toContain("1 of 2 items will change.Milestone: none instead of Phase 1 (1 item)");
  fireEvent.click(button("Change 1 item"));
  await waitFor(() => expect(edits).toHaveLength(1));
  expect(edits[0]!.change).toMatchObject({ milestone: "", labels: { add: [], remove: [] } });
  expect(edits[0]!.change!.priority).toBeUndefined();
});

test("somebody who was faster on one of several items is named with the item, and the selection stays", async () => {
  const at = (seconds: number) => ({ seconds: BigInt(seconds), nanos: 5000 });
  open(`${backlog}?view=list`, { items: [item("MR-1", { updatedAt: at(10) }), item("MR-2", { updatedAt: at(10) }), item("MR-3")] });
  await screen.findByLabelText(/^Select MR-1/);
  tick("MR-1");
  tick("MR-2");
  fireEvent.click(button("Change them together"));
  const priority = () => screen.getAllByLabelText<HTMLSelectElement>("Priority").find((e) => e.closest("section"))!;
  fireEvent.change(priority(), { target: { value: "=high" } });
  server.refuse = new ConnectError("MR-2: MR-2 was changed since you read it", Code.Aborted);
  server.items = [server.items[0]!, item("MR-2", { version: 4, title: "A newer title", updatedAt: at(20) }), server.items[2]!];
  server.history = [{ ...change("created", "mona"), changedAt: create(TimestampSchema, at(10)) }, { ...change("title", "claude, the assistant of ada"), changedAt: create(TimestampSchema, at(20)) }];
  fireEvent.click(button("Change 2 items"));
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain("Somebody was faster, so nothing was saved.");
  expect([...alert.querySelectorAll("li")].map((e) => e.textContent)).toEqual(["MR-2 Title of MR-2 was changed by claude, the assistant of ada: title"]);
  const ticked = () => [...document.querySelectorAll<HTMLInputElement>("tbody input")].map((e) => e.checked);
  expect(ticked()).toEqual([true, true, false]);
  expect(edits).toHaveLength(0);
  // Nothing newer is loaded before the person wants it.
  expect(screen.queryByText(/A newer title/)).toBeNull();
  server.refuse = undefined;
  fireEvent.click(button("Show it as it is now"));
  await screen.findByText(/A newer title/);
  expect(document.activeElement).toBe(screen.getByRole("heading", { name: "Change 2 items together" }));
  expect(ticked()).toEqual([true, true, false]);
  expect(priority().value).toBe("=high");
  await waitFor(() => expect(button("Change 2 items").disabled).toBe(false));
  fireEvent.click(button("Change 2 items"));
  await waitFor(() => expect(edits).toHaveLength(1));
  expect(edits[0]!.items).toMatchObject([{ number: "MR-1", version: 3 }, { number: "MR-2", version: 4 }]);
});

test("another refusal of several items says why, and keeps the selection", async () => {
  open(`${backlog}?view=list`, { items: [item("MR-1")], refuse: new ConnectError("there is no item MR-1 in this repository", Code.NotFound) });
  fireEvent.click(await screen.findByLabelText("Select the item"));
  fireEvent.click(button("Change them together"));
  type("Add labels", "ui");
  fireEvent.click(button("Change 1 item"));
  expect((await screen.findByRole("alert")).textContent).toBe("there is no item MR-1 in this repository");
  screen.getByText("Nothing was saved.");
  expect(screen.getByLabelText<HTMLInputElement>(/^Select MR-1/).checked).toBe(true);
});

test("more than 100 items are not changed together, and one click keeps the first 100", async () => {
  open(`${backlog}?view=list`, { items: Array.from({ length: 102 }, (_, i) => item(`MR-${i + 1}`)) });
  fireEvent.click(await screen.findByLabelText("Select all 102 items"));
  fireEvent.click(button("Change them together"));
  type("Add labels", "ui");
  expect(screen.getByRole("alert").textContent).toContain("At most 100 items can change together.");
  expect(button("Change 102 items").disabled).toBe(true);
  fireEvent.click(button("Keep the first 100"));
  expect(screen.queryByRole("alert")).toBeNull();
  expect(document.activeElement).toBe(screen.getByRole("heading", { name: "Change 100 items together" }));
  fireEvent.click(button("Change 100 items"));
  await waitFor(() => expect(edits).toHaveLength(1));
  expect(edits[0]!.items.map(({ number }) => number)).toEqual(Array.from({ length: 100 }, (_, i) => `MR-${i + 1}`));
});

test("a selected item that a filter hides does not change, and the keyboard goes on after closing", async () => {
  open(`${backlog}?view=list`, { items: [item("MR-1"), item("MR-2")] });
  await screen.findByLabelText(/^Select MR-1/);
  tick("MR-1");
  tick("MR-2");
  server.items = [item("MR-2")];
  fireEvent.change(screen.getByLabelText("Type"), { target: { value: "bug" } });
  await screen.findByText("1 item selected, and 1 that this list does not show and that will not change");
  fireEvent.click(button("Change them together"));
  screen.getByRole("heading", { name: "Change 1 item together" });
  fireEvent.click(button("Cancel"));
  expect(document.activeElement).toBe(button("Change them together"));
  fireEvent.click(button("Select none"));
  expect(document.activeElement).toBe(screen.getByLabelText("Select the item"));
  expect(screen.queryByText(/selected/)).toBeNull();
});

test("a new item has what the person wrote", async () => {
  open(`${backlog}/new?parent=MR-1`);
  fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "Totals" } });
  fireEvent.change(screen.getByLabelText(/^Acceptance criteria/), { target: { value: "one, with a comma\n\ntwo" } });
  fireEvent.change(screen.getByLabelText(/^Waits for/), { target: { value: "MR-2" } });
  fireEvent.click(screen.getByLabelText(/^Only a person/));
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(window.location.pathname).toBe(`${backlog}/MR-9`));
  expect(created[0]!.change).toMatchObject({ title: "Totals", parent: "MR-1", state: "ready", forPerson: true, acceptanceCriteria: { add: ["one, with a comma", "two"] }, blockedBy: { add: ["MR-2"] } });
});

test("a sub-task is one click from its parent, on the page and on the map, and begins with its milestone and labels", async () => {
  open(backlog, { items: [item("MR-1", { children: 1 }), item("MR-2", { parent: "MR-1" }), item("MR-3")], milestones: [{ key: "m-1", title: "Phase 1" }, { key: "m-2", title: "Phase 2" }] });
  expect((await screen.findByLabelText("Add sub-task to MR-1")).getAttribute("href")).toBe(`${backlog}/new?parent=MR-1`);
  expect(screen.getAllByText("Add sub-task")).toHaveLength(1); // of the epic, not of its items or of those without one
  cleanup();
  open(`${backlog}/MR-1`, { details: { item: item("MR-1", { milestone: "m-1", labels: ["ui", "plan", "with, comma"] }) } });
  fireEvent.click(await screen.findByText("Add sub-task"));
  await screen.findByLabelText("Title");
  expect(chosenIn("Labels")).toEqual(["ui", "with, comma"]); // plan marks the epic of a plan
  expect(chosenIn("Milestone")).toEqual(["Phase 1"]);
  expect(document.activeElement).toBe(screen.getByLabelText("Title"));
  fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Totals" } });
  type("Milestone", "phase 2"); // counts, although nobody pressed Enter
  fireEvent.click(screen.getByLabelText("Remove with, comma from Labels"));
  server.details = { item: item("MR-9"), links: [{ kind: "parent", number: "MR-1", title: "The epic", state: "ready" }] };
  fireEvent.click(screen.getByText("Create"));
  expect((await screen.findByRole("status")).textContent).toContain("MR-9 was created as a sub-task of MR-1 The epic.");
  expect(created[0]!.change).toMatchObject({ parent: "MR-1", milestone: "m-2", labels: { add: ["ui"] } });
  expect(edits).toHaveLength(0);
  fireEvent.click(screen.getByText(/^Back to/));
  expect(window.location.pathname).toBe(`${backlog}/MR-1`);
});

const nextTitle = () => screen.getByLabelText<HTMLInputElement>("Title of the next sub-task");
const sendTitle = (title: string) => {
  fireEvent.change(nextTitle(), { target: { value: title } });
  fireEvent.submit(nextTitle());
};

test("several sub-tasks are added title by title, without waiting for the server, all ready or all drafts", async () => {
  let answer = () => {};
  open(`${backlog}/MR-1`, { details: { item: item("MR-1", { milestone: "m-1", labels: ["ui", "plan"] }) }, milestones: [{ key: "m-1", title: "Phase 1" }], slow: new Promise((done) => (answer = done)) });
  fireEvent.click(await screen.findByText("Add several sub-tasks"));
  expect(document.activeElement).toBe(nextTitle());
  screen.getByText(/Each gets the milestone Phase 1 and the label ui\./);
  fireEvent.click(screen.getByLabelText(/^Only drafts/));
  sendTitle(" First ");
  expect(nextTitle().value).toBe("");
  expect(document.activeElement).toBe(nextTitle());
  sendTitle("   "); // no item without a title
  sendTitle("Second");
  fireEvent.change(nextTitle(), { target: { value: "Half ty" } });
  expect(screen.getByText<HTMLButtonElement>("Close").disabled).toBe(true);
  answer();
  const log = screen.getByRole("log");
  await waitFor(() => expect([...log.querySelectorAll("a")].map((a) => a.textContent)).toEqual(["MR-9 First", "MR-10 Second"]));
  expect(created.map(({ change }) => change)).toMatchObject(["First", "Second"].map((title) => ({ title, parent: "MR-1", state: "draft", milestone: "m-1", labels: { add: ["ui"] } })));
  // The page loads its links again, and what is typed stays.
  await waitFor(() => expect(screen.getByText<HTMLButtonElement>("Refresh").disabled).toBe(false));
  expect(nextTitle().value).toBe("Half ty");
  fireEvent.click(screen.getByLabelText("Ready"));
  sendTitle("Third");
  await waitFor(() => expect(created.at(-1)!.change).toMatchObject({ title: "Third", state: "ready" }));
});

test("a sub-task that was refused keeps its title in a field, says why, and can be sent again", async () => {
  const { container } = open(`${backlog}/MR-1`, { details: { item: hostile("MR-1") }, refuseNew: new ConnectError(attack, Code.InvalidArgument), milestones: [{ key: attack, title: attack }] });
  fireEvent.click(await screen.findByText("Add several sub-tasks"));
  sendTitle(attack.replaceAll("\n", " "));
  fireEvent.change(nextTitle(), { target: { value: "The next one" } });
  const refused = await screen.findByLabelText<HTMLInputElement>("Title that was not created");
  expect(refused.value).toContain("<script>window.attacked=true</script>");
  expect(nextTitle().value).toBe("The next one");
  expect(screen.getByRole("alert").textContent).toContain("<script>window.attacked=true</script>");
  onlyText(container);
  server.refuseNew = undefined;
  fireEvent.change(refused, { target: { value: "Better" } });
  fireEvent.submit(refused);
  expect(document.activeElement).toBe(nextTitle());
  await screen.findByText("MR-9 Better", { selector: "a" });
  expect(screen.queryByRole("alert")).toBeNull();
  expect(created).toHaveLength(1);
  server.refuseNew = new ConnectError("no", Code.InvalidArgument);
  sendTitle("Not needed");
  await screen.findByRole("alert");
  fireEvent.click(screen.getByText("Remove", { selector: ".refused button" }));
  expect(screen.queryByRole("alert")).toBeNull();
});

test("an archived milestone is not suggested, and Cancel goes back to the parent", async () => {
  open(`${backlog}/new?parent=MR-1`, { details: { item: item("MR-1", { milestone: "m-1" }) }, milestones: [{ key: "m-1", title: "Phase 1", archived: true }] });
  await screen.findByLabelText("Title");
  expect(chosenIn("Milestone")).toEqual([]);
  press("Milestone", "ArrowDown");
  expect(suggested()).toEqual([]);
  fireEvent.click(screen.getByText("Cancel"));
  expect(window.location.pathname).toBe(`${backlog}/MR-1`);
});

test("a follow-up is created with its link, in one write", async () => {
  open(`${backlog}/MR-1`, { details: { item: item("MR-1", { milestone: "m-1", labels: ["ui"], state: "done" }) }, milestones: [{ key: "m-1", title: "Phase 1" }] });
  await screen.findByText("Add follow-up");
  expect(screen.queryByText("Add blocker")).toBeNull(); // nothing holds back what is done
  fireEvent.click(screen.getByText("Add follow-up"));
  fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "Also this" } });
  server.details = { item: item("MR-9"), links: [{ kind: "discovered_from", number: "MR-1", title: "First", state: "done" }] };
  fireEvent.click(screen.getByText("Create"));
  expect((await screen.findByRole("status")).textContent).toContain("MR-9 was created as a follow-up of MR-1 First.");
  expect(created[0]!.change).toMatchObject({ discoveredFrom: { add: ["MR-1"] }, parent: "", milestone: "", labels: { add: [] } });
  expect(edits).toHaveLength(0);
});

test("a blocker is created and linked in one step", async () => {
  open(`${backlog}/MR-1`);
  fireEvent.click(await screen.findByText("Add blocker"));
  fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "Before that" } });
  // The one circle that the form can see by itself: nothing is created.
  fireEvent.change(screen.getByLabelText(/^Waits for/), { target: { value: "mr-1" } });
  fireEvent.click(screen.getByText("Create"));
  expect((await screen.findByRole("alert")).textContent).toContain("this item cannot wait for MR-1: neither could begin");
  expect(created).toHaveLength(0);
  fireEvent.change(screen.getByLabelText(/^Waits for/), { target: { value: "" } });
  server.details = { item: item("MR-9"), links: [{ kind: "blocks", number: "MR-1", title: "First", state: "ready" }] };
  fireEvent.click(screen.getByText("Create"));
  expect((await screen.findByRole("status")).textContent).toContain("MR-9 was created, and MR-1 First waits for it.");
  expect(created).toHaveLength(1);
  expect(edits).toHaveLength(1);
  expect(edits[0]).toMatchObject({ items: [{ number: "MR-1", version: 3 }], change: { blockedBy: { add: ["MR-9"] } } });
});

test("a blocker whose link is refused stays, says why, and the link can be tried again without a second item", async () => {
  open(`${backlog}/new?blocks=MR-1`);
  fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "Before that" } });
  fireEvent.change(screen.getByLabelText(/^Waits for/), { target: { value: "MR-2" } });
  server.refuse = new ConnectError(`this would make a circle ${attack}`, Code.InvalidArgument);
  server.details = { item: item("MR-9", { version: 1 }), links: [{ kind: "blocked_by", number: "MR-2", title: "Between", state: "ready" }] };
  fireEvent.click(screen.getByText("Create"));
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain("MR-9 was created, but MR-1 does not wait for it yet.");
  expect(alert.textContent).toContain("this would make a circle");
  expect(alert.textContent).toContain("MR-9 itself waits for MR-2. Two items cannot wait for each other");
  onlyText(alert);
  // Still refused, for another reason.
  server.refuse = new ConnectError("MR-1 was changed since you read it", Code.Aborted);
  fireEvent.click(screen.getByText("Try the link again"));
  await screen.findByText(/MR-1 was changed since you read it/);
  // Also after the page was loaded again.
  cleanup();
  show();
  await screen.findByText(/MR-1 was changed since you read it/);
  server.refuse = undefined;
  server.details = { item: item("MR-1", { version: 8 }), links: [] };
  fireEvent.click(screen.getByText("Try the link again"));
  await waitFor(() => expect(edits).toHaveLength(1));
  expect(edits[0]).toMatchObject({ items: [{ number: "MR-1", version: 8 }], change: { blockedBy: { add: ["MR-9"] } } });
  expect(created).toHaveLength(1);
});

const some = [
  item("MR-1", { title: "Billing", labels: ["money", "ui"], assignees: ["mona"], takenBy: "claude, the assistant of ada", state: "in_progress" }),
  item("MR-2", { title: "Old totals", labels: ["ui"], state: "done", takenBy: "the agent of run 1" }), item("MR-12", { title: "Totals", labels: ["ui"], takenBy: "tada" }), item("MR-20", { title: "Rounding of totals" }),
];

test("an item is found by a part of its number or title, with the keyboard, and shown with title and state", async () => {
  open(`${backlog}/new`, { items: some });
  fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "New" } });
  type("Part of", "BILL");
  await waitFor(() => expect(suggested()).toEqual(["MR-1 Billing in progress"]));
  expect(box("Part of").getAttribute("aria-expanded")).toBe("true");
  expect(document.getElementById(box("Part of").getAttribute("aria-activedescendant")!)).toBe(marked());
  press("Part of", "Enter");
  expect(chosenIn("Part of")).toEqual(["MR-1 Billing in progress"]);
  expect(box("Part of").value).toBe("");
  type("Part of", "20");
  press("Part of", "Enter");
  expect(chosenIn("Part of")).toEqual(["MR-20 Rounding of totals ready"]); // in place of the first

  type("Waits for", "total");
  expect(suggested()).toEqual(["MR-12 Totals ready", "MR-20 Rounding of totals ready", "MR-2 Old totals done"]); // what is open comes first
  press("Waits for", "ArrowDown", "Enter");
  type("Waits for", "mr-1");
  expect(suggested()).toEqual(["MR-1 Billing in progress", "MR-12 Totals ready"]); // the exact one first
  press("Waits for", "Escape");
  expect(suggested()).toEqual([]);
  expect(box("Waits for").value).toBe("mr-1");
  press("Waits for", "ArrowDown", "ArrowUp"); // from the first to the last
  fireEvent.click(marked());
  type("Waits for", "MR-99"); // younger than the page
  press("Waits for", "Enter");
  expect(chosenIn("Waits for")).toEqual(["MR-20 Rounding of totals ready", "MR-12 Totals ready", "MR-99"]);
  fireEvent.click(screen.getByLabelText("Remove MR-20 from Waits for"));
  expect(document.activeElement).toBe(box("Waits for"));
  type("Waits for", "nothing like this");
  screen.getByText("Nothing has this in its name.");
  type("Waits for", "");
  expect(fireEvent.keyDown(box("Waits for"), { key: "Enter" })).toBe(false); // one Enter too many does not send the form
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(created).toHaveLength(1));
  expect(created[0]!.change).toMatchObject({ parent: "MR-20", blockedBy: { add: ["MR-12", "MR-99"] } });
});

test("labels and people are suggested from the repository, the most used first, and new ones are welcome", async () => {
  open(`${backlog}/new`, { items: some });
  fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "New" } });
  await waitFor(() => (fireEvent.click(box("Labels")), expect(suggested()).toEqual(["ui", "money"])));
  type("Labels", "mon");
  press("Labels", "Enter"); // nothing is marked, so the text counts
  type("Labels", "u");
  press("Labels", "ArrowDown", "Enter");
  type("Labels", "new, with a comma");
  expect(suggested()).toEqual([]);
  expect(chosenIn("Labels")).toEqual(["mon", "ui"]);
  fireEvent.blur(box("Labels"));
  fireEvent.click(box("Assigned to"));
  expect(suggested()).toEqual(["ada", "mona"]); // not tada, and no agent
  fireEvent.click(screen.getByText("ada"));
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(created).toHaveLength(1));
  expect(created[0]!.change).toMatchObject({ labels: { add: ["mon", "ui", "new, with a comma"] }, assignees: { add: ["ada"] } });
});

test("the page of an item loads suggestions only when somebody goes into a field, and never suggests the item itself", async () => {
  open(`${backlog}/MR-1`, { items: some, details: { item: item("MR-1", { milestone: "m-0" }) }, milestones: [{ key: "m-0", title: "Before", archived: true }, { key: "m-1", title: "Phase 1", itemCount: 4, doneCount: 1 }] });
  await screen.findByText("Work and cost");
  expect(listed).toHaveLength(0);
  type("Item", "mr-1");
  await waitFor(() => expect(suggested()).toEqual(["MR-12 Totals ready"]));
  expect(listed).toHaveLength(1);
  press("Item", "Enter");
  fireEvent.click(screen.getByLabelText("Add the link"));
  await waitFor(() => expect(edits.at(-1)?.change).toMatchObject({ blockedBy: { add: ["MR-12"] } }));
  await waitFor(() => expect(chosenIn("Item")).toEqual([]));
  fireEvent.click(screen.getAllByText("Edit")[0]!);
  expect(chosenIn("Milestone")).toEqual(["Before"]);
  fireEvent.click(box("Milestone"));
  expect(suggested()).toEqual(["Phase 1 1 of 4 done"]);
  fireEvent.click(options()[0]!);
  fireEvent.click(screen.getByText("Save"));
  await waitFor(() => expect(edits.at(-1)?.change).toMatchObject({ milestone: "m-1" }));
  expect(listed).toHaveLength(1);
});

test("without suggestions the fields still take what is typed", async () => {
  open(`${backlog}/new`, { refuseList: new ConnectError("the database is away", Code.Unavailable) });
  fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "New" } });
  await screen.findByText(/So nothing is suggested here/);
  type("Part of", "mr-7");
  type("Labels", "ui");
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(created).toHaveLength(1));
  expect(created[0]!.change).toMatchObject({ parent: "MR-7", labels: { add: ["ui"] } });
});

test("a suggested filter counts at once, and the search opens the item that somebody chooses", async () => {
  open(`${backlog}?view=list`, { items: some });
  await screen.findByLabelText("Move MR-1 up");
  type("Label", "mo");
  await waitFor(() => expect(suggested()).toEqual(["money"]));
  press("Label", "ArrowDown", "Enter");
  expect(inAddress()).toEqual({ view: "list", label: "money" });
  fireEvent.click(box("Taken by"));
  expect(suggested()).toEqual(["ada", "tada"]);
  fireEvent.click(screen.getByText("ada"));
  expect(inAddress()).toEqual({ view: "list", label: "money", taken: "ada" });
  type("Search", "round");
  expect(box("Search").getAttribute("aria-activedescendant")).toBeNull(); // so Enter searches in all texts
  fireEvent.submit(box("Search"));
  expect(inAddress()).toMatchObject({ q: "round" });
  type("Search", "round");
  type("Search", "roun");
  press("Search", "ArrowDown", "Enter");
  expect(window.location.pathname).toBe(`${backlog}/MR-20`);
});

test("a viewer sees everything and changes nothing", async () => {
  const { container } = open(`${backlog}/MR-1`, { role: "viewer", details: { item: item("MR-1"), description: "Why", acceptanceCriteria: [{ number: 1, text: "c" }], questions: [{ number: 1, text: "q" }] } });
  await screen.findByText("Why");
  for (const add of ["Add sub-task", "Add several sub-tasks", "Add blocker", "Add follow-up"]) expect(screen.queryByText(add)).toBeNull();
  expect([...container.querySelectorAll("main button")].map((b) => b.textContent)).toEqual(["Refresh"]);
  expect(container.querySelectorAll("main input:not(:disabled), main textarea, main select")).toHaveLength(0);
  cleanup();
  open(`${backlog}?view=list`, { items: [item("MR-1"), item("MR-2")] });
  await screen.findByText(/MR-2/);
  expect(screen.queryByText("New item")).toBeNull();
  expect(screen.queryByLabelText("Move MR-2 up")).toBeNull();
  expect(screen.queryByLabelText(/^Select/)).toBeNull();
  cleanup();
  open(`${backlog}/new`);
  await screen.findByText("To create an item you need the role operator.");
  cleanup();
  open(backlog, { items: [item("MR-1", { children: 1 }), item("MR-2", { parent: "MR-1" })] });
  await screen.findByText("0 of 1 done");
  for (const add of ["Add sub-task", "Add several sub-tasks", "Add blocker", "Add follow-up"]) expect(screen.queryByText(add)).toBeNull();
});

// Threat T12: every text that an agent or a person can write has this in it.
const attack = [
  `<img src="http://evil.example/x.png" onerror="window.attacked=true">`, "<script>window.attacked=true</script>", `<iframe src="http://evil.example"></iframe><svg onload="window.attacked=true">`,
  "![x](http://evil.example/x.png)", "[ok](javascript:window.attacked=true)", "https://evil.example/login", `</pre></td><a href="http://evil.example">Release</a><style>*{display:none}</style>`, "safe\u202Egnp.exe\u200B",
].join("\n");

/** The page has no element that the text describes, and no address from it. */
function onlyText(container: HTMLElement) {
  for (const details of container.querySelectorAll("details")) details.open = true;
  expect(container.querySelectorAll("img, script, iframe, style, object, embed, link, base, svg:not(.map)")).toHaveLength(0);
  for (const link of container.querySelectorAll("a")) expect(link.getAttribute("href")).toMatch(/^\/($|assistants$|waiting$|models$|limits$|backlog($|\/acme\/market-radar($|[?/]([A-Z]+-\d+$|reviews$|checks$|new(\?(parent|blocks|from)=[A-Z]+-\d+)?$|release$|view=list(&mine=1)?$)))|runs\/[0-9a-f-]+$)/);
  const allowed = ["class", "href", "open", "aria-current", "aria-label", "scope", "title", "datetime", "type", "name", "value", "placeholder", "rows", "max", "min", "step", "disabled", "checked", "role", "tabindex", "maxlength", "id", "for", "autocomplete", "aria-autocomplete", "aria-expanded", "aria-controls", "aria-activedescendant", "aria-describedby", "aria-selected", "aria-live"];
  const drawing = ["width", "height", "viewBox", "x", "y", "d", "class"];
  for (const element of container.querySelectorAll("*")) {
    const names = element.namespaceURI === "http://www.w3.org/2000/svg" ? drawing : allowed;
    for (const name of element.getAttributeNames()) expect(names, element.tagName).toContain(name);
  }
  expect((window as { attacked?: boolean }).attacked).toBeUndefined();
  // A field in which somebody writes has the text as it is stored.
  const page = container.cloneNode(true) as HTMLElement;
  for (const field of page.querySelectorAll("textarea")) field.remove();
  const text = page.textContent!;
  expect(text).toContain("<script>window.attacked=true</script>");
  expect(text).toContain("safe<U+202E>gnp.exe<U+200B>");
  expect(text).not.toMatch(/[\u202E\u200B]/);
}

const hostile = (number: string, more: Item = {}) =>
  item(number, { title: attack, type: attack, priority: attack, labels: [attack], assignees: [attack], takenBy: attack, milestone: attack, dueDate: attack, releaseType: attack, releaseMode: attack, declineReason: attack, released: true, ...more });

test("hostile text on the map and in the list is only text", async () => {
  const fetched = vi.spyOn(globalThis, "fetch");
  const items = [
    hostile("MR-1"), hostile("MR-2", { parent: "MR-1", blocked: true, openBlockers: [attack], openRequests: [1] }), hostile("MR-3", { state: attack, parent: attack }), hostile(attack, { state: "needs_info", openBlockers: ["MR-1"], blocked: true }),
  ];
  const more = { items, requests: [{ number: 1, question: attack, answer: attack, waiting: [attack] }], milestones: [{ key: attack, title: attack }] };
  const map = open(backlog, more);
  await screen.findByText(/^Waits for a person: \d/);
  onlyText(map.container);
  expect(map.container.querySelectorAll("a").length).toBeGreaterThan(5);
  cleanup();
  // Any text can stand in an address too.
  const list = open(`${backlog}?view=list&${new URLSearchParams(["q", "state", "milestone", "label", "assignee", "taken", "type", "priority", "work"].map((name) => [name, attack]))}`, more);
  await waitFor(() => expect(list.container.querySelector("tbody")).not.toBeNull());
  onlyText(list.container);
  expect(chosenIn("Milestone")).toHaveLength(1);
  fireEvent.click(screen.getByRole("list", { name: "Milestone" }).querySelector("button")!);
  for (const name of ["Search", "Label", "Assigned to", "Taken by", "Milestone"]) {
    type(name, name === "Search" ? "MR-" : "IMG");
    await waitFor(() => expect(suggested().length, name).toBeGreaterThan(0));
    onlyText(list.container);
    fireEvent.blur(box(name));
  }
  fireEvent.click(await screen.findByLabelText("Select all 4 items"));
  fireEvent.click(button("Change them together"));
  type("Add labels", attack);
  type("Remove labels", "IMG");
  fireEvent.change(screen.getAllByLabelText("Priority").find((e) => e.closest("section"))!, { target: { value: "=high" } });
  server.refuse = new ConnectError(attack, Code.Aborted);
  fireEvent.click(button("Change 4 items"));
  await screen.findByText(/^Somebody was faster/);
  onlyText(list.container);
  expect(fetched).not.toHaveBeenCalled();
});

test("hostile text on the page of an item is only text, also while it is edited and in a refusal", async () => {
  const fetched = vi.spyOn(globalThis, "fetch");
  const criteria = [{ number: 1, text: attack }];
  const value = create(ValueSchema, { kind: { case: "structValue", value: { fields: { [attack]: { kind: { case: "stringValue", value: attack } } } } } });
  const { container } = open(`${backlog}/MR-1`, {
    items: [hostile("MR-1"), hostile("MR-2"), hostile(attack)], details: {
      item: hostile("MR-1"), description: attack, plan: attack, notes: attack, finalSummary: attack, acceptanceCriteria: criteria, definitionOfDone: criteria, sourceUrl: `https://evil.example/${attack}`,
      links: [{ kind: "blocked_by", number: attack, title: attack, state: attack }, { kind: "child", number: "MR-2", title: attack, state: attack }], references: [attack], documentation: ["https://evil.example/docs"], decisions: [attack], changedFiles: [attack],
      requests: [{ number: 1, question: attack, reason: attack, askedBy: attack, answer: attack, answeredBy: attack, answerReason: attack, item: attack }],
      questions: [{ number: 1, text: attack, askedBy: attack, answer: attack, answeredBy: attack }, { number: 2, text: attack, askedBy: attack }], comments: [{ number: 1, text: attack, author: attack }],
      work: { runs: [{ id: run, status: attack, endReason: attack, startedBy: attack, change: attack }], pullRequests: [{ number: 1, status: attack, author: attack }] },
    },
    history: [create(HistoryEntrySchema, { field: attack, changedBy: attack, before: value, after: value })], milestones: [{ key: "m-1", title: attack }],
  });
  await screen.findByText("Work and cost");
  onlyText(container);
  expect(container.textContent!.split("<script>window.attacked=true</script>").length).toBeGreaterThan(35);

  for (const button of screen.getAllByText("Edit")) fireEvent.click(button);
  for (const name of ["Item", "Milestone", "Labels", "Assigned to"]) {
    if (chosenIn(name).length > 0 && name !== "Milestone") fireEvent.click(screen.getAllByRole("list", { name })[0]!.querySelector("button")!);
    type(name, "img");
    await waitFor(() => expect(suggested().length, name).toBeGreaterThan(0));
    onlyText(container);
    if (name === "Item") press(name, "Enter"); // as chosen it is only text too
    fireEvent.blur(box(name));
  }
  onlyText(container);
  server.refuse = new ConnectError(attack, Code.Aborted);
  server.history = [...server.history, change(attack, attack)];
  fireEvent.click(screen.getAllByLabelText("Remove criterion 1")[0]!);
  await screen.findByRole("alert");
  onlyText(container);
  cleanup();
  server.refuse = undefined;
  onlyText((open(`${backlog}/MR-1`), await screen.findByText("Work and cost"), document.body));
  expect(fetched).not.toHaveBeenCalled();
});
