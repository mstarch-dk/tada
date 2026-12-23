import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { expect, test } from "vitest";
import { BacklogItemSchema, BacklogRequestSchema } from "./gen/tada/v1/backlog_pb";
import { bandsOf, draw, groupOf, holdsBack, know, newRanks, openRequests, personReasons, type Ranked } from "./plan";

const item = (number: string, more: MessageInitShape<typeof BacklogItemSchema> = {}) => create(BacklogItemSchema, { id: `id ${number}`, number, title: number, state: "ready", ready: true, ...more });
const waits = (number: string, openBlockers: string[], more = {}) => item(number, { openBlockers, blocked: true, ready: false, ...more });

test("each item is in one group, and what needs a person says why", () => {
  const all = [
    item("A-1", { state: "done" }), item("A-2", { state: "in_progress" }), item("A-3", { state: "in_progress" }), item("A-4"), waits("A-5", ["A-4"]),
    item("A-6", { state: "draft" }), item("A-7", { forPerson: true }), waits("A-8", ["A-9"]), item("A-9", { state: "declined" }), item("A-10", { openQuestionCount: 2 }),
    waits("A-11", ["A-4"], { forPerson: true }), item("A-12"), item("A-13", { parent: "A-12", state: "done" }),
  ];
  const known = know(all, ["id A-3"]);
  expect(all.map((i) => groupOf(i, known))).toEqual(["done", "working", "person", "ready", "blocked", "person", "person", "person", "declined", "person", "blocked", "person", "done"]);
  expect(personReasons(all[7]!, known)).toEqual(["it waits for A-9, which was declined"]);
  expect(personReasons(all[11]!, known)).toEqual(["all its items are closed: is the goal reached?"]);
});

test("a request counts until it has a yes, and a no only while something waits", () => {
  const request = (number: number, answer: string, waiting: string[]) => create(BacklogRequestSchema, { number, answer, waiting });
  expect(openRequests([request(1, "", []), request(2, "yes", ["A-1"]), request(3, "no", ["A-1"]), request(4, "no", [])]).map((r) => r.number)).toEqual([1, 3]);
});

test("what frees the most comes first, also through other items", () => {
  const found = holdsBack([item("A-1"), item("A-2"), waits("A-3", ["A-2"]), waits("A-4", ["A-3", "A-1"]), waits("A-5", ["A-4"]), item("A-6")]);
  expect(found.map((f) => [f.item.number, f.waiting.sort()])).toEqual([["A-2", ["A-3", "A-4", "A-5"]], ["A-1", ["A-4", "A-5"]]]);
});

test("every item is in exactly one band, and an epic counts what is below it", () => {
  const all = [
    item("A-1"), item("A-2", { parent: "A-1", state: "done" }), item("A-3", { parent: "A-1" }), item("A-4", { parent: "A-3" }), item("A-5", { parent: "A-3", state: "declined" }),
    item("A-6"), item("A-7", { parent: "A-99" }),
  ];
  const bands = bandsOf(all, know(all));
  expect(bands.map((b) => [b.epic?.number, b.depth, b.items.map((i) => i.number), b.done, b.total])).toEqual([
    ["A-1", 0, ["A-2"], 1, 2], ["A-3", 1, ["A-4", "A-5"], 0, 1], [undefined, 0, ["A-6", "A-7"], 0, 2],
  ]);
});

test("an item is to the right of all that it waits for, and no two are in one place", () => {
  const items = [waits("A-3", ["A-1", "A-2"]), item("A-1"), item("A-2", { finishedBlockers: ["A-1"] }), waits("A-4", ["A-1", "B-1"]), ...Array.from({ length: 7 }, (_, i) => item(`A-${i + 10}`))];
  const drawing = draw(items, 5);
  expect(drawing.places).toHaveLength(items.length);
  expect(new Set(drawing.places.map((p) => `${p.column} ${p.row}`)).size).toBe(items.length);
  for (const { from, to } of drawing.links) expect(from.column).toBeLessThan(to.column);
  // A-3 waits for A-1 too, but that follows from A-2.
  expect(drawing.links.map(({ from, to }) => `${from.item.number} ${to.item.number}`).sort()).toEqual(["A-1 A-2", "A-1 A-4", "A-2 A-3"]);
  expect([drawing.columns, drawing.rows]).toEqual([5, 4]);
  // A circle cannot be stored. If one came anyway, the page must not hang.
  expect(draw([waits("A-1", ["A-2"]), waits("A-2", ["A-1"])], 5).places).toHaveLength(2);
  expect(draw([], 5)).toMatchObject({ columns: 0, rows: 0 });
});

// What the server does: numbers first, then those without one as they were.
const sorted = (items: Ranked[]) => [...items].sort((a, b) => (a.rank ?? Infinity) - (b.rank ?? Infinity) || 0).map((i) => i.number).join("");

test("a moved item stays where it was put", () => {
  const starts: (number | undefined)[][] = [
    [undefined, undefined, undefined, undefined], [1000, 2000, 3000, 4000], [82000, 83000, undefined, undefined], [5, 5, 5, 6], [1, 1 + Number.EPSILON, 2, undefined], [0, 0, 1, undefined], [0, 1000, 2000, 3000], [Number.MIN_VALUE, 1, 2, 3],
  ];
  for (const ranks of starts) {
    for (let from = 0; from < 4; from++) {
      for (let to = 0; to < 4; to++) {
        const before = ranks.map((rank, i) => ({ number: "abcd"[i]!, rank }));
        const order = before.toSpliced(from, 1).toSpliced(to, 0, before[from]!);
        const stored = before.map((i) => ({ ...i }));
        for (const write of newRanks(order, "abcd"[from]!)) stored.find((i) => i.number === write.number)!.rank = write.rank;
        if (from !== to) expect(sorted(stored), `${ranks} ${from} ${to}`).toBe(order.map((i) => i.number).join(""));
      }
    }
  }
  expect(newRanks([{ number: "b", rank: 2000 }, { number: "a", rank: 1000 }, { number: "c", rank: 3000 }], "a")).toEqual([{ number: "a", rank: 2500 }]);
  // The database allows no number below 0, also when an item goes to the top again and again.
  let order: Ranked[] = [{ number: "a", rank: 1000 }, { number: "b", rank: 2000 }];
  for (let i = 0; i < 3000; i++) {
    order = order.toReversed();
    for (const { number, rank } of newRanks(order, order[0]!.number)) {
      expect(rank).toBeGreaterThanOrEqual(0);
      order = order.map((item) => (item.number === number ? { number, rank } : item));
    }
    expect(order[0]!.rank).toBeLessThan(order[1]!.rank!);
  }
  expect(newRanks([{ number: "a", rank: 1 }], "z")).toEqual([]);
});
