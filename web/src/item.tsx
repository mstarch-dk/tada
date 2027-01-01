import { ConnectError } from "@connectrpc/connect";
import { useRef, useState, type FormEvent, type ReactNode } from "react";
import { useLoad, type Api } from "./api";
import { undecidedItems } from "./backlog";
import { Add, Buttons, Choice, Entries, Field, isTooLate, lines, listChange, Overtaken, priorities, TextEditor, types, type Change, type Save } from "./edit";
import type { BacklogItem, BacklogItemDetails, BacklogRequest, Criterion, HistoryEntry, ItemWork, Milestone } from "./gen/tada/v1/backlog_pb";
import type { Person } from "./gen/tada/v1/auth_pb";
import { fieldName, History } from "./history";
import { Created, newItemAddress, origins, type Origin } from "./newitem";
import { isOpen, know, personReasons } from "./plan";
import { planAddress } from "./planpage";
import { QuickAdd } from "./quickadd";
import { Proposals } from "./proposals";
import { Note } from "./markdown";
import { ModeControl } from "./mode";
import { AskersControl, ReviewControl } from "./review";
import { releaseAddress } from "./release";
import { RequestEntry, type SendAnswer } from "./requests";
import { chosen, milestoneOptions, NoNames, Several, useNames, valueIn, valuesOf, type Names } from "./suggest";
import { Block, plain, Text } from "./text";
import { backlogAddress, Badge, euro, ItemLink, Link, mayChange, Problem, Section, Time } from "./ui";

interface Refusal {
  error: ConnectError;
  /** What others changed since this page was loaded. */
  since: HistoryEntry[];
}

/** What a part of the page needs to change something. No save: this person may only read. */
interface Editable {
  item: BacklogItem;
  save?: Save;
  busy: boolean;
}

/** What the fields with suggestions need. */
interface Suggests {
  names: Names;
  noNames?: ConnectError;
  /** Loads the names, when somebody goes into such a field. */
  ask: () => void;
}

