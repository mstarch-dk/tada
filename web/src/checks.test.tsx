import { createRouterTransport } from "@connectrpc/connect";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { connect } from "./api";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { RepositoryService } from "./gen/tada/v1/repository_pb";

afterEach(cleanup);

const hostile = '.x<img src=x onerror="alert(1)">';
const ability = (work: string) => ({ ability: "test_changes", title: "Changes of tests", level: work ? "by_file" : "by_test", means: "What tada does.", work });

function open(answer: object) {
  const asked: string[] = [];
  window.history.replaceState(null, "", "/backlog/acme/two/checks");
  const transport = createRouterTransport(({ service }) => {
    service(SessionService, { getCaller: () => ({ person: { id: "p", login: "mona", roles: ["viewer"] } }) });
    service(RepositoryService, { getCapabilities: (request) => (asked.push(request.repository), answer) });
  });
  return { ...render(<App api={connect(transport)} />), asked };
}

test("the page shows each language with its levels, and what a missing capability means", async () => {
  const { container, asked } = open({
    commit: "a".repeat(40),
    files: 9,
    countedAt: { seconds: 1n },
    languages: [
      { name: "Quill", files: 5, endings: [".ql"], capabilities: [ability("A person looks at it.")] },
      { name: "Ink", files: 1, endings: [], capabilities: [ability("")] },
    ],
    others: [{ ending: hostile, files: 3 }],
    othersMean: "Nobody knows these.",
    requiredChecks: { compared: true, notCovered: [{ name: "coverage", missing: ["The minimum"] }] },
  });
  await screen.findByText("Quill");
  expect(asked).toEqual(["acme/two"]);
  const [quill, ink] = container.querySelectorAll("table");
  expect(quill!.textContent).toBe("Changes of testsby fileWhat tada does.For the work: A person looks at it.");
  expect(ink!.textContent).toBe("Changes of testsby testWhat tada does.");
  expect(container.textContent).toContain("1 file, only to name packages");
  expect(container.textContent).toContain("Nobody knows these.");
  expect(container.textContent).toContain("coverage: The minimum");
  expect(container.querySelector("img")).toBeNull();
});

test("nothing that is missing looks as if all were well", async () => {
  const { container } = open({});
  await screen.findByText(/Nobody has counted the files yet/);
  expect(container.textContent).toContain("tada has no environment for this repository");
  expect(container.querySelector("table")).toBeNull();
});
