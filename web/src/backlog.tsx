import { ConnectError } from "@connectrpc/connect";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { useLoad, type Api } from "./api";
import { BulkForm, countOf, SelectAll, SelectionBar } from "./bulk";
import { checksAddress } from "./checks";
import { types } from "./edit";
import type { BacklogItem, BacklogRequest, Milestone } from "./gen/tada/v1/backlog_pb";
import { BacklogMap } from "./map";
import { groupOf, groups, holdsBack, isOpen, know, newRanks, openRequests, personReasons, samePriority, type Group, type Known } from "./plan";
import { releaseAddress } from "./release";
import { RequestEntry, type SendAnswer } from "./requests";
import { chosen, Combo, milestoneOptions, Several, useNames, type Names, type Option } from "./suggest";
import { plain, Text } from "./text";
import { backlogAddress, Badge, go, isNumber, ItemLink, Link, mayChange, Problem, Section } from "./ui";

/** The ids of items whose change nobody has decided about. */
export async function undecidedItems(api: Api): Promise<string[]> {
  const found: string[] = [];
  for (let before = ""; ; ) {
    const { runs, more } = await api.overview.listRuns({ before, undecided: true });
    // A run without a model cannot be approved, so nobody is waited for.
    found.push(...runs.filter((run) => !run.madeUp).map((run) => run.workItemId));
    before = runs.at(-1)?.id ?? "";
    if (!more || !before) return found;
  }
}

export function BacklogPage({ api, repository, query, roles }: { api: Api; repository: string; query: URLSearchParams; roles: string[] }) {
  const list = query.get("view") === "list";
  const mine = list && query.has("mine");
  const address = (change: Record<string, string>) => {
    const next = new URLSearchParams(query);
    for (const [name, value] of Object.entries(change)) value ? next.set(name, value) : next.delete(name);
    return `${backlogAddress(repository)}${next.size > 0 ? `?${next}` : ""}`;
  };
  return (
    <>
      <div className="title">
        <h1>
          Backlog of <Text>{repository}</Text>
        </h1>
        <div className="choices">
          <Link to={backlogAddress(repository)} current={!list}>
            Map
          </Link>
          <Link to={`${backlogAddress(repository)}?view=list`} current={list && !mine}>
            List and order
          </Link>
          <Link to={`${backlogAddress(repository)}?view=list&mine=1`} current={mine}>
            My work
          </Link>
          {mayChange(roles) && (
            <Link to={releaseAddress(repository)} button>
              Release items
            </Link>
          )}
          <Link to={backlogAddress(repository, "reviews")} button>
            Reviews
          </Link>
          <Link to={checksAddress(repository)} button>
            What tada can check
          </Link>
          {mayChange(roles) && (
            <Link to={backlogAddress(repository, "new")} button>
              New item
            </Link>
          )}
        </div>
      </div>
      {list ? <ItemList key={repository} api={api} repository={repository} query={query} address={address} canChange={mayChange(roles)} /> : <MapPage api={api} repository={repository} query={query} address={address} roles={roles} />}
    </>
  );
}

interface View {
  api: Api;
  repository: string;
  query: URLSearchParams;
  address: (change: Record<string, string>) => string;
}