export function ItemPage({ api, repository, number, person }: { api: Api; repository: string; number: string; person: Person }) {
  const loaded = useLoad(async () => {
    // The history first: what comes between the two shows up as news, and is not missed.
    const history = await api.backlog.getItemHistory({ repository, number });
    const [item, milestones, undecided] = await Promise.all([api.backlog.getItem({ repository, number }), api.backlog.listMilestones({ repository }), undecidedItems(api)]);
    return { details: item.details!, history: history.entries, milestones: milestones.milestones, undecided };
  }, `item ${repository} ${number}`);
  // Loading again can fail. What a person is writing must not go with the page.
  const last = useRef(loaded.data);
  if (loaded.data) last.current = loaded.data;
  const data = loaded.data ?? last.current;

  const [saving, setSaving] = useState(false);
  const [refusal, setRefusal] = useState<Refusal>();
  const [adding, setAdding] = useState(false);
  const { names, error: noNames, ask } = useNames(api, repository);
  if (!data?.details.item) return loaded.error ? <Problem error={loaded.error} /> : <p className="note">Loading</p>;
  const { details, history, milestones } = data;
  const item = details.item!;
  const busy = saving || loaded.loading;

  const write = async (send: (version: number) => Promise<unknown>) => {
    setSaving(true);
    setRefusal(undefined);
    try {
      await send(item.version);
      loaded.reload();
      return true;
    } catch (e) {
      const error = ConnectError.from(e);
      const now = isTooLate(error) ? await api.backlog.getItemHistory({ repository, number }).then((answer) => answer.entries, () => []) : [];
      setRefusal({ error, since: now.slice(history.length) });
      return false;
    } finally {
      setSaving(false);
    }
  };
  const save: Save | undefined = mayChange(person.roles) ? (change) => write((version) => api.backlog.editItems({ repository, items: [{ number, version }], change })) : undefined;
  const take = (takeOver: boolean) => write((version) => api.backlog.takeItem({ repository, number, version, takeOver }));
  const answer = (request: BacklogRequest): SendAnswer => (reply, reason) => write(() => api.backlog.answerRequest({ repository, number: request.number, version: request.version, answer: reply, reason }));
  const endRelease = () => void write((version) => api.release.endRelease({ repository, number, version }));
  const releasable = !item.released && !item.forPerson && !["in_progress", "done", "declined"].includes(item.state);
  const part: Editable = { item, save, busy };
  const suggests: Suggests = { names, noNames, ask };
  const reasons = personReasons(item, know([item], data.undecided));

  return (
    <>
      <p className="note">
        <Link to={backlogAddress(repository)}>
          Backlog of <Text>{repository}</Text>
        </Link>
      </p>
      <Title {...part}>
        {save && !adding && <button onClick={() => setAdding(true)}>Add several sub-tasks</button>}
        {save &&
          (Object.keys(origins) as Origin["as"][])
            .filter((as) => as !== "blocks" || isOpen(item))
            .map((as) => (
              <Link key={as} to={newItemAddress(repository, as, number)} button>
                {origins[as].add}
              </Link>
            ))}
        {item.labels.includes("plan") && <Link to={planAddress(repository, number)}>Faults, changes and approval of the plan</Link>}
        {save && releasable && (
          <Link to={releaseAddress(repository, [number])} button>
            Release to tada
          </Link>
        )}
        {save && item.released && (
          <button onClick={endRelease} disabled={busy}>
            Take the release back
          </button>
        )}
        <button onClick={loaded.reload} disabled={busy}>
          Refresh
        </button>
      </Title>
      {loaded.error && <Problem error={loaded.error} />}
      {refusal && <Refused refusal={refusal} busy={busy} onShow={() => (setRefusal(undefined), loaded.reload())} onClose={() => setRefusal(undefined)} />}
      <Created api={api} repository={repository} details={details} canChange={save !== undefined} busy={busy} onLinked={loaded.reload} />
      {save && adding && <QuickAdd api={api} repository={repository} parent={item} milestones={milestones} onCreated={loaded.reload} onClose={() => setAdding(false)} />}
      <Facts {...part} {...suggests} details={details} milestones={milestones} mode={<ModeControl api={api} repository={repository} number={number} version={item.version} mode={item.releaseMode} roles={person.roles} busy={busy} onChanged={loaded.reload} />} review={<ReviewControl api={api} repository={repository} number={number} version={item.version} review={item.review} chosen={item.reviewPolicy} roles={person.roles} busy={busy} onChanged={loaded.reload} />} askers={<AskersControl api={api} repository={repository} number={number} version={item.version} chosen={item.reviewAskers} roles={person.roles} busy={busy} onChanged={loaded.reload} />} />
      {reasons.length > 0 && (
        <p className="warning">
          Waits for a person: <Text>{reasons.join(", ")}</Text>
        </p>
      )}
      {item.declineReason && (
        <Section title="Why it was declined">
          <Block>{item.declineReason}</Block>
        </Section>
      )}
      <SimilarItems repository={repository} details={details} />
      {save && <State {...part} save={save} take={take} login={person.login} />}
      <LongText {...part} title="Description" value={details.description} change={(description) => ({ description })} />
      <Checklist {...part} title="Acceptance criteria" list={details.acceptanceCriteria} change={(acceptanceCriteria) => ({ acceptanceCriteria })}>
        {save && isOpen(item) && (
          <Proposals api={api} repository={repository} about={() => ({ number })} reads="the title, the description, the criteria and the epic, as they are saved" busy={busy} onTake={(text) => save({ acceptanceCriteria: { add: [text] } })} />
        )}
      </Checklist>
      <Checklist {...part} title="Definition of done" list={details.definitionOfDone} change={(definitionOfDone) => ({ definitionOfDone })} />
      <Links {...part} {...suggests} repository={repository} details={details} />
      <Requests {...part} repository={repository} details={details} roles={person.roles} onAnswer={save && answer} />
      <LongText {...part} title="Plan" value={details.plan} change={(set) => ({ plan: { set } })} />
      <LongText {...part} title="Notes" value={details.notes} change={(set) => ({ notes: { set } })} />
      <LongText {...part} title="Final summary" value={details.finalSummary} change={(set) => ({ finalSummary: { set } })} />
      <ClosingNotes details={details} />
      <Questions {...part} details={details} />
      <Comments {...part} details={details} />
      <References {...part} details={details} />
      <Work work={details.work} />
      <History entries={history} />
    </>
  );
}

