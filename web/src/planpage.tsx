import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import { useLoad, type Api } from "./api";
import type { Plan, PlanChange, PlanItem, PlanRound } from "./gen/tada/v1/plan_pb";
import { Values } from "./history";
import { Block, Text } from "./text";
import { backlogAddress, Badge, ItemLink, Link, mayChange, Problem, Section, Time } from "./ui";

/** The address of the page of a plan, by its epic or its specification. */
export const planAddress = (repository: string, number: string) => backlogAddress(repository, `${number}/plan`);

/** The plan as it is now, what each round changed, and the approval of a person. */
export function PlanPage({ api, repository, number, roles }: { api: Api; repository: string; number: string; roles: string[] }) {
  const loaded = useLoad(() => api.plans.getPlan({ repository, number }), `plan ${repository} ${number}`);
  const [saving, setSaving] = useState(false);
  const [refusal, setRefusal] = useState<ConnectError>();
  const plan = loaded.data?.plan;
  if (!plan) return loaded.error ? <Problem error={loaded.error} /> : <p className="note">Loading</p>;
  const busy = saving || loaded.loading;
  const drafts = plan.items.filter((item) => item.state === "draft");
  const running = plan.rounds.some((round) => !round.outcome);

  const approve = async () => {
    setSaving(true);
    setRefusal(undefined);
    try {
      // What this page shows, so that nobody approves what they have not seen.
      await api.plans.approvePlan({ repository, seen: [{ number: plan.number, version: plan.version }, ...drafts.map(({ number, version }) => ({ number, version }))] });
    } catch (e) {
      setRefusal(ConnectError.from(e));
    } finally {
      setSaving(false);
      loaded.reload(); // also after a refusal: the page then shows what is true now
    }
  };

  return (
    <>
      <p className="note">
        <Link to={backlogAddress(repository)}>
          Backlog of <Text>{repository}</Text>
        </Link>
      </p>
      <div className="title">
        <h1>
          <span className="note">
            Plan <Text>{plan.number}</Text>
          </span>{" "}
          <Text>{plan.title}</Text>
        </h1>
        <div className="choices">
          <button onClick={loaded.reload} disabled={busy}>
            Refresh
          </button>
        </div>
      </div>
      <p>
        <Badge>{plan.approvedAt ? "approved" : plan.state}</Badge> For the specification <ItemLink repository={repository} number={plan.specification} />, as the epic <ItemLink repository={repository} number={plan.number} />.
      </p>
      {loaded.error && <Problem error={loaded.error} />}
      {refusal && (
        <div className="warning">
          <strong>Nothing was approved.</strong> <Problem error={refusal} />
        </div>
      )}
      <Section title={`Faults: ${plan.faults.length}`} note="tada finds them by fixed rules in the plan as it is now. It does not judge whether an item does all that its part asks for.">
        {plan.faults.length > 0 && (
          <ul>
            {plan.faults.map((fault, i) => (
              <li key={i}>
                <Text>{fault}</Text>
              </li>
            ))}
          </ul>
        )}
      </Section>
      {plan.specificationChanged && <p className="warning">The specification has a new text since the last round. The faults count for the old one, until the next round begins.</p>}
      {plan.approvedAt ? (
        <p role="status">
          Approved by <Text>{plan.approvedBy}</Text>, <Time at={plan.approvedAt} />. No agent changes this plan any more. Release its items when tada should do them.
        </p>
      ) : (
        <Section title="Approve it, or have it changed">
          <p>
            An approval makes the {drafts.length} {drafts.length === 1 ? "draft" : "drafts"} and the epic ready, and no agent can change the plan after it. It releases nothing: that is a decision of its own.
          </p>
          {running && <p className="warning">An agent works on the plan now. An approval ends what it may change, at once.</p>}
          {mayChange(roles) ? (
            <button className="primary" disabled={busy} onClick={() => void approve()}>
              Approve the plan
            </button>
          ) : (
            <p className="note">You need the role operator to approve a plan.</p>
          )}
          <p className="note">For another round, write what should change:</p>
          <Block>{`tada rework --repo ${repository} --model <model> --request "<what to change>" ${plan.number}`}</Block>
        </Section>
      )}
      <Rounds repository={repository} rounds={plan.rounds} />
      <Section title={`Items: ${plan.items.length}`} note="In the order of the work.">
        <ul className="rows">
          {plan.items.map((item) => (
            <Item key={item.number} repository={repository} item={item} />
          ))}
        </ul>
      </Section>
      <NotCovered plan={plan} />
      <Section title="What the agent says about it">
        <Block>{plan.about}</Block>
      </Section>
    </>
  );
}

