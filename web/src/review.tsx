import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import { useLoad, type Api } from "./api";
import { Choice } from "./edit";
import type { ReviewPolicy } from "./gen/tada/v1/backlog_pb";
import type { GetRunResponse, PreviewReviewResponse, ReviewRound } from "./gen/tada/v1/run_pb";
import { useHold } from "./live";
import { Text } from "./text";
import { Badge, euro, Link, mayChange, Problem, Section } from "./ui";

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
  const why = { item: "chosen for this item", run: "chosen for this run", repository: "as in the whole repository", asked: "because somebody asked for it" }[review.from] ?? `by the rule for the ${review.from.replace(/^type /, "type of work ")}`;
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

/** Who may ask for a review (ADR-0039). Only a person changes that. */
export const askers: [string, string][] = [
  ["person", "only a person"],
  ["assistant", "also an assistant of a person"],
];
const askersText = (who: string) => askers.find(([key]) => key === who)?.[1] ?? who;

/** Shows who may ask for a review of an item, and lets a person change it. */
export function AskersControl({ api, repository, number, version, chosen, roles, busy, onChanged }: { api: Api; repository: string; number: string; version: number; chosen: string; roles: string[]; busy: boolean; onChanged: () => void }) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<ConnectError>();
  const send = async (wanted: string) => {
    setSaving(true);
    setError(undefined);
    try {
      await api.release.changeReviewAskers({ repository, number, version, askers: wanted });
      onChanged();
    } catch (e) {
      setError(ConnectError.from(e));
    } finally {
      setSaving(false);
    }
  };
  if (!mayChange(roles)) return <Text>{chosen ? askersText(chosen) : "as the repository decides"}</Text>;
  return (
    <>
      <select aria-label={`Who may ask for a review of ${number}`} value={chosen || "repository"} disabled={busy || saving} onChange={(e) => void send(e.target.value)}>
        {[["repository", "as the repository decides"], ...askers].map(([key, shown]) => (
          <option key={key} value={key}>
            {shown}
          </option>
        ))}
      </select>
      {error && <Problem error={error} />}
    </>
  );
}

