import type { ConnectError } from "@connectrpc/connect";
import { useEffect, useId, useRef, useState, type FocusEvent, type KeyboardEvent, type ReactNode, type RefObject } from "react";
import { useLoad, type Api } from "./api";
import type { BacklogItem, Milestone } from "./gen/tada/v1/backlog_pb";
import { isOpen } from "./plan";
import { plain, Text } from "./text";
import { Badge, isNumber, Problem } from "./ui";

/** Something that a field can suggest. */
export interface Option {
  value: string;
  /** What a person sees and types instead of the value, such as the title of a milestone. */
  name?: string;
  title?: string;
  state?: string;
  note?: string;
  /** Only here so that it has its name when it is chosen already: it is not suggested. */
  old?: boolean;
}

/** What a repository uses already. */
export interface Names {
  items: Option[];
  labels: Option[];
  assignees: Option[];
  /** Whoever has taken an open item, by login. */
  takers: Option[];
  /** Whom to assign an item to. */
  people: Option[];
}

const none: Names = { items: [], labels: [], assignees: [], takers: [], people: [] };

/** The login behind the one who took an item, or nothing for the agent of a run. */
const takerOf = (takenBy: string) => takenBy.split(", the assistant of ").at(-1)!;

/** The values, the most used first. */
function byUse(values: string[]): Option[] {
  const uses = new Map<string, number>();
  for (const value of values) if (value) uses.set(value, (uses.get(value) ?? 0) + 1);
  return [...uses].sort(([a, n], [b, m]) => m - n || a.localeCompare(b)).map(([value]) => ({ value }));
}

export function namesOf(items: BacklogItem[]): Names {
  const assignees = items.flatMap((item) => item.assignees);
  const takers = items.map((item) => takerOf(item.takenBy)).filter((who) => !who.startsWith("the agent of run "));
  return {
    // What is still open is meant more often.
    items: [...items.filter(isOpen), ...items.filter((item) => !isOpen(item))].map(({ number, title, state }) => ({ value: number, title, state })),
    labels: byUse(items.flatMap((item) => item.labels)),
    assignees: byUse(assignees),
    takers: byUse(takers),
    people: byUse([...assignees, ...takers.filter((who) => who !== "tada")]),
  };
}

/**
 * The names of a repository, from its items. ListPeople is only for admins, and
 * stays so. ask loads them when somebody goes into a field that needs them.
 */
export function useNames(api: Api, repository: string, atOnce = false) {
  const [wanted, setWanted] = useState(atOnce);
  const { data, error } = useLoad(async () => (wanted ? namesOf((await api.backlog.listItems({ repository })).items) : undefined), `names ${repository} ${wanted}`);
  return { names: data ?? none, error, ask: () => setWanted(true) };
}

/** The fields work without suggestions too. */
export const NoNames = ({ error }: { error: ConnectError }) => (
  <>
    <Problem error={error} />
    <p className="note">So nothing is suggested here. What you type counts all the same.</p>
  </>
);

export const milestoneOptions = (milestones: Milestone[]): Option[] => milestones.map((m) => ({ value: m.key, name: m.title, note: `${m.doneCount} of ${m.itemCount} done`, old: m.archived }));

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

/** The options that have the text in them, the best first. */
export function matching(options: Option[], text: string): Option[] {
  const wanted = text.trim().toLowerCase();
  const shown = options.filter((option) => !option.old);
  if (!wanted) return shown;
  const rank = ({ value, name = value, title = "" }: Option) => {
    const word = name.toLowerCase();
    return word === wanted ? 0 : word.startsWith(wanted) ? 1 : word.includes(wanted) ? 2 : title.toLowerCase().includes(wanted) ? 3 : 4;
  };
  return [0, 1, 2, 3].flatMap((n) => shown.filter((option) => rank(option) === n));
}

const most = 8;

