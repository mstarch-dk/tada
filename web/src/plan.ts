import type { BacklogItem, BacklogRequest } from "./gen/tada/v1/backlog_pb";

/*
 * What the map and the list make of the items of a backlog. Only functions, so
 * that they can be tested without a page. The rules are in internal/backlog:
 * whether something is blocked comes from there, and is not decided here.
 */

/** Where an item stands, for a person who looks at the whole. */
export type Group = "done" | "working" | "person" | "ready" | "blocked" | "declined";

export const groups: Record<Group, string> = {
  done: "Done",
  working: "In progress",
  person: "Waits for a person",
  ready: "Can begin",
  blocked: "Blocked",
  declined: "Declined",
};

export const isOpen = (item: BacklogItem) => item.state !== "done" && item.state !== "declined";

export interface Known {
  items: Map<string, BacklogItem>;
  children: Map<string, BacklogItem[]>;
  /** The ids of items with a change that nobody has decided about. */
  undecided: Set<string>;
}

export function know(items: BacklogItem[], undecided: Iterable<string> = []): Known {
  const children = new Map<string, BacklogItem[]>();
  for (const item of items) if (item.parent) children.set(item.parent, [...(children.get(item.parent) ?? []), item]);
  return { items: new Map(items.map((item) => [item.number, item])), children, undecided: new Set(undecided) };
}

/** Why an item needs a person. Requests are not here: one can hold back many items. */
export function personReasons(item: BacklogItem, known: Known): string[] {
  if (!isOpen(item)) return [];
  const reasons: string[] = [];
  if (known.undecided.has(item.id)) reasons.push("its change waits for a decision");
  if (item.state === "needs_person") reasons.push("somebody must look at it before it goes on");
  if (item.state === "needs_info") reasons.push("information is missing");
  if (item.state === "draft") reasons.push("it is a draft: is it wanted?");
  if (item.openQuestionCount > 0) reasons.push(item.openQuestionCount === 1 ? "a question is open" : `${item.openQuestionCount} questions are open`);
  if (item.forPerson && item.ready) reasons.push("only a person can do it");
  for (const number of item.openBlockers) if (known.items.get(number)?.state === "declined") reasons.push(`it waits for ${number}, which was declined`);
  const children = known.children.get(item.number) ?? [];
  if (children.length > 0 && !children.some(isOpen)) reasons.push("all its items are closed: is the goal reached?");
  return reasons;
}

export function groupOf(item: BacklogItem, known: Known): Group {
  if (item.state === "done" || item.state === "declined") return item.state;
  // Work that has begun goes on, but an undecided change waits for a person.
  if (item.state === "in_progress" && !known.undecided.has(item.id)) return "working";
  if (personReasons(item, known).length > 0) return "person";
  return item.blocked ? "blocked" : "ready";
}

/** Requests that somebody must act on: without an answer, or with a no that still blocks. */
export const openRequests = (requests: BacklogRequest[]) => requests.filter((r) => r.answer !== "yes" && (r.answer === "" || r.waiting.length > 0));

/** Items that can go on now and hold back others, the one that holds back the most first. */
export function holdsBack(items: BacklogItem[]): { item: BacklogItem; waiting: string[] }[] {
  const open = items.filter(isOpen);
  const next = new Map<string, string[]>();
  for (const item of open) for (const number of item.openBlockers) next.set(number, [...(next.get(number) ?? []), item.number]);
  const found = open
    .filter((item) => !item.blocked && next.has(item.number))
    .map((item) => {
      const waiting = new Set<string>();
      const look = [item.number];
      for (let number = look.pop(); number !== undefined; number = look.pop()) {
        for (const other of next.get(number) ?? []) {
          if (waiting.has(other)) continue;
          waiting.add(other);
          look.push(other);
        }
      }
      return { item, waiting: [...waiting] };
    });
  return found.sort((a, b) => b.waiting.length - a.waiting.length);
}

/** An epic with its own items, or the items without an epic. */
export interface Band {
  epic?: BacklogItem;
  /** How many epics are above it. */
  depth: number;
  items: BacklogItem[];
  /** All items below it that are no epics, without the declined ones. */
  total: number;
  done: number;
}

/** Splits a backlog into epics, each followed by those inside it, in the order of the backlog. */
export function bandsOf(items: BacklogItem[], known: Known): Band[] {
  const isEpic = (item: BacklogItem) => known.children.has(item.number);
  const count = (number: string): [number, number] => {
    let total = 0;
    let done = 0;
    for (const child of known.children.get(number) ?? []) {
      if (isEpic(child)) {
        const [t, d] = count(child.number);
        total += t;
        done += d;
      } else if (child.state !== "declined") {
        total++;
        if (child.state === "done") done++;
      }
    }
    return [total, done];
  };
  const bands: Band[] = [];
  const add = (epic: BacklogItem, depth: number) => {
    const children = known.children.get(epic.number) ?? [];
    const [total, done] = count(epic.number);
    bands.push({ epic, depth, items: children.filter((child) => !isEpic(child)), total, done });
    for (const child of children) if (isEpic(child)) add(child, depth + 1);
  };
  // A parent that is not in the list, such as in another milestone, does not hide its children.
  const top = items.filter((item) => !known.items.has(item.parent));
  for (const item of top) if (isEpic(item)) add(item, 0);
  const alone = top.filter((item) => !isEpic(item));
  if (alone.length > 0) {
    const counted = alone.filter((item) => item.state !== "declined");
    bands.push({ depth: 0, items: alone, total: counted.length, done: counted.filter((item) => item.state === "done").length });
  }
  return bands;
}