/** Who may ask for a review where neither an item nor its repository says it. */
export function InstallationAskers({ api, roles }: { api: Api; roles: string[] }) {
  const { data, error, loading, reload } = useLoad(() => api.control.getReviewAskers({}), "review askers");
  const [wanted, setWanted] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<ConnectError>();
  const save = async () => {
    setBusy(true);
    setFailed(undefined);
    try {
      await api.control.setReviewAskers({ askers: wanted });
      setWanted(undefined);
      reload();
    } catch (e) {
      setFailed(ConnectError.from(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Section title="Who may ask for a review" note="A review costs money, and the provider of the reviewer gets the code. A repository, a type of work and an item can say something else, and they come first.">
      {error && <Problem error={error} />}
      {data && !roles.includes("admin") && (
        <p>
          <Text>{askersText(data.askers)}</Text>. <span className="note">An administrator can change it.</span>
        </p>
      )}
      {data && roles.includes("admin") && (
        <>
          <Choice name="In the whole installation" value={wanted ?? data.askers} options={askers} onChange={setWanted} />
          <p>
            <button type="button" disabled={busy || loading || wanted === undefined || wanted === data.askers} onClick={() => void save()}>
              Change who may ask
            </button>
          </p>
        </>
      )}
      {failed && <Problem error={failed} />}
    </Section>
  );
}

const who = (round: ReviewRound) => round.person + (round.assistant && ` (assistant ${round.assistant})`);

/** What reviews somebody asked for, and the change that they began with. */
export function Rounds({ run }: { run: GetRunResponse }) {
  const own = run.reviewRound;
  return (
    <>
      {own && (
        <p>
          This run is review {own.number} of a change that waited for a decision. <Text>{who(own)}</Text> asked for it{" "}
          {own.runId ? (
            <>
              in <Link to={`/runs/${own.runId}`}>the run before</Link>.
            </>
          ) : (
            "in a run that is deleted."
          )}
        </p>
      )}
      {run.reviewRounds.map((round) => (
        <p key={round.runId}>
          <Text>{who(round)}</Text> asked for a review of this change: <Link to={`/runs/${round.runId}`}>the run of the review</Link> <Badge>{round.status}</Badge>
          {round.replaced ? " It has the change now, and a person decides there." : ["queued", "running", "waiting"].includes(round.status) ? " Until it ends, this change waits. If you decide about this change first, the review stops." : " It left this change as it was."}
        </p>
      ))}
    </>
  );
}

/** Starts a review of a change that waits for a decision, after the person has seen what it can cost. */
export function AskForReview({ api, id, run, roles, busy, onStarted }: { api: Api; id: string; run: GetRunResponse; roles: string[]; busy: boolean; onStarted: () => void }) {
  const [offer, setOffer] = useState<PreviewReviewResponse>();
  const [working, setWorking] = useState(false);
  const [error, setError] = useState<ConnectError>();
  useHold("ask for a review", offer !== undefined);
  if (!mayChange(roles) || run.change !== "undecided" || run.reviewRounds.some((r) => ["queued", "running", "waiting"].includes(r.status))) return null;
  const during = async (work: () => Promise<void>) => {
    setWorking(true);
    setError(undefined);
    try {
      await work();
    } catch (e) {
      setError(ConnectError.from(e));
    } finally {
      setWorking(false);
    }
  };
  const look = () => during(async () => setOffer(await api.runs.previewReview({ runId: id })));
  const start = () =>
    during(async () => {
      await api.runs.askForReview({ runId: id, tree: offer?.tree });
      setOffer(undefined);
      onStarted();
    });
  return (
    <>
      {!offer && (
        <p>
          <button type="button" disabled={busy || working} onClick={() => void look()}>
            Let a reviewer look
          </button>{" "}
          <span className="note">First you see what it can cost.</span>
        </p>
      )}
      {offer?.problem && (
        <p className="warning">
          No reviewer can look at this change: <Text>{offer.problem}</Text>
        </p>
      )}
      {offer && !offer.problem && (
        <div className="confirm">
          <p>
            Review {offer.round} of at most {offer.rounds} for this change. It costs at most <strong>{euro(offer.mostMicroeuro)}</strong>, and each look of the reviewer at most {euro(offer.reviewMicroeuro)} of that.
          </p>
          <p>
            The model <Text>{offer.model}</Text> looks at the change, and its provider, <Text>{offer.provider}</Text>, gets the code. Findings that block go to the agent, which then works on the change. The result waits for a decision again, and until then this change stays as it is.
          </p>
          <p className="actions">
            <button className="primary" type="button" disabled={busy || working} onClick={() => void start()}>
              Start the review
            </button>
            <button type="button" disabled={working} onClick={() => setOffer(undefined)}>
              Leave it
            </button>
          </p>
        </div>
      )}
      {error && <Problem error={error} />}
    </>
  );
}

type AskerRule = { type: string; askers: string };
type Policies = { standard: string; rules: Rule[]; who: string; whoOf: AskerRule[] };
type Rule = { type: string; label: string; policy: string };
const workTypes = ["bug_fix", "small_feature", "test_addition", "refactoring"];

/** The review policies of a repository: its default, and rules for types of work and labels. */
export function ReviewPolicies({ api, repository, roles }: { api: Api; repository: string; roles: string[] }) {
  const { data, error, loading, reload } = useLoad(() => api.backlog.getBacklogSettings({ repository }), `reviews ${repository}`);
  const [changed, setChanged] = useState<Policies>();
  const [of, setOf] = useState("");
  const [label, setLabel] = useState("");
  const [policy, setPolicy] = useState("always");
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const [failed, setFailed] = useState<ConnectError>();
  const settings = data?.settings;
  if (!settings) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  const may = roles.includes("admin");
  const now: Policies = changed ?? {
    standard: settings.reviewPolicy,
    rules: settings.reviewRules.map(({ type, label, policy }) => ({ type, label, policy })),
    who: settings.reviewAskers || "installation",
    whoOf: settings.reviewAskerRules.map(({ type, askers }) => ({ type, askers })),
  };
  const { standard, rules, who, whoOf } = now;
  const change = (next: Partial<Policies>) => (setSaved(false), setChanged({ ...now, ...next }));
  const same = (r: Rule) => (of === "label" ? r.label === label.trim() : r.type === of);
  const save = async () => {
    setBusy(true);
    setFailed(undefined);
    try {
      await api.backlog.changeBacklogSettings({ repository, settings: { prefix: settings.prefix, doneDefaults: settings.doneDefaults, defaultMode: settings.defaultMode, version: settings.version, reviewPolicy: standard, reviewRules: rules, reviewAskers: who, reviewAskerRules: whoOf } });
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
        {may ? <Choice name="If no rule matches" value={standard} options={policyChoices} onChange={(next) => change({ standard: next })} /> : <p>If no rule matches: {policies[standard]}</p>}
        <h3>Rules</h3>
        <p className="note">If several match, the strictest counts. A released item keeps the rules and labels of its release.</p>
        {rules.length === 0 && <p>None.</p>}
        <ul className="rows">
          {rules.map((r) => (
            <li key={`${r.type} ${r.label}`}>
              <Text>{r.type ? r.type.replaceAll("_", " ") : `label ${r.label}`}</Text>: {policies[r.policy]}{" "}
              {may && (
                <button type="button" aria-label={`Remove the rule for ${r.type || r.label}`} disabled={busy} onClick={() => change({ rules: rules.filter((other) => other !== r) })}>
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
              change({ rules: [...rules.filter((r) => !same(r)), of === "label" ? { type: "", label: label.trim(), policy } : { type: of, label: "", policy }] });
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
        <h3>Who may ask for a review</h3>
        <p className="note">This counts for a review of a change that waits for a decision, and for a stricter policy of an item. Only people change it. The type of work is the one that a person confirmed. Before that, an assistant may ask only if it may for every type.</p>
        {[["", "In this repository"], ...workTypes.map((type) => [type, `For ${type.replaceAll("_", " ")}`])].map(([type, name]) => {
          const value = type ? (whoOf.find((r) => r.type === type)?.askers ?? "") : who;
          const options: [string, string][] = [type ? ["", "as in this repository"] : ["installation", `as in the installation: ${askersText(settings.installationReviewAskers)}`], ...askers];
          const set = (next: string) => change(type ? { whoOf: [...whoOf.filter((r) => r.type !== type), ...(next ? [{ type, askers: next }] : [])] } : { who: next });
          return may ? (
            <Choice key={type} name={name!} value={value} options={options} onChange={set} />
          ) : (
            (type === "" || value !== "") && (
              <p key={type}>
                {name}: {options.find(([key]) => key === value)?.[1]}
              </p>
            )
          );
        })}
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