/** Why nothing was saved. It stays in view, wherever on the page the person was. */
function Refused({ refusal: { error, since }, busy, onShow, onClose }: { refusal: Refusal; busy: boolean; onShow: () => void; onClose: () => void }) {
  if (!isTooLate(error)) {
    return (
      <div className="warning stays">
        <strong>Nothing was saved.</strong> <Problem error={error} />
        <button onClick={onClose}>Close</button>
      </div>
    );
  }
  const who = [...new Set(since.map((entry) => entry.changedBy))];
  return (
    <div className="warning stays" role="alert">
      <strong>Somebody was faster, so nothing was saved.</strong> The item was changed after you opened this page. What you wrote is still here.
      {who.length > 0 && (
        <ul>
          {who.map((name) => (
            <li key={name}>
              Changed by <Text>{name}</Text>: <Text>{[...new Set(since.filter((entry) => entry.changedBy === name).map((entry) => fieldName(entry.field)))].join(", ")}</Text>
            </li>
          ))}
        </ul>
      )}
      <p>Look at the item as it is now. Then save again if you still want to.</p>
      <button className="primary" onClick={onShow} disabled={busy}>
        Show it as it is now
      </button>
    </div>
  );
}

function Title({ item, save, busy, children }: Editable & { children: ReactNode }) {
  const [editing, setEditing] = useState(false);
  return (
    <>
      <div className="title">
        <h1>
          <span className="note">
            <Text>{item.number}</Text>
          </span>{" "}
          <Text>{item.title}</Text>
        </h1>
        <div className="choices">
          {save && !editing && <button onClick={() => setEditing(true)}>Change the title</button>}
          {children}
        </div>
      </div>
      {editing && save && <TextEditor name="Title" rows={2} stored={item.title} busy={busy} onSave={(title) => save({ title: title.replaceAll("\n", " ") })} onClose={() => setEditing(false)} />}
    </>
  );
}

function Facts({ item, save, busy, details, milestones, mode, review, askers, ...suggests }: Editable & Suggests & { details: BacklogItemDetails; milestones: Milestone[]; mode: ReactNode; review: ReactNode; askers: ReactNode }) {
  const [editing, setEditing] = useState(false);
  const milestone = milestones.find((m) => m.key === item.milestone);
  const notSet = <span className="note">not set</span>;
  return (
    <section>
      <div className="section-title">
        <h2>Facts</h2>
        {save && !editing && <button onClick={() => setEditing(true)}>Edit</button>}
      </div>
      <dl className="plain-facts">
        <Field name="State">
          <Badge>{item.state}</Badge> {item.blocked && <Badge>blocked</Badge>} {item.released && <Badge>released to tada</Badge>}
        </Field>
        <Field name="Type">{item.type ? <Text>{item.type}</Text> : notSet}</Field>
        <Field name="Priority">{item.priority ? <Text>{item.priority}</Text> : <span className="note">medium, not set</span>}</Field>
        <Field name="Order by hand">{item.rank ?? notSet}</Field>
        <Field name="Milestone">{item.milestone ? <Text>{milestone?.title ?? item.milestone}</Text> : notSet}</Field>
        <Field name="Due">{item.dueDate ? <Text>{item.dueDate}</Text> : notSet}</Field>
        <Field name="Who can do it">{item.forPerson ? "only a person" : "a person or tada"}</Field>
        <Field name="Who may read it">{item.public ? "everybody: tada may show it on GitHub" : "the people of tada"}</Field>
        <Field name="Assigned to">{item.assignees.length > 0 ? <Text>{item.assignees.join(", ")}</Text> : "nobody"}</Field>
        <Field name="Taken by">
          {item.takenBy ? (
            <>
              <Text>{item.takenBy}</Text>, <Time at={item.takenAt} />
            </>
          ) : (
            "nobody"
          )}
        </Field>
        <Field name="Labels">{item.labels.length > 0 ? <Text>{item.labels.join(", ")}</Text> : "none"}</Field>
        <Field name="Cost of the models">{euro(details.work?.costMicroeuro ?? 0n)}</Field>
        {(details.work?.planningCostMicroeuro ?? 0n) > 0n && <Field name="Cost of planning it">{euro(details.work!.planningCostMicroeuro)}</Field>}
        {item.released && (
          <Field name="Release">
            <Text>{item.releaseType.replaceAll("_", " ")}</Text>
          </Field>
        )}
        {item.released && <Field name="Mode">{mode}</Field>}
        {isOpen(item) && !item.forPerson && <Field name="Review">{review}</Field>}
        {isOpen(item) && !item.forPerson && <Field name="Who may ask for a review">{askers}</Field>}
        {details.sourceUrl && (
          <Field name="From">
            <Text>{details.sourceUrl}</Text>
          </Field>
        )}
        <Field name="Created">
          <Time at={item.createdAt} />
        </Field>
        <Field name="Changed">
          <Time at={item.updatedAt} /> <span className="note">version {item.version}</span>
        </Field>
      </dl>
      {editing && save && <FactsEditor item={item} save={save} busy={busy} {...suggests} milestones={milestones} onClose={() => setEditing(false)} />}
    </section>
  );
}

