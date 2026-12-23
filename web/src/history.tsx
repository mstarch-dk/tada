import { toJson, type JsonValue } from "@bufbuild/protobuf";
import { ValueSchema, type Value } from "@bufbuild/protobuf/wkt";
import { useState } from "react";
import type { HistoryEntry } from "./gen/tada/v1/backlog_pb";
import { Block, Text } from "./text";
import { Section, Time } from "./ui";

const parts: Record<string, string> = { acceptance: "acceptance criterion", done: "definition of done", body: "description" };

/** The name of a field for a person: "acceptance.2" is the second criterion. */
export function fieldName(field: string): string {
  const [name = "", number] = field.split(".");
  return `${(parts[name] ?? name).replaceAll("_", " ")}${number ? ` ${number}` : ""}`;
}

/** A stored value as text, without knowing the fields. */
export function valueText(value: JsonValue | undefined): string {
  if (value === undefined || value === null || value === "") return "";
  if (Array.isArray(value)) return value.map(valueText).join("\n");
  if (typeof value === "object") {
    return Object.entries(value).filter(([, v]) => valueText(v) !== "" && v !== false).map(([name, v]) => `${name.replaceAll("_", " ")}: ${valueText(v)}`).join("\n");
  }
  if (typeof value === "boolean") return value ? "yes" : "no";
  return String(value);
}

const textOf = (value?: Value) => (value ? valueText(toJson(ValueSchema, value)) : "");

const most = 20;

/** Every change of a field, the newest first. */
export function History({ entries }: { entries: HistoryEntry[] }) {
  const [all, setAll] = useState(false);
  const newest = [...entries].reverse();
  return (
    <Section title={`History: ${entries.length} ${entries.length === 1 ? "change" : "changes"}`}>
      <ul className="rows">
        {(all ? newest : newest.slice(0, most)).map((entry, i) => (
          <li key={entries.length - i}>
            <strong>
              <Text>{fieldName(entry.field)}</Text>
            </strong>{" "}
            <span className="note">
              <Text>{entry.changedBy}</Text>, <Time at={entry.changedAt} />
              {entry.imported && ", imported"}
            </span>
            <Values before={textOf(entry.before)} after={textOf(entry.after)} />
          </li>
        ))}
      </ul>
      {!all && newest.length > most && <button onClick={() => setAll(true)}>Show all {newest.length}</button>}
    </Section>
  );
}

export function Values({ before, after }: { before: string; after: string }) {
  const short = (text: string) => text.length < 100 && !text.includes("\n");
  if (short(before) && short(after)) {
    return (
      <span className="under">
        {before ? <Text>{before}</Text> : "empty"} → {after ? <Text>{after}</Text> : "empty"}
      </span>
    );
  }
  return (
    <details>
      <summary>Before and after</summary>
      <p className="note">Before</p>
      <Block>{before || "(empty)"}</Block>
      <p className="note">After</p>
      <Block>{after || "(empty)"}</Block>
    </details>
  );
}