interface ComboProps {
  id: string;
  text: string;
  onText: (text: string) => void;
  options: Option[];
  onPick: (option: Option) => void;
  /** Enter without a suggestion that is marked. True: the form must not be sent. */
  onEnter?: () => boolean;
  /** Marks the first suggestion while somebody types, for a field where only a suggestion makes sense. */
  marksFirst?: boolean;
  name?: string;
  type?: string;
  placeholder?: string;
  describedBy?: string;
  field?: RefObject<HTMLInputElement | null>;
}

/** A text field with suggestions below it. Arrows, Enter and Escape work as in a choice. */
export function Combo({ id, text, onText, options, onPick, onEnter, marksFirst, name, type, placeholder, describedBy, field }: ComboProps) {
  const [open, setOpen] = useState(false);
  const [marked, setMarked] = useState(-1);
  const list = useRef<HTMLUListElement>(null);
  const found = matching(options, text);
  const shown = found.slice(0, most);
  const visible = open && shown.length > 0;
  // The options can come while the list is open.
  const at = marked < 0 && marksFirst && text.trim() !== "" ? 0 : Math.min(marked, shown.length - 1);
  const pick = (option: Option) => {
    setOpen(false);
    setMarked(-1);
    onPick(option);
  };
  useEffect(() => {
    if (visible) list.current?.parentElement?.scrollIntoView?.({ block: "nearest" });
  }, [visible]);
  useEffect(() => {
    if (visible && at >= 0) list.current?.children[at]?.scrollIntoView?.({ block: "nearest" });
  }, [visible, at]);
  const key = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing) return;
    if ((e.key === "ArrowDown" || e.key === "ArrowUp") && shown.length > 0) {
      e.preventDefault();
      setMarked(!visible ? 0 : e.key === "ArrowDown" ? (at + 1) % shown.length : at <= 0 ? shown.length - 1 : at - 1);
      setOpen(true);
    } else if (e.key === "Escape" && visible) {
      e.preventDefault();
      setOpen(false);
      setMarked(-1);
    } else if (e.key === "Enter") {
      if (visible && at >= 0) {
        e.preventDefault();
        pick(shown[at]!);
      } else {
        setOpen(false);
        if (onEnter?.()) e.preventDefault();
      }
    }
  };
  return (
    <span className="combo">
      <input
        ref={field} id={id} name={name} type={type} placeholder={placeholder} value={text} autoComplete="off" role="combobox" aria-autocomplete="list" aria-expanded={visible} aria-controls={visible ? `${id}-list` : undefined}
        aria-activedescendant={visible && at >= 0 ? `${id}-${at}` : undefined} aria-describedby={describedBy}
        onChange={(e) => {
          onText(e.target.value);
          setMarked(-1);
          setOpen(true);
        }}
        onClick={() => setOpen(true)}
        onBlur={() => {
          setOpen(false);
          setMarked(-1);
        }}
        onKeyDown={key}
      />
      <span className="heard" aria-live="polite">
        {open && text.trim() !== "" && (found.length === 0 ? "No suggestion" : found.length === 1 ? "1 suggestion" : `${found.length} suggestions`)}
      </span>
      {visible && (
        // The field keeps the focus, so that the list does not close before the click.
        <div className="suggestions" onMouseDown={(e) => e.preventDefault()}>
          <ul ref={list} id={`${id}-list`} role="listbox" aria-label="Suggestions">
            {shown.map((option, i) => (
              <li key={option.value} id={`${id}-${i}`} role="option" aria-selected={i === at} onClick={() => pick(option)}>
                <Shown option={option} />
              </li>
            ))}
          </ul>
          {found.length > most && <p className="note">And {found.length - most} more: go on typing to find them.</p>}
        </div>
      )}
    </span>
  );
}

