import { create } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { ControlService, GetLimitsResponseSchema, type SetLimitsRequest } from "./gen/tada/v1/control_pb";

afterEach(cleanup);

function open(role: string, refuse = false) {
  const asked: SetLimitsRequest[] = [];
  let day = 10;
  let who = "person";
  window.history.replaceState(null, "", "/limits");
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: [role] } }) });
    service(ControlService, {
      getLimits: () =>
        create(GetLimitsResponseSchema, {
          limits: [
            { name: "day-cost", about: "euros in 24 hours", value: day, ceiling: 20 },
            { name: "runs-at-once", about: "runs", value: 2, ceiling: 2 },
            { name: "run-cost", about: "euros of a run", value: 2 },
          ],
        }),
      getReviewAskers: () => ({ askers: who }),
      setReviewAskers: (request) => ((who = request.askers), {}),
      setLimits(request) {
        asked.push(request);
        if (refuse) throw new ConnectError("somebody has changed day-cost to 9", Code.FailedPrecondition);
        day = request.changes[0]!.value;
        return {};
      },
    });
  });
  render(<App api={connect(transport)} />);
  return asked;
}

const type = (label: string, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } });

test("an administrator changes a limit with a reason, and only what is different is sent", async () => {
  const asked = open("admin");
  await screen.findByText("Only on the server");
  const button = screen.getByText<HTMLButtonElement>("Change");
  expect(screen.queryByLabelText("New value of run-cost")).toBeNull();
  expect(screen.getByLabelText<HTMLInputElement>("New value of day-cost").max).toBe("20");
  type("New value of runs-at-once", "2");
  type("Why, for the audit log", "a busy week");
  expect(button.disabled).toBe(true);
  type("New value of day-cost", "12.5");
  fireEvent.click(button);
  await screen.findByText("Changed.");
  expect(asked.map(({ reason, changes }) => ({ reason, changes: changes.map(({ name, value, before }) => ({ name, value, before })) }))).toEqual([
    { reason: "a busy week", changes: [{ name: "day-cost", value: 12.5, before: 10 }] },
  ]);
  await waitFor(() => expect(document.querySelector("tbody tr")!.textContent).toContain("12.5"));
});

test("a refused change says why, and keeps what the person wrote", async () => {
  open("admin", true);
  await screen.findByText("Only on the server");
  type("New value of day-cost", "12");
  type("Why, for the audit log", "x");
  fireEvent.click(screen.getByText("Change"));
  expect((await screen.findByRole("alert")).textContent).toContain("somebody has changed day-cost to 9");
  expect(screen.getByLabelText<HTMLInputElement>("New value of day-cost").value).toBe("12");
});

test("others see the limits and cannot change them", async () => {
  open("approver");
  await screen.findByText("An administrator can change them.");
  expect(document.querySelectorAll("main input").length).toBe(0);
  expect(screen.queryByText("Change")).toBeNull();
});

test("an administrator says who may ask for a review, and others see it", async () => {
  open("admin");
  const choice = (await screen.findByLabelText("In the whole installation")) as HTMLSelectElement;
  expect(choice.value).toBe("person");
  fireEvent.change(choice, { target: { value: "assistant" } });
  fireEvent.click(screen.getByText("Change who may ask"));
  await waitFor(() => expect(screen.getByText<HTMLButtonElement>("Change who may ask").disabled).toBe(true));
  await waitFor(() => expect(choice.value).toBe("assistant"));
  cleanup();
  open("operator");
  await screen.findByText(/^only a person/);
});