export interface Place {
  item: BacklogItem;
  column: number;
  row: number;
}

export interface Drawing {
  places: Place[];
  links: { from: Place; to: Place }[];
  columns: number;
  rows: number;
}

/**
 * Places the items of a band. Items that wait for each other go from left to
 * right, each one to the right of all that it waits for. The others fill the
 * rows below them. A link that follows from other links is left out.
 */
export function draw(items: BacklogItem[], width: number): Drawing {
  const here = new Map(items.map((item) => [item.number, item]));
  const before = (item: BacklogItem) => [...item.openBlockers, ...item.finishedBlockers].filter((number) => here.has(number));
  const linked = new Set<string>();
  for (const item of items) {
    for (const number of before(item)) {
      linked.add(number);
      linked.add(item.number);
    }
  }
  const columns = new Map<string, number>();
  const column = (item: BacklogItem): number => {
    const known = columns.get(item.number);
    if (known !== undefined) return known;
    columns.set(item.number, 0); // the database refuses circles; a wrong answer must not hang the page
    const n = Math.max(-1, ...before(item).map((number) => column(here.get(number)!))) + 1;
    columns.set(item.number, n);
    return n;
  };
  const chain = items.filter((item) => linked.has(item.number));
  const last = Math.max(-1, ...chain.map(column));
  const after = new Map<string, BacklogItem[]>();
  for (const item of chain) for (const number of before(item)) after.set(number, [...(after.get(number) ?? []), item]);
  // As close as possible to what waits for it: short arrows, and no long first column.
  for (const item of [...chain].sort((a, b) => column(b) - column(a))) {
    const next = (after.get(item.number) ?? []).map(column);
    if (next.length > 0) columns.set(item.number, Math.max(column(item), Math.min(...next) - 1));
  }
  const placed = new Map<string, Place>();
  let rows = 0;
  const settle = (n: number, neighbours: (item: BacklogItem) => string[]) => {
    // Beside those that it is linked to, so that fewer arrows cross.
    const height = (item: BacklogItem) => {
      const at = neighbours(item).flatMap((number) => placed.get(number)?.row ?? []);
      return at.length === 0 ? Infinity : at.reduce((a, b) => a + b, 0) / at.length;
    };
    const inColumn = chain.filter((item) => column(item) === n).map((item) => ({ item, height: height(item) }));
    inColumn.sort((a, b) => (a.height === b.height ? 0 : a.height - b.height));
    inColumn.forEach(({ item }, row) => placed.set(item.number, { item, column: n, row }));
    rows = Math.max(rows, inColumn.length);
  };
  for (let n = 0; n <= last; n++) settle(n, before);
  for (let n = last - 1; n >= 0; n--) settle(n, (item) => (after.get(item.number) ?? []).map((other) => other.number));
  // An arrow that follows from others says nothing new, and would run behind them.
  const reach = new Map<string, Set<string>>();
  const allBefore = (item: BacklogItem): Set<string> => {
    const known = reach.get(item.number);
    if (known) return known;
    const all = new Set<string>();
    reach.set(item.number, all);
    for (const number of before(item)) {
      all.add(number);
      for (const more of allBefore(here.get(number)!)) all.add(more);
    }
    return all;
  };
  const direct = (item: BacklogItem) => before(item).filter((number) => !before(item).some((other) => other !== number && allBefore(here.get(other)!).has(number)));
  const alone = items.filter((item) => !linked.has(item.number));
  alone.forEach((item, i) => placed.set(item.number, { item, column: i % width, row: rows + Math.floor(i / width) }));
  return {
    places: [...placed.values()],
    links: chain.flatMap((item) => direct(item).map((number) => ({ from: placed.get(number)!, to: placed.get(item.number)! }))),
    columns: Math.max(last + 1, Math.min(alone.length, width)),
    rows: rows + Math.ceil(alone.length / width),
  };
}

export interface Ranked {
  number: string;
  rank?: number;
}

/**
 * The numbers to write so that a moved item stays where it is in this order.
 * The order is that of one priority, and items without a number come last. Most
 * of the time one write is enough.
 */
export function newRanks(order: Ranked[], moved: string): { number: string; rank: number }[] {
  const i = order.findIndex((item) => item.number === moved);
  const before = order[i - 1];
  const after = order[i + 1]?.rank;
  const step = 1000;
  if (i < 0) return [];
  if (before && before.rank === undefined) {
    // Everything up to here needs a number, from the last one that has one.
    let first = i;
    while (first > 0 && order[first - 1]!.rank === undefined) first--;
    const from = order[first - 1]?.rank ?? 0;
    return order.slice(first, i + 1).map((item, n) => ({ number: item.number, rank: from + step * (n + 1) }));
  }
  const low = before?.rank ?? 0; // the database allows no number below 0
  if (after === undefined) return [{ number: moved, rank: low + step }];
  const middle = low + (after - low) / 2;
  if (low < middle && middle < after) return [{ number: moved, rank: middle }];
  // No room: those after it move on, the last one first.
  const writes = [{ number: moved, rank: before ? low + 1 : 0 }];
  for (const item of order.slice(i + 1)) {
    const rank = writes.at(-1)!.rank;
    if (item.rank === undefined || item.rank > rank) break;
    writes.push({ number: item.number, rank: rank + 1 });
  }
  return writes.reverse();
}

/** Items of the same priority, in which an order by hand counts. */
export const samePriority = (a: BacklogItem, b: BacklogItem) => (a.priority || "medium") === (b.priority || "medium");
