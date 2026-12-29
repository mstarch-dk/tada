import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { format, Formatted } from "./markdown";

afterEach(cleanup);

const shown = (text: string) => render(<Formatted>{text}</Formatted>).container;

test("Markdown of an agent looks like what it means", () => {
  const page = shown("**Risk:** low\n\n| Item | Run |\n| --- | --- |\n| MR-1 | `abc` |\n\n- one\n- two\n\n3. three\n5. five");
  expect(page.querySelector("strong")!.textContent).toBe("Risk:");
  expect([...page.querySelectorAll("th, td")].map((cell) => cell.textContent)).toEqual(["Item", "Run", "MR-1", "abc"]);
  expect([...page.querySelectorAll("ul > li")].map((li) => li.textContent)).toEqual(["one", "two"]);
  expect([...page.querySelectorAll("ol > li")].map((li) => li.getAttribute("value"))).toEqual(["3", "5"]);
});

test("the lines of an example stay lines", () => {
  const page = shown("Before: 2 pages\nAfter: 3 pages");
  expect(page.querySelectorAll("br")).toHaveLength(1);
  // Nothing is hidden, so there is nothing to switch to.
  expect(screen.queryByRole("button")).toBeNull();
});

test("what the agent wrote is one click away", () => {
  const text = "## A *title*\n\n- [x] done\n- [docs](https://example.com/a)";
  const page = shown(text);
  expect(page.querySelector("h2, a, input")).toBeNull();
  expect(page.textContent).toContain("docs (https://example.com/a)");
  fireEvent.click(screen.getByText("Show as written"));
  expect(page.querySelector("pre")!.textContent).toBe(text);
  fireEvent.click(screen.getByText("Show with its format"));
  expect(page.querySelector("pre")).toBeNull();
});

test("a text that would lose something is shown as it is written", () => {
  for (const text of ["| a |\n| --- |\n| b | dropped |", "one\rtwo", "> ".repeat(500) + "deep", "word ".repeat(20_000)]) {
    expect(format(text), text.slice(0, 40)).toBeUndefined();
    const { container, unmount } = render(<Formatted>{text}</Formatted>);
    expect(container.querySelector("pre")!.textContent).toBe(text.replaceAll("\r", "<U+000D>"));
    unmount();
  }
});

test("coded characters are not decoded, and hidden ones are shown", () => {
  expect(shown("a&#x202E;b&lt;script&gt; \u202Ec").textContent).toContain("a&#x202E;b&lt;script&gt; <U+202E>c");
});

test("a hostile text does not hold the page up", () => {
  for (const part of ["[", "*a_", "`", "<a ", "![](", "| ", "- ", "**a", "\\\n"]) {
    // The longest one, and one just below the limit for emphasis.
    for (const length of [60_000, 2_400]) {
      const start = performance.now();
      format(part.repeat(Math.floor(length / part.length)));
      expect(performance.now() - start, part).toBeLessThan(3000);
    }
  }
});
