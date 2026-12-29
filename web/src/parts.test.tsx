import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { fileName, parseDiff } from "./diff";
import { Source, Text } from "./text";

afterEach(cleanup);

const shown = (text: string) => render(<Text>{text}</Text>).container.textContent;

test("hidden characters are shown, as on the command line", () => {
  expect(shown("Grüße, 世界 👍 a\tb\nc")).toBe("Grüße, 世界 👍 a\tb\nc");
  expect(shown("a\u202Eb")).toBe("a<U+202E>b");
  expect(shown("\u200B\x1b[2J\r")).toBe("<U+200B><U+001B>[2J<U+000D>");
  expect(shown("x\u00A0\u3164\u2800\uFE0F\u{E0041}")).toBe("x<U+00A0><U+3164><U+2800><U+FE0F><U+E0041>");
});

test("only a web address is a link", () => {
  const { container } = render(<Source url="https://github.com/a/b/issues/1" />);
  expect(container.querySelector("a")!.rel).toBe("noopener noreferrer");
  for (const url of ["javascript:alert(1)", " https://a", "data:text/html,x", "//evil.example"]) {
    expect(render(<Source url={url} />).container.querySelector("a")).toBeNull();
  }
});

test("the title of a file is its name, and a moved file has both", () => {
  expect(fileName("a/x y.go b/x y.go")).toBe("x y.go");
  expect(fileName("a/old.go b/new.go")).toBe("a/old.go b/new.go");
  expect(fileName("")).toBe("");
});

test("a diff loses no line, and a line cannot pretend to be another file", () => {
  const diff = [
    "diff --git a/x.sql b/x.sql", "--- a/x.sql", "+++ b/x.sql", "@@ -1,3 +1,3 @@ start", " same", "--- a/secret", "+++ b/other", " ", "\\ No newline at end of file",
    "diff --git a/new b/new", "new file mode 100644", "@@ -0,0 +1 @@", "+diff --git a/z b/z",
  ];
  const files = parseDiff(diff.join("\n") + "\n");
  expect(files.map((f) => f.name)).toEqual(["a/x.sql b/x.sql", "a/new b/new"]);
  expect(files.flatMap((f) => f.lines.map((l) => l.text))).toEqual(diff);
  expect(files[0]!.lines.map((l) => l.kind)).toEqual(["about", "about", "about", "place", "same", "removed", "added", "same", "about"]);
  expect(files[1]!.lines.at(-1)!.kind).toBe("added");
  expect(parseDiff("")).toEqual([]);
  expect(parseDiff("no diff at all")).toHaveLength(1);
});