function MapPage({ api, repository, query, address, roles }: View & { roles: string[] }) {
  const [saving, setSaving] = useState(false);
  const [refusal, setRefusal] = useState<ConnectError>();
  const { data, error, loading, reload } = useLoad(async () => {
    const [items, requests, milestones, undecided] = await Promise.all([
      api.backlog.listItems({ repository }), api.backlog.listRequests({ repository }), api.backlog.listMilestones({ repository }), undecidedItems(api),
    ]);
    return { items: items.items, requests: openRequests(requests.requests), milestones: milestones.milestones, known: know(items.items, undecided) };
  }, `map ${repository}`);
  const milestone = query.get("milestone") ?? "";
  const finished = query.has("finished");
  const items = useMemo(() => (data ? data.items.filter((item) => !milestone || item.milestone === milestone) : []), [data, milestone]);
  if (!data) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  const answer = (request: BacklogRequest): SendAnswer => async (reply, reason) => {
    setSaving(true);
    setRefusal(undefined);
    try {
      await api.backlog.answerRequest({ repository, number: request.number, version: request.version, answer: reply, reason });
      return true;
    } catch (e) {
      setRefusal(ConnectError.from(e));
      return false;
    } finally {
      setSaving(false);
      reload(); // also after a refusal: the page then shows what is true now
    }
  };
  // A request that holds back an item is answered on the page of that item.
  const alone = data.requests.filter((request) => request.waiting.length === 0);
  return (
    <>
      {error && <Problem error={error} />}
      {refusal && <Problem error={refusal} />}
      {alone.length > 0 && (
        <Section title={`Requests that hold back no item: ${alone.length}`}>
          <ul className="rows">
            {alone.map((request) => (
              <RequestEntry key={request.number} repository={repository} request={request} roles={roles} busy={saving || loading} onAnswer={mayChange(roles) ? answer(request) : undefined} />
            ))}
          </ul>
        </Section>
      )}
      <div className="filters">
        <MilestoneChoice milestones={data.milestones} value={milestone} onChange={(key) => go(address({ milestone: key }))} />
        <label className="check">
          <input type="checkbox" checked={finished} onChange={() => go(address({ finished: finished ? "" : "1" }))} /> Show finished items
        </label>
        <button onClick={reload} disabled={loading}>
          Refresh
        </button>
      </div>
      {items.length === 0 ? (
        <p className="note">There are no items{milestone && " in this milestone"} yet.</p>
      ) : (
        <>
          <Counts items={items} known={data.known} />
          <WaitsForPerson repository={repository} items={items} requests={data.requests.filter((request) => request.waiting.length > 0)} known={data.known} />
          <HoldsBack repository={repository} items={items} known={data.known} />
          <BacklogMap repository={repository} items={items} known={data.known} finished={finished} canChange={mayChange(roles)} />
        </>
      )}
    </>
  );
}

function MilestoneChoice({ milestones, value, onChange }: { milestones: Milestone[]; value: string; onChange: (key: string) => void }) {
  const [text, setText] = useState("");
  if (milestones.length === 0 && !value) return null;
  // Here an archived one can be looked at too.
  const options = milestoneOptions(milestones).map((option) => ({ ...option, old: false }));
  return (
    <Several
      single name="Milestone" kind="known" field={{ ...chosen(value), text }} options={options}
      onChange={({ values: [next = ""], text }) => {
        setText(text);
        if (next !== value) onChange(next);
      }}
    />
  );
}

/** Epics are left out: they are the sum of their items. */
function Counts({ items, known }: { items: BacklogItem[]; known: Known }) {
  const counts = new Map<Group, number>();
  for (const item of items) {
    if (known.children.has(item.number)) continue;
    const group = groupOf(item, known);
    counts.set(group, (counts.get(group) ?? 0) + 1);
  }
  return (
    <dl className="facts counts">
      {(Object.keys(groups) as Group[]).filter((group) => group !== "declined" || counts.has(group)).map((group) => (
        <div key={group}>
          <dt>
            <span className={`dot ${group}`} /> {groups[group]}
          </dt>
          <dd>{counts.get(group) ?? 0}</dd>
        </div>
      ))}
    </dl>
  );
}

