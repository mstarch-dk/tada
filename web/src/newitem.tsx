import { Code, ConnectError } from "@connectrpc/connect";
import { useRef, useState, type FormEvent } from "react";
import { useLoad, type Api } from "./api";
import { Buttons, Choice, isTooLate, lines, priorities, types } from "./edit";
import type { BacklogItem, BacklogItemDetails, Milestone } from "./gen/tada/v1/backlog_pb";
import { Proposals } from "./proposals";
import { chosen as picked, milestoneOptions, NoNames, Several, useNames, valueIn, valuesOf, type Chosen } from "./suggest";
import { Text } from "./text";
import { backlogAddress, go, ItemLink, Link, mayChange, Problem } from "./ui";

/**
 * What a new item can be for the item from whose page somebody adds it. The key
 * stands in the address of the form, and link is the kind of the link that the
 * new item then has.
 */
export const origins = {
  parent: { add: "Add sub-task", link: "parent" },
  blocks: { add: "Add blocker", link: "blocks" },
  from: { add: "Add follow-up", link: "discovered_from" },
} as const;

export interface Origin {
  as: keyof typeof origins;
  number: string;
}

export const newItemAddress = (repository: string, as: Origin["as"], number: string) => `${backlogAddress(repository, "new")}?${as}=${encodeURIComponent(number)}`;

export function originOf(query: URLSearchParams): Origin | undefined {
  for (const as of Object.keys(origins) as Origin["as"][]) {
    const number = query.get(as);
    if (number) return { as, number };
  }
  return undefined;
}

/** tada marks the epic of a plan with it, and the item then has a page of a plan. */
const planLabel = "plan";

/** What a sub-task takes over from its parent, unless the person changes it. */
export const fromParent = (parent: BacklogItem | undefined, milestones: Milestone[]) => ({
  milestone: milestones.find((m) => m.key === parent?.milestone && !m.archived)?.key ?? "",
  labels: parent?.labels.filter((label) => label !== planLabel) ?? [],
});

export function NewItem({ api, repository, origin, roles }: { api: Api; repository: string; origin?: Origin; roles: string[] }) {
  const { data, error } = useLoad(async () => {
    const [milestones, from] = await Promise.all([api.backlog.listMilestones({ repository }), origin && api.backlog.getItem({ repository, number: origin.number })]);
    return { milestones: milestones.milestones.filter((m) => !m.archived), from: from?.details?.item };
  }, `new ${repository} ${origin?.as} ${origin?.number}`);
  if (!mayChange(roles)) return <p className="note">To create an item you need the role operator.</p>;
  // What the form suggests must be there before somebody begins to write.
  if (origin && !data?.from) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  return <Form api={api} repository={repository} milestones={data?.milestones ?? []} as={origin?.as} from={data?.from} />;
}