const factsOf = (item: BacklogItem) => ({
  type: item.type, priority: item.priority, milestone: chosen(item.milestone), dueDate: item.dueDate, rank: item.rank === undefined ? "" : String(item.rank), forPerson: item.forPerson, public: item.public,
  labels: chosen(...item.labels), assignees: chosen(...item.assignees),
});

/** Sends only what the person changed, so that it says in the history what they meant. */
function FactsEditor({ item, save, busy, milestones, names, noNames, ask, onClose }: Editable & Suggests & { save: Save; milestones: Milestone[]; onClose: () => void }) {
  const began = useRef(factsOf(item));
  const [facts, setFacts] = useState(began.current);
  const set = (change: Partial<typeof facts>) => setFacts({ ...facts, ...change });
  const phases = milestoneOptions(milestones);
  const send = async (e: FormEvent) => {
    e.preventDefault();
    const from = began.current;
    const milestone = valueIn(facts.milestone, "known", phases);
    const change: Change = {
      labels: listChange(from.labels.values, valuesOf(facts.labels, "text", names.labels)), assignees: listChange(from.assignees.values, valuesOf(facts.assignees, "text", names.people)),
      ...(facts.rank === "" && from.rank !== "" ? { clearRank: true } : facts.rank !== from.rank ? { rank: Number(facts.rank) } : {}),
    };
    for (const name of ["type", "priority", "dueDate"] as const) if (facts[name] !== from[name]) change[name] = facts[name];
    if (milestone !== valueIn(from.milestone, "known", phases)) change.milestone = milestone;
    if (facts.forPerson !== from.forPerson) change.forPerson = facts.forPerson;
    if (facts.public !== from.public) change.public = facts.public;
    if (await save(change)) onClose();
  };
  const shown = (of: typeof facts) => Object.entries(of).map(([name, value]) => `${name}: ${typeof value === "object" ? [...value.values, value.text].filter(Boolean).join(", ") : value}`).join("\n");
  return (
    <form className="confirm fields" onSubmit={(e) => void send(e)}>
      <div className="whole">
        <Overtaken began={shown(began.current)} stored={shown(factsOf(item))} />
      </div>
      <Choice name="Type" value={facts.type} options={types} empty="Not set" onChange={(type) => set({ type })} />
      <Choice name="Priority" value={facts.priority} options={priorities} empty="Not set (as medium)" onChange={(priority) => set({ priority })} />
      <Several single name="Milestone" kind="known" field={facts.milestone} options={phases} onChange={(milestone) => set({ milestone })} />
      <label>
        Due
        <input type="date" value={facts.dueDate} onChange={(e) => set({ dueDate: e.target.value })} />
      </label>
      <label>
        Order by hand <span className="note">The lowest number first, within the priority</span>
        <input type="number" step="any" min={0} value={facts.rank} onChange={(e) => set({ rank: e.target.value })} />
      </label>
      <label className="check">
        <input type="checkbox" checked={facts.forPerson} onChange={(e) => set({ forPerson: e.target.checked })} /> Only a person can do it: tada must not begin it
      </label>
      <label className="check">
        <input type="checkbox" checked={facts.public} onChange={(e) => set({ public: e.target.checked })} /> Public: everybody may read its texts, notes, questions and answers
      </label>
      <Several name="Labels" hint="Enter adds a new one" kind="text" field={facts.labels} options={names.labels} onChange={(labels) => set({ labels })} onFocus={ask} />
      <Several name="Assigned to" hint="Enter adds a new one" kind="text" field={facts.assignees} options={names.people} onChange={(assignees) => set({ assignees })} onFocus={ask} />
      <div className="whole">
        {noNames && <NoNames error={noNames} />}
        <Buttons busy={busy} unchanged={shown(facts) === shown(began.current)} onClose={onClose} />
      </div>
    </form>
  );
}