function WaitsForPerson({ repository, items, requests, known }: { repository: string; items: BacklogItem[]; requests: BacklogRequest[]; known: Known }) {
  const waiting = items.map((item) => ({ item, reasons: personReasons(item, known) })).filter(({ reasons }) => reasons.length > 0);
  return (
    <Section title={`Waits for a person: ${waiting.length + requests.length}`}>
      {waiting.length + requests.length === 0 && <p className="note">Nothing.</p>}
      <ul className="rows">
        {requests.map((request) => (
          <li key={request.number}>
            Request {request.number}: <Text>{request.question}</Text>
            <span className="under">
              {request.answer === "" ? "nobody has answered" : <Text>{`the answer is ${request.answer}: change or decline what waits`}</Text>}
              . It holds back{" "}
              {request.waiting.map((number, i) => (
                <span key={number}>
                  {i > 0 && ", "}
                  <ItemLink repository={repository} number={number} />
                </span>
              ))}
            </span>
          </li>
        ))}
        {waiting.map(({ item, reasons }) => (
          <li key={item.number}>
            <ItemLink repository={repository} number={item.number} title={item.title} />
            <span className="under">
              <Text>{reasons.join(", ")}</Text>
            </span>
          </li>
        ))}
      </ul>
    </Section>
  );
}

function HoldsBack({ repository, items, known }: { repository: string; items: BacklogItem[]; known: Known }) {
  const all = useMemo(() => holdsBack(items), [items]);
  if (all.length === 0) return null;
  const most = 5;
  return (
    <Section title="What frees the most" note="These items are not blocked themselves, and others wait for them, also through items in between.">
      <ul className="rows">
        {all.slice(0, most).map(({ item, waiting }) => (
          <li key={item.number}>
            <ItemLink repository={repository} number={item.number} title={item.title} />
            <span className="under">
              {groups[groupOf(item, known)]}. Holds back {waiting.length}:{" "}
              {waiting.map((number, i) => (
                <span key={number}>
                  {i > 0 && ", "}
                  <ItemLink repository={repository} number={number} />
                </span>
              ))}
            </span>
          </li>
        ))}
      </ul>
      {all.length > most && <p className="note">And {all.length - most} more, each on the map.</p>}
    </Section>
  );
}

const states = ["draft", "needs_info", "ready", "in_progress", "needs_person", "done", "declined"];
const openStates = states.slice(0, 5);

const priorities = ["high", "medium", "low"];
/** Not states: they follow from what an item waits for. */
const begins: Record<string, string> = { ready: "Can begin", blocked: "Blocked" };

/** The filters in the address, by the names that they have there. */
const filterNames = ["mine", "q", "state", "milestone", "label", "assignee", "taken", "type", "priority", "work"] as const;
type Filters = Record<(typeof filterNames)[number], string>;

function readFilters(query: URLSearchParams): Filters {
  const filters = Object.fromEntries(filterNames.map((name) => [name, query.get(name) ?? ""])) as Filters;
  if (filters.state === "open") filters.state = "";
  if (!Object.hasOwn(begins, filters.work)) filters.work = "";
  return filters;
}

/** The active filters, as a person reads them. */
function describe(filters: Filters, milestones: Milestone[]) {
  const texts: Filters = {
    mine: "My work", q: `Search: ${filters.q}`, state: `State: ${filters.state.replaceAll("_", " ")}`, milestone: `Milestone: ${milestones.find((m) => m.key === filters.milestone)?.title ?? filters.milestone}`,
    label: `Label: ${filters.label}`, assignee: `Assigned to: ${filters.assignee}`, taken: `Taken by: ${filters.taken}`, type: `Type: ${filters.type}`, priority: `Priority: ${filters.priority}`, work: begins[filters.work] ?? "",
  };
  return filterNames.filter((name) => filters[name]).map((name) => ({ name, text: plain(texts[name]) }));
}

