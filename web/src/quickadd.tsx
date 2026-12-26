import { ConnectError } from "@connectrpc/connect";
import { useRef, useState, type FormEvent } from "react";
import type { Api } from "./api";
import type { BacklogItem, Milestone } from "./gen/tada/v1/backlog_pb";
import { fromParent } from "./newitem";
import { Text } from "./text";
import { ItemLink, Problem } from "./ui";

/** A title that somebody sent. With neither number nor error it is on its way. */
interface Sent {
  key: number;
  title: string;
  number?: string;
  error?: ConnectError;
}

/**
 * Adds one sub-task for each title. The field is free again at once. So a title
 * that was refused gets a field of its own: the next one may be half typed.
 */
export function QuickAdd({ api, repository, parent, milestones, onCreated, onClose }: { api: Api; repository: string; parent: BacklogItem; milestones: Milestone[]; onCreated: () => void; onClose: () => void }) {
  const [state, setState] = useState("ready");
  const [title, setTitle] = useState("");
  const [sent, setSent] = useState<Sent[]>([]);
  const field = useRef<HTMLInputElement>(null);
  const keys = useRef(0);
  const last = useRef<Promise<void>>(Promise.resolve());
  /** Whether something was created that the rest of the page does not show yet. */
  const unseen = useRef(false);
  const given = fromParent(parent, milestones);

  const create = async (key: number, title: string) => {
    const done = (result: Partial<Sent>) => setSent((all) => all.map((one) => (one.key === key ? { ...one, ...result } : one)));
    try {
      const { item } = await api.backlog.createItem({ repository, change: { title, parent: parent.number, state, milestone: given.milestone, labels: { add: given.labels } } });
      done({ number: item!.number });
      unseen.current = true;
    } catch (e) {
      done({ error: ConnectError.from(e) });
    }
    // Only after the last one for now, so that the page does not load for each.
    if (key !== keys.current || !unseen.current) return;
    unseen.current = false;
    onCreated();
  };
  const send = (title: string, instead?: number) => {
    const key = ++keys.current;
    setSent((all) => [...all.filter((one) => one.key !== instead), { key, title }]);
    // One after the other, so that the numbers are in the order of the titles.
    last.current = last.current.then(() => create(key, title));
    field.current!.focus();
  };
  const add = (e: FormEvent) => {
    e.preventDefault();
    if (title.trim() === "") return;
    send(title.trim());
    setTitle("");
  };
  const remove = (key: number) => {
    setSent((all) => all.filter((one) => one.key !== key));
    field.current!.focus();
  };
  const refused = sent.filter((one) => one.error);
  const milestone = milestones.find((m) => m.key === given.milestone);
  const taken = [milestone && `the milestone ${milestone.title}`, given.labels.length > 0 && `the ${given.labels.length === 1 ? "label" : "labels"} ${given.labels.join(", ")}`].filter(Boolean).join(" and ");
  return (
    <section>
      <h2>
        Add several sub-tasks to <Text>{parent.number}</Text>
      </h2>
      <p className="note">
        Write a title and press Enter, then the next one. {taken && <Text>{`Each gets ${taken}. `}</Text>}Fill in the rest later, on the page of each item.
      </p>
      <fieldset className="filters">
        <legend>All of them are</legend>
        <label className="check">
          <input type="radio" name="state" value="ready" checked={state === "ready"} onChange={() => setState("ready")} /> Ready
        </label>
        <label className="check">
          <input type="radio" name="state" value="draft" checked={state === "draft"} onChange={() => setState("draft")} /> Only drafts: nobody has decided yet that they are wanted
        </label>
      </fieldset>
      <ul className="rows" role="log" aria-label="Added sub-tasks">
        {sent.map((one) => !one.error && <li key={one.key}>{one.number ? <ItemLink repository={repository} number={one.number} title={one.title} /> : <span className="note">Saving <Text>{one.title}</Text></span>}</li>)}
      </ul>
      {refused.map((one) => (
        <Refused key={one.key} title={one.title} error={one.error!} onSend={(title) => send(title, one.key)} onRemove={() => remove(one.key)} />
      ))}
      <form className="add" onSubmit={add}>
        <input ref={field} aria-label="Title of the next sub-task" placeholder="Title of the next sub-task" maxLength={500} autoFocus value={title} onChange={(e) => setTitle(e.target.value)} />
        <button type="submit" disabled={title.trim() === ""}>
          Add
        </button>
      </form>
      <div className="actions">
        <button onClick={onClose} disabled={sent.some((one) => !one.number && !one.error)}>
          Close
        </button>
      </div>
    </section>
  );
}

function Refused({ title: first, error, onSend, onRemove }: { title: string; error: ConnectError; onSend: (title: string) => void; onRemove: () => void }) {
  const [title, setTitle] = useState(first);
  const again = (e: FormEvent) => {
    e.preventDefault();
    if (title.trim() !== "") onSend(title.trim());
  };
  return (
    <div className="warning refused">
      <strong>This one was not created.</strong> <Problem error={error} />
      <form className="add" onSubmit={again}>
        <input aria-label="Title that was not created" maxLength={500} value={title} onChange={(e) => setTitle(e.target.value)} />
        <button type="submit" disabled={title.trim() === ""}>
          Try again
        </button>
        <button type="button" onClick={onRemove}>
          Remove
        </button>
      </form>
    </div>
  );
}