const targets: [string, string][] = [
  ["draft", "draft: nobody has decided that it is wanted"], ["needs_info", "needs info: something must be cleared up first"], ["ready", "ready: it can be done"],
  ["needs_person", "needs person: somebody must look at it"], ["done", "done"], ["declined", "declined: it will not be done"],
];

function State({ item, save, take, busy, login }: Editable & { save: Save; take: (takeOver: boolean) => Promise<boolean>; login: string }) {
  const [state, setState] = useState<string>();
  const [reason, setReason] = useState("");
  const [sure, setSure] = useState(false);
  const change = (to?: string) => {
    setState(to);
    setSure(false);
  };
  const open = item.acceptanceCriteriaCount - item.acceptanceCriteriaMet;
  const someoneElse = item.takenBy !== "" && item.takenBy !== login;
  // What the person must know before they do it anyway. api asks for the same.
  const warnings = [...(state && someoneElse ? [`Taken by ${item.takenBy}.`] : []), ...(state === "done" && open > 0 ? [`${open} acceptance ${open === 1 ? "criterion is" : "criteria are"} open.`] : [])];
  const send = async (e: FormEvent) => {
    e.preventDefault();
    const done = state === "take" ? await take(sure) : await save({ state, declineReason: state === "declined" ? reason : "", force: state === "done" && sure, takeOver: sure });
    if (done) {
      change(undefined);
      setReason("");
    }
  };
  if (state === undefined) {
    return (
      <div className="actions states">
        {isOpen(item) ? (
          <>
            {item.takenBy === "" ? (
              <button className="primary" disabled={busy} onClick={() => void take(false)}>
                Take it
              </button>
            ) : (
              someoneElse && <button onClick={() => change("take")}>Take it over</button>
            )}
            {item.state === "in_progress" && <button onClick={() => change("ready")}>Give it back</button>}
            <button onClick={() => change("done")}>Complete it</button>
            <button onClick={() => change("declined")}>Decline it</button>
            <button onClick={() => change(item.state === "draft" ? "ready" : "needs_info")}>Another state</button>
          </>
        ) : (
          <button onClick={() => change("ready")}>Open it again</button>
        )}
      </div>
    );
  }
  return (
    <section>
      <form className="fields" onSubmit={(e) => void send(e)}>
        {state !== "take" && (
          <div className="whole">
            <Choice name="New state" value={state} options={targets.filter(([key]) => key !== item.state)} onChange={change} />
          </div>
        )}
        {state === "declined" && (
          <label className="whole">
            Reason <span className="note">Others read it later</span>
            <textarea rows={3} required maxLength={2000} value={reason} onChange={(e) => setReason(e.target.value)} />
          </label>
        )}
        {warnings.length > 0 && (
          <label className="whole check">
            <input type="checkbox" checked={sure} onChange={(e) => setSure(e.target.checked)} /> <Text>{warnings.join(" ")}</Text> Do it anyway
          </label>
        )}
        <div className="whole">
          <Buttons busy={busy} unchanged={warnings.length > 0 && !sure} save={state === "take" ? "Take it over" : "Change the state"} onClose={() => change(undefined)} />
        </div>
      </form>
    </section>
  );
}