function ItemList({ api, repository, query, address, canChange }: View & { canChange: boolean }) {
  const [error, setError] = useState<ConnectError>();
  const [busy, setBusy] = useState(false);
  const filters = readFilters(query);
  // Apart from the items, so that the choice stays while they load.
  const milestones = useLoad(async () => (await api.backlog.listMilestones({ repository })).milestones, `milestones ${repository}`);
  const loaded = useLoad(async () => {
    const { q, state, milestone, label, assignee, taken, type, priority, work, mine } = filters;
    const { items } = await api.backlog.listItems({
      repository, search: q, states: state === "" ? openStates : state === "all" ? [] : [state], milestone, labels: label ? [label] : [], assignee, takenBy: taken,
      types: type ? [type] : [], priorities: priority ? [priority] : [], onlyReady: work === "ready", onlyBlocked: work === "blocked", onlyMine: mine !== "",
    });
    return items;
  }, `list ${repository} ${JSON.stringify(filters)}`);
  const items = loaded.data ?? [];
  const { names, error: noNames, ask } = useNames(api, repository);
  const active = describe(filters, milestones.data ?? []);
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [changing, setChanging] = useState(false);
  const [changed, setChanged] = useState(0);
  const form = useRef<HTMLHeadingElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const all = useRef<HTMLInputElement>(null);
  const done = useRef<HTMLParagraphElement>(null);
  // Only what the list shows is changed: nobody changes what they do not see.
  const chosenItems = items.filter((item) => selected.has(item.number));
  const select = (numbers: Iterable<string>) => {
    setChanged(0);
    setSelected(new Set(numbers));
  };
  useEffect(() => {
    if (changed > 0) done.current?.focus();
  }, [changed]);
  // A move is about the neighbours, so all of them must be there.
  const canOrder = canChange && active.length === 0;

  const move = async (item: BacklogItem, to: (at: number, last: number) => number) => {
    const group = items.filter((other) => samePriority(item, other));
    const at = group.indexOf(item);
    const order = group.toSpliced(at, 1).toSpliced(to(at, group.length - 1), 0, item);
    setBusy(true);
    setError(undefined);
    try {
      for (const { number, rank } of newRanks(order, item.number)) {
        const version = items.find((other) => other.number === number)!.version;
        await api.backlog.editItems({ repository, items: [{ number, version }], change: { rank } });
      }
    } catch (e) {
      setError(ConnectError.from(e));
    } finally {
      setBusy(false);
      loaded.reload();
    }
  };

  return (
    <>
      <FilterForm filters={filters} milestones={milestones.data ?? []} names={names} onFocus={ask} onChange={(change) => go(address(change))} onItem={(number) => go(backlogAddress(repository, number))} />
      {noNames && <Problem error={noNames} />}
      <ActiveFilters active={active} onRemove={(names) => go(address(Object.fromEntries(names.map((name) => [name, ""]))))} />
      {milestones.error && <Problem error={milestones.error} />}
      {error && <NotMoved error={error} />}
      {loaded.error && <Problem error={loaded.error} />}
      <p className="note" role="status">
        {!loaded.data ? !loaded.error && "Loading" : items.length === 0 ? nothing(active.map(({ name }) => name)) : (
          <>
            {countOf(items.length)}, what should be done first at the top: by priority, then by hand.
            {canChange && !canOrder && " Remove the filters to change the order."}
          </>
        )}
      </p>
      <p ref={done} className="note" role="status" tabIndex={-1}>
        {changed > 0 && `${countOf(changed)} ${changed === 1 ? "was" : "were"} changed.`}
      </p>
      {canChange && changing && (
        <BulkForm
          api={api} repository={repository} items={chosenItems} milestones={milestones.data ?? []} names={names} busy={busy || loaded.loading} heading={form} onShow={loaded.reload}
          onKeep={(kept) => select(kept.map((item) => item.number))}
          onSaved={(count) => {
            setChanging(false);
            setSelected(new Set());
            setChanged(count);
            loaded.reload();
          }}
          onClose={() => {
            setChanging(false);
            (opener.current ?? all.current)?.focus();
          }}
        />
      )}
      {canChange && (
        <SelectionBar
          count={chosenItems.length} hidden={loaded.data ? selected.size - chosenItems.length : 0} button={opener}
          onOpen={() => {
            ask();
            setChanged(0);
            setChanging(true);
            form.current?.focus(); // when it is open already
          }}
          onClear={() => {
            select([]);
            all.current?.focus();
          }}
        />
      )}
      {items.length > 0 && (
        <table>
          <thead>
            <tr>
              {canChange && (
                <th className="select">
                  <SelectAll count={chosenItems.length} all={items.length} box={all} onChange={(on) => select(on ? items.map((item) => item.number) : [])} />
                </th>
              )}
              {canOrder && <th>Order</th>}
              <th>Item</th>
              <th>State</th>
              <th>Priority</th>
              <th>Epic</th>
              <th className="number">Criteria met</th>
            </tr>
          </thead>
          <tbody>
            {items.map((item, i) => {
              const first = !items[i - 1] || !samePriority(items[i - 1]!, item);
              const last = !items[i + 1] || !samePriority(items[i + 1]!, item);
              const wait = busy || loaded.loading;
              return (
                <tr key={item.number} className={selected.has(item.number) ? "selected" : undefined}>
                  {canChange && (
                    <td className="select">
                      <input
                        type="checkbox" aria-label={plain(`Select ${item.number} ${item.title}`)} checked={selected.has(item.number)}
                        onChange={(e) => select(e.target.checked ? [...selected, item.number] : [...selected].filter((number) => number !== item.number))}
                      />
                    </td>
                  )}
                  {canOrder && (
                    <td className="moves">
                      <button aria-label={`Move ${plain(item.number)} up`} disabled={first || wait} onClick={() => void move(item, (at) => at - 1)}>
                        ↑
                      </button>
                      <button aria-label={`Move ${plain(item.number)} down`} disabled={last || wait} onClick={() => void move(item, (at) => at + 1)}>
                        ↓
                      </button>
                      <button aria-label={`Move ${plain(item.number)} to the top`} disabled={first || wait} onClick={() => void move(item, () => 0)}>
                        ⤒
                      </button>
                    </td>
                  )}
                  <td className="item-title">
                    <ItemLink repository={repository} number={item.number} title={item.title} />
                    <div className="under">
                      <Text>{[item.type, item.forPerson ? "for a person" : "", item.takenBy && `taken by ${item.takenBy}`, item.assignees.length > 0 && `assigned to ${item.assignees.join(", ")}`, ...item.labels].filter(Boolean).join(" · ")}</Text>
                    </div>
                  </td>
                  <td>
                    <Badge>{item.state}</Badge>
                    {item.blocked && isOpen(item) && (
                      <div className="under">
                        <Text>{`waits for ${[...item.openBlockers, ...item.openRequests.map((n) => `request ${n}`)].join(", ")}`}</Text>
                      </div>
                    )}
                  </td>
                  <td>{item.priority ? <Text>{item.priority}</Text> : <span className="note">medium, not set</span>}</td>
                  <td className="nowrap">{item.parent && <ItemLink repository={repository} number={item.parent} />}</td>
                  <td className="number">{item.acceptanceCriteriaCount > 0 && `${item.acceptanceCriteriaMet} of ${item.acceptanceCriteriaCount}`}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
    </>
  );
}

function nothing(active: string[]): string {
  if (active.length === 0) return "There are no open items.";
  if (active.length === 1 && active[0] === "mine") return "You have taken no open item, and none is assigned to you.";
  return "No item fits all the filters.";
}

/** A choice counts at once, and takes along what stands in the fields. */
function FilterForm({ filters, milestones, names, onFocus, onChange, onItem }: { filters: Filters; milestones: Milestone[]; names: Names; onFocus: () => void; onChange: (change: Record<string, string>) => void; onItem: (number: string) => void }) {
  const form = useRef<HTMLFormElement>(null);
  const apply = (change: Record<string, string> = {}) => {
    const fields = new FormData(form.current!);
    const read = (name: string) => [name, String(fields.get(name) ?? "").trim()];
    onChange({ ...Object.fromEntries(["q", "label", "assignee", "taken"].map(read)), ...change });
  };
  const choice = (name: "state" | "type" | "priority" | "work", title: string, all: string, options: [string, string][]) => (
    <label>
      {title}{" "}
      <select value={filters[name]} onChange={(e) => apply({ [name]: e.target.value })}>
        <option value="">{all}</option>
        {/* The address can have any text. */}
        {filters[name] && !options.some(([value]) => value === filters[name]) && <option value={filters[name]}>{plain(filters[name])}</option>}
        {options.map(([value, text]) => (
          <option key={value} value={value}>
            {text}
          </option>
        ))}
      </select>
    </label>
  );
  const same = (values: string[]) => values.map((value): [string, string] => [value, value.replaceAll("_", " ")]);
  return (
    <form
      ref={form}
      className="filter-form"
      onFocus={onFocus}
      onSubmit={(e) => {
        e.preventDefault();
        apply();
      }}
    >
      <div className="filters">
        <TextFilter title="Search" name="q" type="search" value={filters.q} placeholder="in all texts" options={names.items.filter(({ value }) => isNumber(value))} onPick={onItem} />
        <button type="submit">Search</button>
        {choice("state", "State", "All open", [["all", "All"], ...same(states)])}
      </div>
      <details>
        <summary>More filters</summary>
        <div className="filters">
          <MilestoneChoice milestones={milestones} value={filters.milestone} onChange={(milestone) => apply({ milestone })} />
          {choice("type", "Type", "All", same(types))}
          {choice("priority", "Priority", "All", same(priorities))}
          {choice("work", "Can begin or blocked", "All", Object.entries(begins))}
          <TextFilter title="Label" name="label" value={filters.label} options={names.labels} onPick={(label) => apply({ label })} />
          <TextFilter title="Assigned to" name="assignee" value={filters.assignee} placeholder="login" options={names.assignees} onPick={(assignee) => apply({ assignee })} />
          <TextFilter title="Taken by" name="taken" value={filters.taken} placeholder="login, or tada" options={names.takers} onPick={(taken) => apply({ taken })} />
          <button type="submit">Apply</button>
        </div>
      </details>
    </form>
  );
}

/** A text counts when the form is sent, a suggestion at once. It follows the address when a filter is removed. */
function TextFilter({ title, name, value, type, placeholder, options, onPick }: { title: string; name: string; value: string; type?: string; placeholder?: string; options: Option[]; onPick: (value: string) => void }) {
  const id = useId();
  const [text, setText] = useState(value);
  useEffect(() => setText(value), [value]);
  return (
    <span>
      <label htmlFor={id}>{title}</label>{" "}
      <Combo
        id={id} name={name} type={type} placeholder={placeholder} text={text} onText={setText} options={options}
        onPick={({ value }) => {
          setText(value);
          onPick(value);
        }}
      />
    </span>
  );
}

type FilterName = (typeof filterNames)[number];

function ActiveFilters({ active, onRemove }: { active: { name: FilterName; text: string }[]; onRemove: (names: FilterName[]) => void }) {
  const line = useRef<HTMLDivElement>(null);
  const removed = useRef(-1);
  const shown = active.map(({ name }) => name).join();
  // The button that was used is gone: whoever uses the keyboard goes on from the next one.
  useEffect(() => {
    if (removed.current < 0) return;
    const buttons = line.current!.querySelectorAll("button");
    (buttons[Math.min(removed.current, active.length - 1)] ?? line.current!).focus();
    removed.current = -1;
  }, [shown]);
  const remove = (names: FilterName[], at: number) => {
    removed.current = at;
    onRemove(names);
  };
  return (
    <div className="active-filters" role="group" aria-label="Active filters" tabIndex={-1} ref={line}>
      {active.length > 0 && <span className="note">Filters:</span>}
      {active.map(({ name, text }, i) => (
        <button key={name} type="button" aria-label={`Remove the filter ${text}`} onClick={() => remove([name], i)}>
          {text} ×
        </button>
      ))}
      {active.length > 0 && (
        <button type="button" className="remove-all" onClick={() => remove(active.map(({ name }) => name), 0)}>
          Remove all
        </button>
      )}
    </div>
  );
}

function NotMoved({ error }: { error: ConnectError }) {
  return (
    <div className="warning" role="alert">
      <strong>The order was not changed as you wanted.</strong> <Text>{error.rawMessage}</Text>. The list below shows how it is now. Look at it, and move the item again if you still want to.
    </div>
  );
}
