import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { ConnectError } from "@connectrpc/connect";
import { useEffect, useId, useState, type FormEvent, type RefObject } from "react";
import type { Api } from "./api";
import { Buttons, Choice, isTooLate, priorities, type Change } from "./edit";
import type { BacklogItem, Milestone } from "./gen/tada/v1/backlog_pb";
import { fieldName } from "./history";
import { chosen, Several, valuesOf, type Names, type Option } from "./suggest";
import { Text } from "./text";
import { ItemLink, Problem } from "./ui";

/** api changes no more items in one write. In several writes it would not be all or nothing. */
const mostAtOnce = 100;

export const countOf = (n: number) => (n === 1 ? "1 item" : `${n} items`);

/** What a person wants for all of the items. Not set: it stays as it is in each. */
interface Wish {
  milestone?: string;
  priority?: string;
  add: string[];
  remove: string[];
}

const changes = (item: BacklogItem, { milestone, priority, add, remove }: Wish) =>
  (milestone !== undefined && item.milestone !== milestone) || (priority !== undefined && item.priority !== priority) || add.some((label) => !item.labels.includes(label)) || remove.some((label) => item.labels.includes(label));

/** What happens to the items, one line for each thing that the person chose. */
function describe(items: BacklogItem[], { milestone, priority, add, remove }: Wish, milestones: Milestone[]): string[] {
  const title = (key: string) => (key ? (milestones.find((m) => m.key === key)?.title ?? key) : "none");
  const field = (name: string, to: string, valueOf: (item: BacklogItem) => string, shown: (value: string) => string) => {
    const before = new Map<string, number>();
    for (const value of items.map(valueOf)) if (value !== to) before.set(value, (before.get(value) ?? 0) + 1);
    return `${name}: ${shown(to)}${before.size === 0 ? ", as in all of them already" : ` instead of ${[...before].map(([value, n]) => `${shown(value)} (${countOf(n)})`).join(", ")}`}`;
  };
  const having = (label: string) => items.filter((item) => item.labels.includes(label)).length;
  return [
    ...(milestone !== undefined ? [field("Milestone", milestone, (item) => item.milestone, title)] : []),
    ...(priority !== undefined ? [field("Priority", priority, (item) => item.priority, (value) => value || "not set")] : []),
    ...add.map((label) => `Add the label ${label}: ${having(label) === items.length ? "all of them have it already" : countOf(items.length - having(label))}`),
    ...remove.map((label) => `Remove the label ${label}: ${having(label) === 0 ? "none of them has it" : countOf(having(label))}`),
  ];
}

/** An item that somebody else changed after the page read it. */
interface Newer {
  item: BacklogItem;
  gone: boolean;
  by: { name: string; fields: string[] }[];
}

/** How many of the changed items are looked at closely. The others are only named. */
const lookedAt = 10;

const isLater = (a?: Timestamp, b?: Timestamp) => !!a && !!b && (timestampMs(a) > timestampMs(b) || (a.seconds === b.seconds && a.nanos > b.nanos));

/** Which of the items are newer than on the page, and who changed what in them. */
async function findNewer(api: Api, repository: string, items: BacklogItem[]): Promise<Newer[]> {
  const now = new Map((await api.backlog.listItems({ repository })).items.map((item) => [item.number, item.version]));
  return Promise.all(
    items.filter(({ number, version }) => now.get(number) !== version).map(async (item, i) => {
      const gone = !now.has(item.number);
      if (gone || i >= lookedAt) return { item, gone, by: [] };
      const { entries } = await api.backlog.getItemHistory({ repository, number: item.number }).catch(() => ({ entries: [] }));
      const since = entries.filter((entry) => isLater(entry.changedAt, item.updatedAt));
      const names = [...new Set(since.map((entry) => entry.changedBy))];
      return { item, gone, by: names.map((name) => ({ name, fields: [...new Set(since.filter((entry) => entry.changedBy === name).map((entry) => fieldName(entry.field)))] })) };
    }),
  );
}

interface Props {
  api: Api;
  repository: string;
  /** The selected items, as the list shows them. */
  items: BacklogItem[];
  milestones: Milestone[];
  names: Names;
  busy: boolean;
  heading: RefObject<HTMLHeadingElement | null>;
  onKeep: (items: BacklogItem[]) => void;
  /** Loads the list again. */
  onShow: () => void;
  onSaved: (count: number) => void;
  onClose: () => void;
}