function LongText({ title, value, change, save, busy }: Editable & { title: string; value: string; change: (text: string) => Change }) {
  const [editing, setEditing] = useState(false);
  if (!value && !save) return null;
  return (
    <section>
      <div className="section-title">
        <h2>{title}</h2>
        {save && !editing && (
          <button aria-label={`Edit: ${title}`} onClick={() => setEditing(true)}>
            {value ? "Edit" : "Write"}
          </button>
        )}
      </div>
      {editing && save ? (
        <TextEditor name={title} stored={value} busy={busy} onSave={(text) => save(change(text))} onClose={() => setEditing(false)} />
      ) : (
        value && <Block>{value}</Block>
      )}
    </section>
  );
}

function Checklist({ title, list, change, save, busy, children }: Editable & { children?: ReactNode; title: string; list: Criterion[]; change: (c: { add?: string[]; remove?: number[]; check?: number[]; uncheck?: number[] }) => Change }) {
  if (list.length === 0 && !save) return null;
  return (
    <Section title={list.length > 0 ? `${title}: ${list.filter((c) => c.met).length} of ${list.length} met` : title}>
      <ul className="criteria">
        {list.map((c) => (
          <li key={c.number}>
            <label className="check">
              <input type="checkbox" checked={c.met} disabled={!save || busy} onChange={() => void save?.(change(c.met ? { uncheck: [c.number] } : { check: [c.number] }))} />
              <span className="note">{c.number}</span> <Text>{c.text}</Text>
            </label>
            {save && (
              <button className="small" aria-label={`Remove criterion ${c.number}`} disabled={busy} onClick={() => void save(change({ remove: [c.number] }))}>
                Remove
              </button>
            )}
          </li>
        ))}
      </ul>
      {save && <Add name="New criterion" busy={busy} onSave={(text) => save(change({ add: [text] }))} />}
      {children}
    </Section>
  );
}

const kinds: Record<string, string> = {
  parent: "Part of", child: "Its items", blocked_by: "Waits for", blocks: "Holds back", discovered_from: "Found while working on", led_to: "Led to", related: "Related to",
};

/** The change that adds or removes a link that this item has. The others belong to the other item. */
const linkChange: Record<string, (number: string, add: boolean) => Change> = {
  blocked_by: (number, add) => ({ blockedBy: add ? { add: [number] } : { remove: [number] } }),
  related: (number, add) => ({ related: add ? { add: [number] } : { remove: [number] } }),
  discovered_from: (number, add) => ({ discoveredFrom: add ? { add: [number] } : { remove: [number] } }),
  parent: (number, add) => ({ parent: add ? number : "" }),
};