function Shown({ option: { value, name, title, state, note } }: { option: Option }) {
  return (
    <>
      <Text>{name ?? value}</Text>
      {title !== undefined && (
        <>
          {" "}
          <Text>{title}</Text>
        </>
      )}
      {state !== undefined && (
        <>
          {" "}
          <Badge>{state}</Badge>
        </>
      )}
      {note !== undefined && (
        <>
          {" "}
          <span className="note">
            <Text>{note}</Text>
          </span>
        </>
      )}
    </>
  );
}

/** What stands in a field: the chosen values, and what somebody has typed but not added yet. */
export interface Chosen {
  values: string[];
  text: string;
}

export const chosen = (...values: string[]): Chosen => ({ values: values.filter(Boolean), text: "" });

/** text: any value. item: the number of an item, also of one that is not suggested. known: only what is suggested. */
type Kind = "text" | "item" | "known";

/** The value that a typed text means, or nothing. */
function valueOf(text: string, kind: Kind, options: Option[]): string | undefined {
  const typed = text.trim();
  if (typed === "" || kind === "text") return typed || undefined;
  const exact = options.filter((option) => !option.old && same(option.name ?? option.value, typed));
  if (exact.length === 1) return exact[0]!.value;
  return kind === "item" && isNumber(typed.toUpperCase()) ? typed.toUpperCase() : undefined;
}

/** What a form sends. A text that nobody added counts too, and api refuses it if it is nothing. */
export function valuesOf({ values, text }: Chosen, kind: Kind, options: Option[]): string[] {
  const typed = valueOf(text, kind, options) ?? text.trim();
  return typed && !values.includes(typed) ? [...values, typed] : values;
}

/** The same for a field with one value: what was typed last. */
export const valueIn = (field: Chosen, kind: Kind, options: Option[]) => valuesOf(field, kind, options).at(-1) ?? "";

interface SeveralProps {
  name: string;
  hint?: ReactNode;
  kind: Kind;
  /** The field has one value, and another one takes its place. */
  single?: boolean;
  field: Chosen;
  options: Option[];
  onChange: (field: Chosen) => void;
  onFocus?: (e: FocusEvent) => void;
}

/** A field with the chosen values above it. Each is removed on its own. */
export function Several({ name, hint, kind, single, field: { values, text }, options, onChange, onFocus }: SeveralProps) {
  const id = useId();
  const field = useRef<HTMLInputElement>(null);
  const add = (value: string) => onChange({ values: single ? [value] : values.includes(value) ? values : [...values, value], text: "" });
  const enter = () => {
    const value = valueOf(text, kind, options);
    if (value) add(value);
    // Whoever adds several must not send the form with one Enter too many.
    return !single || text.trim() !== "";
  };
  const unknown = kind !== "text" && text.trim() !== "" && options.length > 0 && !valueOf(text, kind, options) && matching(options, text).length === 0;
  return (
    <div className="several" onFocus={onFocus}>
      <label htmlFor={id}>
        <Text>{name}</Text>
      </label>
      {hint && (
        <span className="note" id={`${id}-hint`}>
          {" "}
          {hint}
        </span>
      )}
      {values.length > 0 && (
        <ul className="chosen" aria-label={plain(name)}>
          {values.map((value) => {
            const option = options.find((one) => one.value === value) ?? { value };
            return (
              <li key={value}>
                <span>
                  <Shown option={{ ...option, note: undefined }} />
                </span>
                <button
                  type="button" aria-label={plain(`Remove ${option.name ?? value} from ${name}`)}
                  onClick={() => {
                    onChange({ values: values.filter((other) => other !== value), text });
                    field.current!.focus();
                  }}
                >
                  ×
                </button>
              </li>
            );
          })}
        </ul>
      )}
      <Combo
        id={id} field={field} text={text} options={options.filter((option) => !values.includes(option.value))} marksFirst={kind !== "text"} onText={(text) => onChange({ values, text })} onPick={(option) => add(option.value)} onEnter={enter}
        describedBy={hint ? `${id}-hint` : undefined}
      />
      {unknown && <span className="note">Nothing has this in its name.</span>}
    </div>
  );
}
