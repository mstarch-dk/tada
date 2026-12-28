import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { BacklogService, type CreateItemRequest, type EditItemsRequest } from "./gen/tada/v1/backlog_pb";
import { OverviewService } from "./gen/tada/v1/overview_pb";
import { TypedSecretsSchema } from "./gen/tada/v1/typed_secret_pb";

// jsdom has the element, and not what a browser does with it.
HTMLDialogElement.prototype.showModal = function () {
  this.setAttribute("open", "");
  this.querySelector<HTMLElement>("button")!.focus();
};
HTMLDialogElement.prototype.close = function () {
  this.removeAttribute("open");
};

const key = `ghp_${"a".repeat(36)}`;
let stored: (EditItemsRequest | CreateItemRequest)[];
let codes: (string | null)[];

/** As api does it: another text has another code. */
function check(text: string, header: Headers) {
  const code = header.get("Tada-Confirm-Secret");
  codes.push(code);
  const confirmation = `code of ${text.length}`;
  if (!text.includes("ghp_") || code === confirmation) return;
  throw new ConnectError("this seems to have a secret in it: description (a GitHub or GitLab token). Nothing was stored. Take it out, or confirm that the text is stored as it is", Code.FailedPrecondition, undefined, [
    { desc: TypedSecretsSchema, value: { found: [{ field: "description", kind: "a GitHub or GitLab token" }], confirmation } },
  ]);
}

beforeEach(() => {
  stored = [];
  codes = [];
  const item = { id: "i", number: "MR-1", version: 3, title: "The export", state: "ready" };
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: ["operator"] } }) });
    service(OverviewService, { listRuns: () => ({ runs: [] }) });
    service(BacklogService, {
      listItems: () => ({ items: [item] }),
      listMilestones: () => ({}),
      listRequests: () => ({}),
      getItem: () => ({ details: { item, description: "old" } }),
      getItemHistory: () => ({}),
      editItems(request, context) {
        check((request.change?.comments[0] ?? "") + (request.change?.description ?? ""), context.requestHeader);
        stored.push(request);
        return {};
      },
    });
  });
  window.history.replaceState(null, "", "/backlog/acme/market-radar/MR-1");
  render(<App api={connect(transport)} />);
});
afterEach(cleanup);

const comment = async (text: string) => {
  const box = await screen.findByLabelText<HTMLTextAreaElement>(/comment/i);
  fireEvent.change(box, { target: { value: text } });
  const add = box.closest("form")!.querySelector<HTMLButtonElement>("button[type=submit]")!;
  add.focus();
  fireEvent.click(add);
  return { box, add };
};

test("a text without a secret is stored without a question", async () => {
  await comment("fine");
  await waitFor(() => expect(stored).toHaveLength(1));
  expect(codes).toEqual([null]);
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("the question names the field and the kind, not the secret, and going back keeps the text", async () => {
  const { box, add } = await comment(`use ${key}`);
  const dialog = await screen.findByRole("dialog", { name: "This seems to have a secret in it" });
  expect(dialog.textContent).toContain("description: a GitHub or GitLab token");
  expect(dialog.textContent).not.toContain("ghp_");
  // A screen reader says it with the title, and the safe answer has the focus.
  expect(document.getElementById(dialog.getAttribute("aria-describedby")!)!.textContent).toContain("Nothing was stored");
  expect(document.activeElement).toBe(screen.getByRole("button", { name: "Go back and take it out" }));

  fireEvent.click(document.activeElement!);
  expect((await screen.findByRole("alert")).textContent).toContain("Nothing was stored");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(stored).toEqual([]);
  expect(box.value).toBe(`use ${key}`);
  await waitFor(() => expect(document.activeElement).toBe(add));
});

test("Escape goes back", async () => {
  await comment(key);
  fireEvent(await screen.findByRole("dialog"), new Event("cancel", { cancelable: true }));
  await screen.findByRole("alert");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(codes).toEqual([null]);
});

test("a yes sends the same text once more with the code of this text, and the next text asks again", async () => {
  const { box } = await comment(key);
  fireEvent.click(await screen.findByRole("button", { name: "Store it as it is" }));
  await waitFor(() => expect(stored).toHaveLength(1));
  expect(codes).toEqual([null, `code of ${key.length}`]);
  await waitFor(() => expect(box.value).toBe(""));

  await comment(`${key} again`);
  await screen.findByRole("dialog");
  expect(codes[2]).toBeNull();
  expect(stored).toHaveLength(1);
});