function Links({ item, repository, details, save, busy, names, noNames, ask }: Editable & Suggests & { repository: string; details: BacklogItemDetails }) {
  const [kind, setKind] = useState("blocked_by");
  const [other, setOther] = useState(chosen());
  const add = async (e: FormEvent) => {
    e.preventDefault();
    if (await save!(linkChange[kind]!(valueIn(other, "item", names.items), true))) setOther(chosen());
  };
  return (
    <Section title="Links to other items">
      {details.links.length === 0 && <p className="note">None.</p>}
      {Object.entries(kinds).map(([key, name]) => {
        const links = details.links.filter((link) => link.kind === key);
        if (links.length === 0) return null;
        return (
          <div key={key}>
            <h3>{name}</h3>
            <ul className="rows">
              {links.map((link) => (
                <li key={link.number}>
                  <ItemLink repository={repository} number={link.number} title={link.title} /> <Badge>{link.state}</Badge>
                  {save && linkChange[key] && (
                    <button className="small" aria-label={`Remove the link to ${plain(link.number)}`} disabled={busy} onClick={() => void save(linkChange[key]!(link.number, false))}>
                      Remove
                    </button>
                  )}
                </li>
              ))}
            </ul>
          </div>
        );
      })}
      {save && (
        <form className="add-link" onSubmit={(e) => void add(e)}>
          <Choice name="New link" value={kind} options={Object.keys(linkChange).map((key): [string, string] => [key, kinds[key]!])} onChange={setKind} />
          <Several single name="Item" hint="By number or title" kind="item" field={other} options={names.items.filter(({ value }) => value !== item.number)} onChange={setOther} onFocus={ask} />
          <button type="submit" aria-label="Add the link" disabled={busy || (other.values.length === 0 && other.text.trim() === "")}>
            Add
          </button>
          {noNames && <NoNames error={noNames} />}
        </form>
      )}
    </Section>
  );
}

/** Before somebody decides about a draft. */
function SimilarItems({ repository, details }: { repository: string; details: BacklogItemDetails }) {
  if (details.similar.length === 0) return null;
  return (
    <Section title="Perhaps the same as" note="Found by the words of the titles and descriptions. Look at them before you decide about this draft.">
      <ul className="rows">
        {details.similar.map((other) => (
          <li key={other.number}>
            <ItemLink repository={repository} number={other.number} title={other.title} /> <Badge>{other.state}</Badge>
          </li>
        ))}
      </ul>
    </Section>
  );
}

function ClosingNotes({ details }: { details: BacklogItemDetails }) {
  if (details.closingNotes.length === 0) return null;
  return (
    <Section title="Closing notes of agents" note="Agents wrote them, and nobody has checked them. Each was passed on by the approval or the merge of its change. Other agents of this repository can read them, unless the repository is public and this item is not.">
      {details.closingNotes.map((note, i) => (
        <div key={i}>
          <p className="note">
            <Link to={`/runs/${note.runId}`}>Its run</Link>,{" "}
            {note.approvedBy ? (
              <>
                approved by <Text>{note.approvedBy}</Text>
              </>
            ) : (
              "passed on by the merge of its change"
            )}
            , <Time at={note.approvedAt} />
          </p>
          <Note note={note} />
        </div>
      ))}
    </Section>
  );
}

function Requests({ repository, details, busy, roles, onAnswer }: Editable & { repository: string; details: BacklogItemDetails; roles: string[]; onAnswer?: (request: BacklogRequest) => SendAnswer }) {
  if (details.requests.length === 0) return null;
  return (
    <Section title="Requests that it waits for, or waited for">
      <ul className="rows">
        {details.requests.map((request) => (
          <RequestEntry key={request.number} repository={repository} request={request} roles={roles} busy={busy} onAnswer={onAnswer?.(request)} />
        ))}
      </ul>
    </Section>
  );
}

function Questions({ details, save, busy }: Editable & { details: BacklogItemDetails }) {
  if (details.questions.length === 0 && !save) return null;
  return (
    <Section title="Questions">
      <ul className="rows">
        {details.questions.map((q) => (
          <li key={q.number}>
            <Block>{q.text}</Block>
            <span className="under">
              Question {q.number} by <Text>{q.askedBy}</Text>, <Time at={q.askedAt} />
            </span>
            {q.answer ? (
              <>
                <Block>{q.answer}</Block>
                <span className="under">
                  Answered by <Text>{q.answeredBy}</Text>, <Time at={q.answeredAt} />
                </span>
              </>
            ) : save ? (
              <Add long name={`Answer to question ${q.number}`} busy={busy} onSave={(text) => save({ answers: { [q.number]: text } })} />
            ) : (
              <Badge>open</Badge>
            )}
          </li>
        ))}
      </ul>
      {save && <Add long name="New question" busy={busy} onSave={(text) => save({ questions: [text] })} />}
    </Section>
  );
}

