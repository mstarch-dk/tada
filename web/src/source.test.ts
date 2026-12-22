import { expect, test } from "vitest";

const files = import.meta.glob("./**/*.{ts,tsx}", { query: "?raw", import: "default", eager: true }) as Record<string, string>;

// The ways in which a text could become HTML, a script or an address (threat
// T12). The browser refuses most of them too: internal/webui/webui.go.
test("no page turns text into HTML, a script or a style", () => {
  const own = Object.entries(files).filter(([name]) => !name.includes("/gen/") && !name.includes(".test."));
  expect(own.length).toBeGreaterThan(8);
  for (const [name, source] of own) {
    expect(source, name).not.toMatch(/dangerouslySetInnerHTML|innerHTML|outerHTML|insertAdjacentHTML|document\.write|DOMParser|\beval\(|new Function|srcDoc|style=|<img|<iframe/);
    // An address that is not fixed: only Link, Source and the login.
    if (!["./ui.tsx", "./text.tsx", "./App.tsx"].includes(name)) expect(source, name).not.toMatch(/href=/);
  }
});