/** Changes the milestone, the priority or the labels of all selected items, or of none. */
export function BulkForm({ api, repository, items, milestones, names, busy, heading, onKeep, onShow, onSaved, onClose }: Props) {
  const id = useId();
  // A choice begins with "=", because "" stands for no change.
  const [milestone, setMilestone] = useState("");
  const [priority, setPriority] = useState("");
  const [add, setAdd] = useState(chosen());
  const [remove, setRemove] = useState(chosen());
  const [saving, setSaving] = useState(false);
  const [refusal, setRefusal] = useState<{ error: ConnectError; newer: Newer[] }>();
  useEffect(() => heading.current?.focus(), [heading]);

  const there: Option[] = [...new Set(items.flatMap((item) => item.labels))].sort((a, b) => a.localeCompare(b)).map((value) => ({ value }));
  const wish: Wish = {
    milestone: milestone ? milestone.slice(1) : undefined, priority: priority ? priority.slice(1) : undefined, add: valuesOf(add, "text", names.labels), remove: valuesOf(remove, "text", there),
  };
  const lines = describe(items, wish, milestones);
  const count = items.filter((item) => changes(item, wish)).length;
  const both = wish.add.filter((label) => wish.remove.includes(label));
  const tooMany = items.length > mostAtOnce;

  const save = async (e: FormEvent) => {
    e.preventDefault();
    const change: Change = {
      milestone: wish.milestone, priority: wish.priority,
      // api refuses to remove what none of them has.
      labels: { add: wish.add, remove: wish.remove.filter((label) => there.some(({ value }) => value === label)) },
    };
    setSaving(true);
    setRefusal(undefined);
    try {
      // Also those that are as wanted already: if somebody was faster there, that may not be so any more.
      await api.backlog.editItems({ repository, items: items.map(({ number, version }) => ({ number, version })), change });
      onSaved(count);
    } catch (e) {
      const error = ConnectError.from(e);
      setRefusal({ error, newer: isTooLate(error) ? await findNewer(api, repository, items).catch(() => []) : [] });
      setSaving(false);
    }
  };
  const show = () => {
    setRefusal(undefined);
    onShow();
    heading.current?.focus();
  };

  return (
    <section aria-label="Change the selected items">
      <h2 ref={heading} tabIndex={-1}>
        Change {countOf(items.length)} together
      </h2>
      <p className="note">All of them are changed, or none. What you leave as it is stays different in each.</p>
      <form onSubmit={(e) => void save(e)}>
        <div className="fields">
          <Choice name="Milestone" value={milestone} empty="Leave as it is" options={[["=", "No milestone"], ...milestones.filter((m) => !m.archived).map((m): [string, string] => [`=${m.key}`, m.title])]} onChange={setMilestone} />
          <Choice name="Priority" value={priority} empty="Leave as it is" options={[...priorities.map((p): [string, string] => [`=${p}`, p]), ["=", "Not set (as medium)"]]} onChange={setPriority} />
          <Several name="Add labels" kind="text" field={add} options={names.labels} onChange={setAdd} />
          <Several name="Remove labels" kind="text" field={remove} options={there} onChange={setRemove} />
        </div>
        <div id={id} className="outcome">
          <strong aria-live="polite">{lines.length === 0 ? "Nothing is chosen yet, so nothing changes." : `${count} of ${countOf(items.length)} will change.`}</strong>
          {lines.length > 0 && (
            <ul>
              {lines.map((line) => (
                <li key={line}>
                  <Text>{line}</Text>
                </li>
              ))}
            </ul>
          )}
        </div>
        {both.length > 0 && (
          <p className="problem" role="alert">
            <Text>{`To add and to remove at the same time: ${both.join(", ")}. Take it out of one of the two.`}</Text>
          </p>
        )}
        {tooMany && (
          <div className="warning" role="alert">
            <strong>At most {mostAtOnce} items can change together.</strong> Untick some, or change the first {mostAtOnce} now and the others afterwards.{" "}
            <button
              type="button"
              onClick={() => {
                onKeep(items.slice(0, mostAtOnce));
                heading.current?.focus();
              }}
            >
              Keep the first {mostAtOnce}
            </button>
          </div>
        )}
        {refusal && <Refused repository={repository} {...refusal} busy={busy} onShow={show} />}
        <Buttons save={`Change ${countOf(count)}`} describedBy={id} busy={busy || saving} unchanged={count === 0 || both.length > 0 || tooMany} onClose={onClose} />
      </form>
    </section>
  );
}

function Refused({ repository, error, newer, busy, onShow }: { repository: string; error: ConnectError; newer: Newer[]; busy: boolean; onShow: () => void }) {
  return (
    // Problem is an alert itself, and one in another would be read twice.
    <div className="warning" role={newer.length > 0 ? "alert" : undefined}>
      <strong>{isTooLate(error) ? "Somebody was faster, so nothing was saved." : "Nothing was saved."}</strong> Your selection and your choices are still here.
      {newer.length === 0 ? (
        <Problem error={error} />
      ) : (
        <ul>
          {newer.map(({ item, gone, by }) => (
            <li key={item.number}>
              <ItemLink repository={repository} number={item.number} title={item.title} /> {gone ? "is not there any more" : "was changed"}
              {by.length > 0 && <Text>{` by ${by.map(({ name, fields }) => `${name}: ${fields.join(", ")}`).join("; by ")}`}</Text>}
            </li>
          ))}
        </ul>
      )}
      <p>Look at the list as it is now. Then save again if you still want to.</p>
      <button type="button" onClick={onShow} disabled={busy}>
        Show it as it is now
      </button>
    </div>
  );
}

/** Stays in view while somebody selects. It is there before anything is selected, so that a screen reader says the first one too. */
export function SelectionBar({ count, hidden, button, onOpen, onClear }: { count: number; hidden: number; button: RefObject<HTMLButtonElement | null>; onOpen: () => void; onClear: () => void }) {
  const any = count + hidden > 0;
  return (
    <div className={any ? "selection" : undefined} role="group" aria-label="Selected items">
      <span aria-live="polite">
        {any && `${countOf(count)} selected`}
        {hidden > 0 && `, and ${hidden} that this list does not show and that will not change`}
      </span>
      {any && (
        <>
          <button ref={button} className="primary" disabled={count === 0} onClick={onOpen}>
            Change them together
          </button>
          <button onClick={onClear}>Select none</button>
        </>
      )}
    </div>
  );
}

/** For the whole list. It is half ticked when only some are selected. */
export function SelectAll({ count, all, box, onChange }: { count: number; all: number; box: RefObject<HTMLInputElement | null>; onChange: (on: boolean) => void }) {
  const some = count > 0 && count < all;
  useEffect(() => {
    box.current!.indeterminate = some;
  }, [box, some]);
  return <input ref={box} type="checkbox" aria-label={all === 1 ? "Select the item" : `Select all ${all} items`} checked={count === all} onChange={(e) => onChange(e.target.checked)} />;
}