function Item({ repository, item }: { repository: string; item: PlanItem }) {
  return (
    <li>
      <ItemLink repository={repository} number={item.number} title={item.title} /> <Badge>{item.state}</Badge> {item.forPerson && <span className="tag">for a person</span>}{" "}
      {item.addedByPerson && <span className="tag">added by a person</span>} {item.editedByPerson && <span className="tag">edited by a person</span>}
      <p className="note">
        {!item.addedByPerson && (
          <>
            <Text>{item.work.replaceAll("_", " ") || "unknown work"}</Text>, about {item.lines} lines, {item.covers.length === 0 ? "covers no part" : `covers ${item.covers.length === 1 ? "part" : "parts"} ${item.covers.join(", ")}`}
          </>
        )}
        {item.waitsFor.length > 0 && (
          <>
            {!item.addedByPerson && ", "}waits for <Text>{item.waitsFor.join(", ")}</Text>
          </>
        )}
      </p>
      <details>
        <summary>Description and {item.criteria.length} criteria</summary>
        <Block>{item.description || "(empty)"}</Block>
        <ol>
          {item.criteria.map((criterion, i) => (
            <li key={i}>
              <Text>{criterion}</Text>
            </li>
          ))}
        </ol>
      </details>
    </li>
  );
}

function NotCovered({ plan }: { plan: Plan }) {
  return (
    <Section title={`Parts of the specification without an item: ${plan.notCovered.length}`}>
      <ul className="rows">
        {plan.notCovered.map((part) => (
          <li key={part.number}>
            <strong>Part {part.number}</strong> {part.reason ? <Text>{part.reason}</Text> : <Badge>forgotten</Badge>}
            <Block>{part.text}</Block>
          </li>
        ))}
      </ul>
    </Section>
  );
}

function Rounds({ repository, rounds }: { repository: string; rounds: PlanRound[] }) {
  if (rounds.length === 0) return null;
  return (
    <Section title={`Rounds: ${rounds.length}`} note="What an agent changed after the request of a person, the newest first.">
      <ul className="rows">
        {rounds.map((round, i) => (
          <li key={round.number}>
            <strong>Round {round.number}</strong>{" "}
            <span className="note">
              <Text>{round.startedBy}</Text>, <Time at={round.startedAt} />, <Link to={`/runs/${round.runId}`}>its run</Link>
            </span>{" "}
            <Badge>{round.outcome || "running"}</Badge>
            {round.outcome && round.outcome !== "succeeded" && (
              <p className="warning">
                This round did not end normally. What it had changed until then is stored. <Text>{round.reason}</Text>
              </p>
            )}
            {round.request ? <Block>{round.request}</Block> : <p className="note">No request: only the specification was changed.</p>}
            {round.changedParts && (
              <>
                <p className="note">New in the specification, says tada:</p>
                <Block>{round.changedParts}</Block>
              </>
            )}
            <p className="note">
              Faults: {round.faultsBefore} before{round.outcome && `, ${round.faultsAfter} after`}
            </p>
            <details open={i === 0}>
              <summary>
                {round.changes.length} {round.changes.length === 1 ? "item" : "items"} changed
              </summary>
              <ul className="rows">
                {round.changes.map((change) => (
                  <Change key={change.number} repository={repository} change={change} />
                ))}
              </ul>
            </details>
          </li>
        ))}
      </ul>
    </Section>
  );
}

function Change({ repository, change }: { repository: string; change: PlanChange }) {
  return (
    <li>
      <ItemLink repository={repository} number={change.number} title={change.title} /> {change.added && <Badge>added</Badge>} {change.removed && <Badge>removed</Badge>} {change.moved && !change.added && <Badge>moved</Badge>}{" "}
      {change.editedByPerson && <span className="tag">a person had edited it</span>}
      {change.removed && (
        <p>
          Reason: <Text>{change.reason}</Text>
        </p>
      )}
      {!change.added &&
        change.fields.map((field) => (
          <div key={field.name}>
            <Text>{field.name}</Text>: <Values before={field.before} after={field.after} />
          </div>
        ))}
    </li>
  );
}
