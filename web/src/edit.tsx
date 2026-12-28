import { Code, ConnectError } from "@connectrpc/connect";
import { useRef, useState, type FormEvent, type ReactNode } from "react";
import type { MessageInitShape } from "@bufbuild/protobuf";
import type { ItemChangeSchema, ListChangeSchema } from "./gen/tada/v1/backlog_pb";
import { Block, plain, Text } from "./text";

export type Change = MessageInitShape<typeof ItemChangeSchema>;

/** Saves a change of the item on the page. False: it was refused, and the page says why. */
export type Save = (change: Change) => Promise<boolean>;

export const types = ["feature", "bug", "enhancement", "task", "chore", "docs", "spike"];
export const priorities = ["high", "medium", "low"];

/** One entry in each line, so that an entry can have a comma. */
export const lines = (text: string) => text.split("\n").map((line) => line.trim()).filter(Boolean);

/** The change from one list to another, or nothing. */
export function listChange(before: string[], after: string[]): MessageInitShape<typeof ListChangeSchema> | undefined {
  const add = after.filter((entry) => !before.includes(entry));
  const remove = before.filter((entry) => !after.includes(entry));
  return add.length + remove.length > 0 ? { add, remove } : undefined;
}

export const isTooLate = (error?: ConnectError) => error?.code === Code.Aborted;

interface Editing {
  /** What is stored now, as text. */
  stored: string;
  busy: boolean;
  onSave: (text: string) => Promise<boolean>;
  onClose: () => void;
}

/** A text while a person writes it. It stays when saving fails, or when the item is loaded again. */
export function TextEditor({ name, stored, busy, onSave, onClose, rows = 12, hint }: Editing & { name: string; rows?: number; hint?: string }) {
  const began = useRef(stored);
  const [text, setText] = useState(stored);
  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (await onSave(text)) onClose();
  };
  return (
    <form className="confirm" onSubmit={(e) => void save(e)}>
      <Overtaken began={began.current} stored={stored} />
      <label>
        {name}
        {hint && <span className="note"> {hint}</span>}
        <textarea value={text} rows={rows} onChange={(e) => setText(e.target.value)} />
      </label>
      <Buttons busy={busy} unchanged={text === stored} onClose={onClose} />
    </form>
  );
}

/** Somebody saved this field after the person began to write. */
export function Overtaken({ began, stored }: { began: string; stored: string }) {
  if (began === stored) return null;
  return (
    <div className="warning">
      <strong>This was changed since you began to write.</strong> If you save, your text replaces what is stored now:
      <Block>{stored || "(empty)"}</Block>
    </div>
  );
}

export function Buttons({ busy, unchanged, onClose, save = "Save", describedBy }: { busy: boolean; unchanged?: boolean; onClose: () => void; save?: string; describedBy?: string }) {
  return (
    <div className="actions">
      <button className="primary" type="submit" disabled={busy || unchanged} aria-describedby={describedBy}>
        {save}
      </button>
      <button type="button" disabled={busy} onClick={onClose}>
        Cancel
      </button>
    </div>
  );
}

/** A field with one line, for something that is only added. */
export function Add({ name, busy, onSave, long }: { name: string; busy: boolean; onSave: (text: string) => Promise<boolean>; long?: boolean }) {
  const [text, setText] = useState("");
  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (await onSave(text)) setText("");
  };
  return (
    <form className="add" onSubmit={(e) => void save(e)}>
      {long ? <textarea aria-label={name} placeholder={name} rows={2} value={text} onChange={(e) => setText(e.target.value)} /> : <input aria-label={name} placeholder={name} value={text} onChange={(e) => setText(e.target.value)} />}
      <button type="submit" disabled={busy || text.trim() === ""}>
        Add
      </button>
    </form>
  );
}

export function Choice({ name, value, options, onChange, empty }: { name: string; value: string; options: (string | [string, string])[]; onChange: (value: string) => void; empty?: string }) {
  return (
    <label>
      <Text>{name}</Text>
      <select value={value} onChange={(e) => onChange(e.target.value)}>
        {empty !== undefined && <option value="">{empty}</option>}
        {options.map((option) => {
          const [key, shown] = typeof option === "string" ? [option, option.replaceAll("_", " ")] : option;
          return (
            <option key={key} value={key}>
              {plain(shown)}
            </option>
          );
        })}
      </select>
    </label>
  );
}

export function Field({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div>
      <dt>{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}

/** Entries of a list, as text. An address in it is no link: anybody could have written it. */
export function Entries({ children }: { children: string[] }) {
  return (
    <ul className="entries">
      {children.map((entry) => (
        <li key={entry}>
          <Text>{entry}</Text>
        </li>
      ))}
    </ul>
  );
}