function Form({ api, repository, milestones, as, from }: { api: Api; repository: string; milestones: Milestone[]; as?: Origin["as"]; from?: BacklogItem }) {
  const parent = as === "parent" ? from : undefined;
  const given = fromParent(parent, milestones);
  const [chosen, setChosen] = useState({ type: "", priority: "" });
  const [fields, setFields] = useState({ milestone: picked(given.milestone), parent: picked(parent?.number ?? ""), blockedBy: picked(), labels: picked(...given.labels), assignees: picked() });
  const set = (name: keyof typeof fields) => (field: Chosen) => setFields((all) => ({ ...all, [name]: field }));
  const { names, error: noNames } = useNames(api, repository, true);
  const phases = milestoneOptions(milestones);
  const [error, setError] = useState<ConnectError>();
  const [busy, setBusy] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const criteria = useRef<HTMLTextAreaElement>(null);
  const questions = useRef<string[]>([]); // that a model was asked for this item

  const about = () => {
    const written = new FormData(form.current!);
    const text = (name: string) => String(written.get(name) ?? "").trim();
    return { title: text("title"), description: text("description"), parent: valueIn(fields.parent, "item", names.items), criteria: lines(text("criteria")) };
  };
  const takeOver = (criterion: string) => {
    const field = criteria.current!;
    field.value = [field.value.trimEnd(), criterion].filter(Boolean).join("\n");
    return true;
  };

  const create = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const text = (name: string) => String(form.get(name) ?? "").trim();
    const blockedBy = valuesOf(fields.blockedBy, "item", names.items);
    if (from && as === "blocks" && blockedBy.includes(from.number)) {
      setError(new ConnectError(`${from.number} will wait for this item, so this item cannot wait for ${from.number}: neither could begin. Remove it from "Waits for"`, Code.InvalidArgument));
      return;
    }
    setBusy(true);
    setError(undefined);
    let number: string;
    try {
      const { item } = await api.backlog.createItem({
        repository,
        change: {
          title: text("title"), description: text("description"), type: chosen.type, priority: chosen.priority, milestone: valueIn(fields.milestone, "known", phases), parent: valueIn(fields.parent, "item", names.items),
          dueDate: text("due"), forPerson: form.has("for_person"), state: form.has("draft") ? "draft" : "ready", labels: { add: valuesOf(fields.labels, "text", names.labels) },
          blockedBy: { add: blockedBy }, assignees: { add: valuesOf(fields.assignees, "text", names.people) }, acceptanceCriteria: { add: lines(text("criteria")) },
          ...(from && as === "from" ? { discoveredFrom: { add: [from.number] } } : {}),
        },
      });
      number = item!.number;
    } catch (problem) {
      setError(ConnectError.from(problem));
      setBusy(false);
      return;
    }
    // Their cost then counts for the item. Without it, only the item does not show it: the budget does.
    if (questions.current.length > 0) await api.planning.tiePlanningToItem({ repository, number, ids: questions.current }).catch(() => undefined);
    if (!from || !as) return go(backlogAddress(repository, number));
    // The item exists from here on, so this form must not stay: whoever sends it again gets a second one.
    const refused = as === "blocks" ? await block(api, repository, from, number) : undefined;
    go(backlogAddress(repository, number), { created: { as, number: from.number, refused } satisfies Made });
  };
  return (
    <>
      <div className="title">
        <h1>
          New item in <Text>{repository}</Text>
        </h1>
      </div>
      {from && as && <Purpose repository={repository} as={as} from={from} />}
      <section>
        <form ref={form} className="fields" onSubmit={(e) => void create(e)}>
          <label className="whole">
            Title
            <input name="title" required maxLength={500} autoFocus />
          </label>
          <label className="whole">
            Description <span className="note">Why it is needed, and what it covers</span>
            <textarea name="description" rows={6} />
          </label>
          <label className="whole">
            Acceptance criteria <span className="note">One in each line: how somebody sees that it is done</span>
            <textarea ref={criteria} name="criteria" rows={4} />
          </label>
          <div className="whole">
            <Proposals api={api} repository={repository} about={about} reads="the title, the description, the criteria and the epic" busy={busy} onTake={takeOver} onAsked={(id) => questions.current.push(id)} />
          </div>
          <Choice name="Type" value={chosen.type} options={types} empty="Not set" onChange={(type) => setChosen({ ...chosen, type })} />
          <Choice name="Priority" value={chosen.priority} options={priorities} empty="Not set (as medium)" onChange={(priority) => setChosen({ ...chosen, priority })} />
          <Several single name="Milestone" kind="known" field={fields.milestone} options={phases} onChange={set("milestone")} />
          <Several single name="Part of" hint="The epic, by number or title" kind="item" field={fields.parent} options={names.items} onChange={set("parent")} />
          <Several name="Waits for" hint="Items, by number or title" kind="item" field={fields.blockedBy} options={names.items.filter((item) => as !== "blocks" || item.value !== from?.number)} onChange={set("blockedBy")} />
          <Several name="Labels" hint="Enter adds a new one" kind="text" field={fields.labels} options={names.labels} onChange={set("labels")} />
          <Several name="Assigned to" hint="Enter adds a new one" kind="text" field={fields.assignees} options={names.people} onChange={set("assignees")} />
          <label>
            Due
            <input name="due" type="date" />
          </label>
          <label className="check">
            <input name="for_person" type="checkbox" /> Only a person can do it: tada must not begin it
          </label>
          <label className="check">
            <input name="draft" type="checkbox" /> Only a draft: nobody has decided yet that it is wanted
          </label>
          <div className="whole">
            {noNames && <NoNames error={noNames} />}
            {error && <Problem error={error} />}
            <Buttons busy={busy} save="Create" onClose={() => go(backlogAddress(repository, from?.number))} />
          </div>
        </form>
      </section>
    </>
  );
}

