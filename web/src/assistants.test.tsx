import { timestampFromDate, timestampNow } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { AssistantService } from "./gen/tada/v1/assistant_pb";
import { SessionService } from "./gen/tada/v1/auth_pb";

afterEach(cleanup);

test("a person makes a token, sees it once, and ends it", async () => {
  let names: string[] = [];
  window.history.replaceState(null, "", "/assistants");
  const day = (date: string) => timestampFromDate(new Date(`${date}T12:00:00Z`));
  const token = (name: string) => ({ id: name, name, lastUsedAt: timestampNow(), endsAt: day("2027-01-22"), endsUnusedAt: day("2026-12-30") });
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: ["operator"] } }) });
    service(AssistantService, {
      listAssistantTokens: () => ({ assistants: names.map(token) }),
      createAssistantToken({ name }) {
        if (names.includes(name)) throw new ConnectError("you have an assistant with this name", Code.AlreadyExists);
        names.push(name);
        return { token: "tada_assistant_secret", assistant: token(name) };
      },
      endAssistantToken({ id }) {
        names = names.filter((name) => name !== id);
        return {};
      },
    });
  });
  render(<App api={connect(transport)} />);
  await screen.findByText("You have no assistant with a token.");
  const make = () => {
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "claude\u202e" } });
    fireEvent.click(screen.getByText("Make a token"));
  };
  make();
  await screen.findByText("tada_assistant_secret");
  await screen.findByText("End");
  for (const date of ["2027-01-22", "2026-12-30"]) {
    expect(document.querySelectorAll(`time[datetime^="${date}"]`).length).toBe(2); // next to the token and in the list
  }
  expect(document.querySelectorAll(".hidden-character").length).toBe(2); // the name, next to the token and in the list
  make();
  await screen.findByText("you have an assistant with this name");
  fireEvent.click(screen.getByText("End"));
  await screen.findByText("You have no assistant with a token.");
  await waitFor(() => expect(screen.queryByText("tada_assistant_secret")).toBeNull());
});
