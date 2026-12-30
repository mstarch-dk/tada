import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import { useLoad, type Api } from "./api";
import { Choice } from "./edit";
import type { ReviewPolicy } from "./gen/tada/v1/backlog_pb";
import { useHold } from "./live";
import { Text } from "./text";
import { mayChange, Problem, Section } from "./ui";

/** When tada's reviewer looks at a change, the strictest last (ADR-0039). */
const policies: Record<string, string> = {
  never: "never",
  high_risk: "if the risk tier is high",
  always: "always",
};
const byHand: [string, string] = ["by_hand", "by hand: it waits for me, and I review it with my own assistant"];
const policyChoices = Object.entries(policies);
/** For one item. The first takes a choice back. */
export const reviewChoices: [string, string][] = [["repository", "as the repository decides"], ...policyChoices, byHand];

/** Says which policy counts and what decided it. The label in it is by somebody. */
export function reviewText(review?: ReviewPolicy) {
  if (!review) return "as the repository decides";
  const what = policies[review.policy] ?? (review.policy === "by_hand" ? "by hand, by a person" : review.policy);
  const why = { item: "chosen for this item", run: "chosen for this run", repository: "as in the whole repository" }[review.from] ?? `by the rule for the ${review.from.replace(/^type /, "type of work ")}`;
  return `${what} (${why})`;
}

/** Shows the review policy of an item, and changes it. The server decides again who may do that. */
export function ReviewControl({ api, repository, number, version, review, chosen, roles, busy, onChanged }: { api: Api; repository: string; number: string; version: number; review?: ReviewPolicy; chosen?: string; roles: string[]; busy: boolean; onChanged: () => void }) {
  const [wanted, setWanted] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<ConnectError>();
  const own = chosen || (review && ["item", "run"].includes(review.from) ? review.policy : "repository");
  useHold(`review ${number}`, wanted !== undefined && wanted !== own);
  const send = async () => {
    setSaving(true);
    setError(undefined);
    try {
      await api.release.changeReview({ repository, number, version, policy: wanted });
      setWanted(undefined);
      onChanged();
    } catch (e) {
      setError(ConnectError.from(e));
    } finally {
      setSaving(false);
    }
  };
  if (!mayChange(roles)) return <Text>{review || !chosen ? reviewText(review) : (policies[chosen] ?? "by hand")}</Text>;
  return (
    <>
      <select aria-label={`Review of ${number}`} value={wanted ?? own} disabled={busy || saving} onChange={(e) => setWanted(e.target.value)}>
        {reviewChoices.map(([key, shown]) => (
          <option key={key} value={key}>
            {shown}
          </option>
        ))}
      </select>
      {review && (
        <span className="under">
          Now: <Text>{reviewText(review)}</Text>
        </span>
      )}
      {wanted !== undefined && wanted !== own && (
        <span className="confirm">
          <span className="note">While tada works on the item, it counts until the gates have passed.{wanted === "never" && " Then only the gates look at the change before a person does."}</span>
          <span className="actions">
            <button type="button" disabled={busy || saving} onClick={() => void send()}>
              Change the review
            </button>
            <button type="button" disabled={saving} onClick={() => setWanted(undefined)}>
              Leave it
            </button>
          </span>
        </span>
      )}
      {error && <Problem error={error} />}
    </>
  );
}

type Rule = { type: string; label: string; policy: string };
const workTypes = ["bug_fix", "small_feature", "test_addition", "refactoring"];

/** The review policies of a repository: its default, and rules for types of work and labels. */
export function ReviewPolicies({ api, repository, roles }: { api: Api; repository: string; roles: string[] }) {
  const { data, error, loading, reload } = useLoad(() => api.backlog.getBacklogSettings({ repository }), `reviews ${repository}`);
  const [changed, setChanged] = useState<{ standard: string; rules: Rule[] }>();
  const [of, setOf] = useState("");
  const [label, setLabel] = useState("");
  const [policy, setPolicy] = useState("always");
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const [failed, setFailed] = useState<ConnectError>();
  const settings = data?.settings;
  if (!settings) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  const may = roles.includes("admin");
  const { standard, rules } = changed ?? { standard: settings.reviewPolicy, rules: settings.reviewRules.map(({ type, label, policy }) => ({ type, label, policy })) };
  const change = (next: { standard: string; rules: Rule[] }) => (setSaved(false), setChanged(next));
  const same = (r: Rule) => (of === "label" ? r.label === label.trim() : r.type === of);
  const save = async () => {
    setBusy(true);
    setFailed(undefined);
    try {
      await api.backlog.changeBacklogSettings({ repository, settings: { prefix: settings.prefix, doneDefaults: settings.doneDefaults, defaultMode: settings.defaultMode, version: settings.version, reviewPolicy: standard, reviewRules: rules } });
      setChanged(undefined);
      setSaved(true);
    } catch (e) {
      setFailed(ConnectError.from(e));
    } finally {
      setBusy(false);
      reload();
    }
  };
  return (
    <>
      <div className="title">
        <h1>
          Reviews in <Text>{repository}</Text>
        </h1>
      </div>
      {error && <Problem error={error} />}
      <Section
        title="When tada's reviewer looks at a change"
        note="The reviewer is a model of another family than the one that wrote the change. It costs money, and its provider sees the code. The gates look at every change, and what you choose for one item comes before everything here."
      >
        {may ? <Choice name="If no rule matches" value={standard} options={policyChoices} onChange={(next) => change({ standard: next, rules })} /> : <p>If no rule matches: {policies[standard]}</p>}
        <h3>Rules</h3>
        <p className="note">If several match, the strictest counts. A released item keeps the rules and labels of its release.</p>
        {rules.length === 0 && <p>None.</p>}
        <ul className="rows">
          {rules.map((r) => (
            <li key={`${r.type} ${r.label}`}>
              <Text>{r.type ? r.type.replaceAll("_", " ") : `label ${r.label}`}</Text>: {policies[r.policy]}{" "}
              {may && (
                <button type="button" aria-label={`Remove the rule for ${r.type || r.label}`} disabled={busy} onClick={() => change({ standard, rules: rules.filter((other) => other !== r) })}>
                  Remove
                </button>
              )}
            </li>
          ))}
        </ul>
        {may && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              change({ standard, rules: [...rules.filter((r) => !same(r)), of === "label" ? { type: "", label: label.trim(), policy } : { type: of, label: "", policy }] });
              setLabel("");
            }}
          >
            <Choice name="Add a rule for" value={of} options={[...workTypes, ["label", "a label"]]} empty="Choose" onChange={setOf} />
            {of === "label" && (
              <label>
                Label
                <input value={label} required onChange={(e) => setLabel(e.target.value)} />
              </label>
            )}
            <Choice name="Review" value={policy} options={policyChoices} onChange={setPolicy} />
            <button type="submit" disabled={busy || of === "" || (of === "label" && label.trim() === "")}>
              Add the rule
            </button>
          </form>
        )}
        {may ? (
          <p>
            <button className="primary" type="button" disabled={busy || loading || !changed} onClick={() => void save()}>
              Save
            </button>
          </p>
        ) : (
          <p className="note">An administrator can change them.</p>
        )}
        {saved && <p role="status">Saved. It counts for what is released or started from now on.</p>}
        {failed && <Problem error={failed} />}
      </Section>
    </>
  );
}