function Comments({ details, save, busy }: Editable & { details: BacklogItemDetails }) {
  if (details.comments.length === 0 && !save) return null;
  return (
    <Section title="Comments">
      <ul className="rows">
        {details.comments.map((c) => (
          <li key={c.number}>
            <Block>{c.text}</Block>
            <span className="under">
              <Text>{c.author}</Text>, <Time at={c.createdAt} />
            </span>
          </li>
        ))}
      </ul>
      {save && <Add long name="New comment" busy={busy} onSave={(text) => save({ comments: [text] })} />}
    </Section>
  );
}

const lists = [
  ["References", "references"], ["Documentation", "documentation"], ["Decisions", "decisions"], ["Changed files", "changedFiles"],
] as const;

function References({ details, save, busy }: Editable & { details: BacklogItemDetails }) {
  const [editing, setEditing] = useState<string>();
  if (!save && lists.every(([, name]) => details[name].length === 0)) return null;
  return (
    <Section title="Sources and files" note="Addresses are shown as text, because anybody could have written them.">
      {lists.map(([title, name]) => {
        const now = details[name];
        if (now.length === 0 && !save) return null;
        return (
          <div key={name}>
            <div className="section-title">
              <h3>{title}</h3>
              {save && editing !== name && (
                <button className="small" aria-label={`Edit: ${title}`} onClick={() => setEditing(name)}>
                  Edit
                </button>
              )}
            </div>
            {editing === name && save ? (
              <TextEditor key={name} name={title} hint="One in each line" rows={5} stored={now.join("\n")} busy={busy} onSave={(text) => save({ [name]: listChange(now, lines(text)) })} onClose={() => setEditing(undefined)} />
            ) : now.length > 0 ? (
              <Entries>{now}</Entries>
            ) : (
              <p className="note">None.</p>
            )}
          </div>
        );
      })}
    </Section>
  );
}

const fates: Record<string, string> = { undecided: "waits for a decision" };

/** What tada and people did for the item. */
function Work({ work }: { work?: ItemWork }) {
  const { runs = [], pullRequests = [], costMicroeuro = 0n } = work ?? {};
  return (
    <Section title="Work and cost" note={`The models cost ${euro(costMicroeuro)} in ${runs.length === 1 ? "one run" : `${runs.length} runs`} of tada. The time and cost of people is not known to tada.`}>
      <h3>Pull requests</h3>
      {pullRequests.length === 0 ? (
        <p className="note">None that tada knows. One of a person counts once it is merged and names this item.</p>
      ) : (
        <table>
          <tbody>
            {pullRequests.map((pull, i) => (
              <tr key={i}>
                <td>Pull request {pull.number}</td>
                <td>
                  <Badge>{pull.status}</Badge>
                </td>
                <td>
                  {pull.author ? (
                    <>
                      by <Text>{pull.author}</Text>, {pull.completes ? "completes the item" : "names the item"}
                    </>
                  ) : (
                    "by tada"
                  )}
                </td>
                <td>
                  <Time at={pull.mergedAt} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <h3>Runs of tada</h3>
      {runs.length === 0 ? (
        <p className="note">None.</p>
      ) : (
        <table>
          <tbody>
            {runs.map((run) => (
              <tr key={run.id}>
                <td>
                  <Link to={`/runs/${run.id}`}>
                    Run of <Time at={run.createdAt} />
                  </Link>
                  <span className="under">
                    started by <Text>{run.startedBy}</Text>
                    {run.madeUp && <span className="tag">test, without a model</span>}
                  </span>
                </td>
                <td>
                  <Badge>{run.status}</Badge>
                  {run.endReason && (
                    <span className="under reason">
                      <Text>{run.endReason}</Text>
                    </span>
                  )}
                </td>
                <td>{run.change && <Badge>{fates[run.change] ?? run.change}</Badge>}</td>
                <td className="number">{euro(run.costMicroeuro)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Section>
  );
}
