import { ConnectError } from "@connectrpc/connect";
import { useMemo, useState, type FormEvent } from "react";
import { useLoad, type Api } from "./api";
import type { BacklogItem, BacklogRequest, Milestone } from "./gen/tada/v1/backlog_pb";
import { BacklogMap } from "./map";
import { groupOf, groups, holdsBack, isOpen, know, newRanks, openRequests, personReasons, samePriority, type Group, type Known } from "./plan";
import { releaseAddress } from "./release";
import { RequestEntry, type SendAnswer } from "./requests";
import { plain, Text } from "./text";
import { backlogAddress, Badge, go, ItemLink, Link, mayChange, Problem, Section } from "./ui";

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
          <Link to={`${backlogAddress(repository)}?view=list`} current={list}>
            List and order
          </Link>
          {mayChange(roles) && (
            <Link to={releaseAddress(repository)} button>
              Release items
            </Link>
          )}
          {mayChange(roles) && (
            <Link to={backlogAddress(repository, "new")} button>
              New item
            </Link>
          )}
        </div>
      </div>
      {list ? <ItemList api={api} repository={repository} query={query} address={address} canChange={mayChange(roles)} /> : <MapPage api={api} repository={repository} query={query} address={address} roles={roles} />}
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
  if (milestones.length === 0 && !value) return null;
  return (
    <label>
      Milestone{" "}
      <select value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">All</option>
        {milestones.map((m) => (
          <option key={m.key} value={m.key}>
            {plain(m.title)} ({m.doneCount} of {m.itemCount} done)
          </option>
        ))}
      </select>
    </label>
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

function ItemList({ api, repository, query, address, canChange }: View & { canChange: boolean }) {
  const [error, setError] = useState<ConnectError>();
  const [busy, setBusy] = useState(false);
  const search = query.get("q") ?? "";
  const state = query.get("state") ?? "open";
  const milestone = query.get("milestone") ?? "";
  const label = query.get("label") ?? "";
  const loaded = useLoad(async () => {
    const wanted = state === "open" ? openStates : state === "all" ? [] : [state];
    const [items, milestones] = await Promise.all([
      api.backlog.listItems({ repository, search, states: wanted, milestone, labels: label ? [label] : [] }), api.backlog.listMilestones({ repository }),
    ]);
    return { items: items.items, milestones: milestones.milestones };
  }, `list ${repository} ${state} ${JSON.stringify([search, milestone, label])}`);
  const items = loaded.data?.items ?? [];
  // A move is about the neighbours, so all of them must be there.
  const canOrder = canChange && state === "open" && !search && !milestone && !label;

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
  const find = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    go(address({ q: String(form.get("q") ?? "").trim(), label: String(form.get("label") ?? "").trim() }));
  };

  return (
    <>
      <form className="filters" onSubmit={find}>
        <label>
          Search <input name="q" type="search" defaultValue={search} placeholder="in all texts" />
        </label>
        <label>
          Label <input name="label" defaultValue={label} />
        </label>
        <button type="submit">Search</button>
        <label>
          State{" "}
          <select value={state} onChange={(e) => go(address({ state: e.target.value === "open" ? "" : e.target.value }))}>
            <option value="open">All open</option>
            <option value="all">All</option>
            {states.map((s) => (
              <option key={s} value={s}>
                {s.replaceAll("_", " ")}
              </option>
            ))}
          </select>
        </label>
        <MilestoneChoice milestones={loaded.data?.milestones ?? []} value={milestone} onChange={(key) => go(address({ milestone: key }))} />
      </form>
      {error && <NotMoved error={error} />}
      {loaded.error && <Problem error={loaded.error} />}
      {loaded.data && (
        <p className="note">
          {items.length === 1 ? "1 item" : `${items.length} items`}, what should be done first at the top: by priority, then by hand.
          {canChange && !canOrder && " Remove the filters to change the order."}
        </p>
      )}
      {items.length > 0 && (
        <table>
          <thead>
            <tr>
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
                <tr key={item.number}>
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
                  <td>
                    <ItemLink repository={repository} number={item.number} title={item.title} />
                    <div className="under">
                      <Text>{[item.type, item.forPerson ? "for a person" : "", item.takenBy && `taken by ${item.takenBy}`, ...item.labels].filter(Boolean).join(" · ")}</Text>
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

function NotMoved({ error }: { error: ConnectError }) {
  return (
    <div className="warning" role="alert">
      <strong>The order was not changed as you wanted.</strong> <Text>{error.rawMessage}</Text>. The list below shows how it is now. Look at it, and move the item again if you still want to.
    </div>
  );
}