function Purpose({ repository, as, from }: { repository: string; as: Origin["as"]; from: BacklogItem }) {
  const item = <ItemLink repository={repository} number={from.number} title={from.title} />;
  if (as === "parent") return <p>A sub-task of {item}. Its milestone and labels are filled in below. Change what does not fit.</p>;
  return as === "blocks" ? <p>A blocker: {item} will wait for it.</p> : <p>A follow-up: it was found while working on {item}.</p>;
}

/** What the form tells the page of the item that it has created. */
interface Made extends Origin {
  /** Why the link was refused. */
  refused?: Refused;
}

interface Refused {
  message: string;
  tooLate: boolean;
}

/** Lets an item wait for the new one, or says why that was refused. */
async function block(api: Api, repository: string, { number, version }: { number: string; version: number }, by: string): Promise<Refused | undefined> {
  try {
    await api.backlog.editItems({ repository, items: [{ number, version }], change: { blockedBy: { add: [by] } } });
    return undefined;
  } catch (e) {
    const error = ConnectError.from(e);
    return { message: error.rawMessage, tooLate: isTooLate(error) };
  }
}

/**
 * At the top of an item that somebody has just added from the page of another
 * one: how the two are linked, and the way back. Whether the link is there, only
 * the item itself says, so this is right after a reload too.
 */
export function Created({ api, repository, details, canChange, busy, onLinked }: { api: Api; repository: string; details: BacklogItemDetails; canChange: boolean; busy: boolean; onLinked: () => void }) {
  const [made, setMade] = useState(() => (window.history.state as { created?: Made } | null)?.created);
  const [trying, setTrying] = useState(false);
  if (!made) return null;
  const { number } = details.item!;
  const link = details.links.find((l) => l.kind === origins[made.as].link && l.number === made.number);
  const back = (
    <Link to={backlogAddress(repository, made.number)} button>
      Back to <Text>{made.number}</Text>
    </Link>
  );
  if (link || !made.refused) {
    const other = <ItemLink repository={repository} number={made.number} title={link?.title} />;
    return (
      <section className="created" role="status">
        <span>
          <Text>{number}</Text> was created{link && (made.as === "parent" ? <> as a sub-task of {other}</> : made.as === "blocks" ? <>, and {other} waits for it</> : <> as a follow-up of {other}</>)}.
        </span>
        {back}
      </section>
    );
  }

  const again = async () => {
    setTrying(true);
    let refused: Refused | undefined;
    try {
      // As it is now: the person has read below that it was changed.
      const { details: now } = await api.backlog.getItem({ repository, number: made.number });
      refused = await block(api, repository, now!.item!, number);
    } catch (e) {
      refused = { message: ConnectError.from(e).rawMessage, tooLate: false };
    }
    setTrying(false);
    if (!refused) return onLinked();
    const next = { ...made, refused };
    window.history.replaceState({ created: next }, "");
    setMade(next);
  };
  const own = details.links.filter((l) => l.kind === "blocked_by");
  return (
    <div className="warning" role="alert">
      <strong>
        <Text>{number}</Text> was created, but <Text>{made.number}</Text> does not wait for it yet.
      </strong>
      <p>
        The link was refused: <Text>{made.refused.message}</Text>.
      </p>
      {made.refused.tooLate ? (
        <p>Look at the item as it is now if you want to know what changed. Trying again adds only the link.</p>
      ) : (
        own.length > 0 && (
          <p>
            <Text>{`${number} itself waits for ${own.map((l) => l.number).join(", ")}`}</Text>. Two items cannot wait for each other, also not through others: neither could begin. If that is the reason, remove the link under “Links to other items” first.
          </p>
        )
      )}
      <div className="actions">
        {canChange && (
          <button className="primary" disabled={busy || trying} onClick={() => void again()}>
            Try the link again
          </button>
        )}
        {back}
      </div>
    </div>
  );
}
