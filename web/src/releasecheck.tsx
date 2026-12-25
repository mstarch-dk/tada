import { useState } from "react";
import type { ReleaseCost, ReleasePreview } from "./gen/tada/v1/release_pb";
import { Text } from "./text";
import { Badge, ItemLink, Section } from "./ui";

/** What fixed rules found in the text, and the form of a person who knows better. */
export function RefusedWorkForm({ item, busy, onOverrule }: { item: ReleasePreview; busy: boolean; onOverrule: (reason: string) => void }) {
  const [reason, setReason] = useState("");
  const number = item.details!.item!.number;
  const open = item.refusedWork.filter((r) => !r.overruled);
  const wrong = item.refusedWork.filter((r) => r.overruled);
  return (
    <>
      {wrong.length > 0 && (
        <p className="note">
          Rules found work that tada does not do (<Text>{wrong.map((r) => `${r.rule}: ${r.found}`).join(", ")}</Text>), and a person said that this is wrong: <Text>{item.overruledReason}</Text>
        </p>
      )}
      {open.length > 0 && (
        <form className="confirm" onSubmit={(e) => e.preventDefault()}>
          <ul>
            {open.map((r) => (
              <li key={r.rule}>
                <Text>{r.rule}</Text>, because of “<Text>{r.found}</Text>”: <Text>{r.message}</Text>
              </li>
            ))}
          </ul>
          <label>
            Why {open.length === 1 ? "this rule is" : "these rules are"} wrong here
            <textarea aria-label={`Why the rules are wrong for ${number}`} rows={2} maxLength={2000} value={reason} onChange={(e) => setReason(e.target.value)} />
          </label>
          <p className="note">Say so only if this text is about something else. It counts until the text changes. A change to such files is still stopped, after the agent was paid.</p>
          <div className="actions">
            <button type="button" aria-label={`The rules are wrong for ${number}`} disabled={busy || !reason.trim()} onClick={() => onOverrule(reason)}>
              {open.length === 1 ? "The rule is wrong" : "The rules are wrong"}
            </button>
          </div>
        </form>
      )}
    </>
  );
}

export function Duplicates({ repository, item }: { repository: string; item: ReleasePreview }) {
  const { similar } = item.details!;
  if (similar.length === 0) return null;
  return (
    <div className="note">
      Perhaps the same as:
      <ul>
        {similar.map((other) => (
          <li key={other.number}>
            <ItemLink repository={repository} number={other.number} title={other.title} /> <Badge>{other.state}</Badge>
          </li>
        ))}
      </ul>
    </div>
  );
}

const euros = (microeuro: bigint) => `€${(Number(microeuro) / 1e6).toFixed(2)}`;

/** The estimate for the items that are ticked. types has the one of each, or "". */
export function Costs({ cost, types }: { cost: ReleaseCost; types: string[] }) {
  const estimates = types.map((type) => cost.estimates.find((e) => e.type === type && e.runs > 0));
  const known = estimates.filter((e) => e !== undefined);
  const sum = (of: (e: (typeof known)[number]) => bigint) => known.reduce((all, e) => all + of(e), 0n);
  const median = sum((e) => e.medianMicroeuro);
  const most = cost.runLimitMicroeuro * BigInt(types.length);
  const unknown = types.length - known.length;
  const sources = [...new Map(known.map((e) => [e.type, e])).values()];
  return (
    <Section title="What it will probably cost">
      {cost.free ? (
        <p>Nothing: tada starts runs in this repository without a paid model.</p>
      ) : types.length === 0 ? (
        <p className="note">Tick an item to see it.</p>
      ) : (
        <>
          {known.length > 0 && (
            <p>
              <strong>About {euros(median)}</strong> for {known.length === 1 ? "1 item" : `${known.length} items`}, and {euros(sum((e) => e.highestMicroeuro))} if each costs as much as the most expensive run so far.
            </p>
          )}
          {sources.map((e) => (
            <p key={e.type} className="note">
              <Text>{e.type}</Text>: the middle of the last {e.runs} runs with the model <Text>{cost.model}</Text>, {e.elsewhere ? "from all repositories, because this one has too few" : "in this repository"}.
            </p>
          ))}
          {unknown > 0 && (
            <p>
              <strong>No estimate for {unknown === 1 ? "1 item" : `${unknown} items`}:</strong> {cost.model ? "there are too few earlier runs of that type with this model, or the type is not chosen yet." : "no model is set that can work here."}
            </p>
          )}
          <p className="note">
            At most {euros(most)}, because a run ends at {euros(cost.runLimitMicroeuro)}. Of the limit of {euros(cost.dayLimitMicroeuro)} for 24 hours, {euros(cost.dayLeftMicroeuro)} are left.
          </p>
          {(median > cost.dayLeftMicroeuro || cost.dayLeftMicroeuro < cost.runLimitMicroeuro) && <p className="warning">The limit for 24 hours does not allow all of it now. Some items will begin later.</p>}
        </>
      )}
    </Section>
  );
}
