import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import { AnswerRun } from "./answer";
import { useLoad, type Api } from "./api";
import type { ClosedItem, ListWaitingResponse, RunToAnswer, WaitingChange, WaitingItem } from "./gen/tada/v1/overview_pb";
import { Live, News, same, useHold, useLive, type Rules } from "./live";
import { ModeControl } from "./mode";
import { ReviewControl } from "./review";
import { RequestEntry } from "./requests";
import { Block, Text } from "./text";
import { backlogAddress, ItemLink, Link, mayChange, Problem, Section, Time } from "./ui";

/** What the page shows of something that a person has open. A form inside of it has a name that is not here, and needs none. */
const entry = (data: ListWaitingResponse, held: string) => [
  data.runs.filter((run) => held === `run ${run.runId}` || (run.kind === "plan" && held === `plans ${run.repository}`)),
  data.requests.filter(({ request }) => held === `request ${request!.number}`),
];

const rules: Rules<ListWaitingResponse> = {
  goesOn: () => true,
  mayReplace: (shown, next, held) => held.every((one) => same(entry(shown, one), entry(next, one))),
};

const quickOf = (data: ListWaitingResponse) => data.runs.filter((run) => run.kind !== "takeover").length + data.requests.length + data.changes.length + data.closed.length;

/**
 * Everything that waits for a person, in all repositories: quick decisions first,
 * and apart from them the items that are work (ADR-0040).
 */
export function Waiting({ api, roles }: { api: Api; roles: string[] }) {
  const { data, error, loading, reload, news, holds } = useLive((options) => api.overview.listWaiting({}, options), "waiting", rules);
  const [saving, setSaving] = useState(false);
  const [refusal, setRefusal] = useState<ConnectError>();
  if (!data) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  const busy = loading || saving;
  /** Returns whether it was done. After a refusal the page keeps what the person wrote. */
  const write = async (work: () => Promise<unknown>) => {
    setSaving(true);
    setRefusal(undefined);
    try {
      await work();
      reload();
      return true;
    } catch (e) {
      setRefusal(ConnectError.from(e));
      return false;
    } finally {
      setSaving(false);
    }
  };
  const plans = data.runs.filter((run) => run.kind === "plan");
  const questions = data.runs.filter((run) => run.kind === "question");
  const paused = data.runs.filter((run) => run.kind === "pause");
  const taken = data.runs.filter((run) => run.kind === "takeover");
  const quick = quickOf(data);
  return (
    <Live holds={holds}>
      <div className="title">
        <h1>Waiting for me</h1>
        <button onClick={reload} disabled={busy}>
          Refresh
        </button>
      </div>
      {error && <Problem error={error} />}
      {refusal && <Problem error={refusal} />}
      {news && (
        <News busy={busy} onShow={reload}>
          What you have open here has changed, or does not wait any more. Quick decisions now: {quickOf(news)}. The page does not show it yet, so that nothing changes while you read or write. A text that you have not sent can be lost when you load it.
        </News>
      )}
      {data.more && <p className="warning">Each list ends after 100 entries, and at least one of them has more.</p>}
      <h2>Quick decisions: {quick}</h2>
      {quick === 0 && <p className="note">Nothing waits for a decision.</p>}
      {questions.length > 0 && (
        <Section title={`Questions of agents: ${questions.length}`} note="Each run goes on as soon as it has its answers.">
          <Runs api={api} runs={questions} roles={roles} busy={busy} onDone={reload} />
        </Section>
      )}
      {plans.length > 0 && (
        <Section title={`Plans: ${plans.length}`} note="No code changes before your yes.">
          {mayChange(roles) && <AllGo plans={plans} busy={busy} onGo={(repository, runs) => write(() => api.release.changeMode({ repository, mode: "auto", items: runs.map((r) => ({ number: r.item, version: r.itemVersion })) }))} />}
          <Runs api={api} runs={plans} roles={roles} busy={busy} onDone={reload} />
        </Section>
      )}
      {paused.length > 0 && (
        <Section title={`Paused runs: ${paused.length}`} note="Somebody paused them. Each goes on when a person says so, on its page.">
          <Stopped runs={paused} />
        </Section>
      )}
      {data.requests.length > 0 && (
        <Section title={`Requests: ${data.requests.length}`} note="An item begins only when each request that it waits for has a yes.">
          <ul className="rows">
            {data.requests.map(({ repository, request }) => (
              <RequestEntry
                key={`${repository} ${request!.number}`}
                repository={repository}
                request={request!}
                roles={roles}
                busy={busy}
                onAnswer={mayChange(roles) ? (answer, reason) => write(() => api.backlog.answerRequest({ repository, number: request!.number, version: request!.version, answer, reason })) : undefined}
              />
            ))}
          </ul>
        </Section>
      )}
      {data.changes.length > 0 && (
        <Section title={`Changes: ${data.changes.length}`} note="You approve or reject a change on its page, where you see the difference.">
          <ul className="rows">
            {data.changes.map((change) => (
              <Change key={change.runId} change={change} />
            ))}
          </ul>
        </Section>
      )}
      {data.closed.length > 0 && (
        <Section title={`Closed without a change: ${data.closed.length}`} note="You released these items or started their runs, and the agent found nothing to do. Nothing has checked its reason. If it is wrong, open the item, make it ready again and say what is missing.">
          <ul className="rows">
            {data.closed.map((item) => (
              <Closed key={item.runId} item={item} busy={busy} onAgree={mayChange(roles) ? () => write(() => api.overview.agreeNothingToDo({ runId: item.runId })) : undefined} />
            ))}
          </ul>
        </Section>
      )}
      <h2>Work for a person: {data.items.length + taken.length}</h2>
      {taken.length > 0 && (
        <Section title={`Runs that a person has: ${taken.length}`} note="Somebody took them over, and hands each one back from their own clone. Its page says who, and how.">
          <Stopped runs={taken} />
        </Section>
      )}
      {data.items.length + taken.length === 0 && <p className="note">No item needs a person.</p>}
      {data.items.length > 0 && (
        <Section title="Items" note="They take longer than a decision.">
          <ul className="rows">
            {data.items.map((item) => (
              <li key={`${item.repository} ${item.number}`}>
                <ItemLink repository={item.repository} number={item.number} title={item.title} />
                <span className="under">
                  <Text>{`${item.repository}: ${reasonsOf(item).join(", ")}`}</Text>
                </span>
              </li>
            ))}
          </ul>
        </Section>
      )}
      {data.drafts.length > 0 && (
        <Section title="Drafts" note="Somebody or an agent proposed them. They begin only if a person wants them.">
          <ul className="rows">
            {data.drafts.map(({ repository, drafts }) => (
              <li key={repository}>
                <Link to={backlogAddress(repository)}>
                  <Text>{repository}</Text>
                </Link>
                : {drafts}
              </li>
            ))}
          </ul>
        </Section>
      )}
    </Live>
  );
}

function Stopped({ runs }: { runs: RunToAnswer[] }) {
  return (
    <ul className="rows">
      {runs.map((run) => (
        <li key={run.runId}>
          <Link to={`/runs/${run.runId}`}>
            <Text>{run.title}</Text>
          </Link>
          <span className="under">
            <Text>{`${run.repository}, ${run.item}`}</Text>, since <Time at={run.since} />
          </span>
        </li>
      ))}
    </ul>
  );
}

function reasonsOf(item: WaitingItem): string[] {
  const reasons: string[] = [];
  if (item.state === "needs_person") reasons.push("somebody must look at it before it goes on");
  if (item.state === "needs_info") reasons.push("information is missing");
  if (item.forPerson) reasons.push("only a person can do it");
  if (item.openQuestions > 0) reasons.push(item.openQuestions === 1 ? "a question is open" : `${item.openQuestions} questions are open`);
  return reasons;
}

/** One question for all plans of a repository, for example in the evening. */
function AllGo({ plans, busy, onGo }: { plans: RunToAnswer[]; busy: boolean; onGo: (repository: string, runs: RunToAnswer[]) => Promise<boolean> }) {
  const [asking, setAsking] = useState<string>();
  useHold(`plans ${asking}`, asking !== undefined);
  const all = new Map<string, RunToAnswer[]>();
  for (const plan of plans) all.set(plan.repository, [...(all.get(plan.repository) ?? []), plan]);
  return (
    <>
      {[...all].map(([repository, runs]) => {
        if (runs.length < 2) return null;
        if (asking !== repository)
          return (
            <div key={repository} className="actions">
              <button disabled={busy} onClick={() => setAsking(repository)}>
                All {runs.length} plans of <Text>{repository}</Text> go
              </button>
            </div>
          );
        return (
          <div key={repository} className="confirm">
            <p>
              The mode of these items becomes auto. The agents begin with their plans as they are, also those that you have not read, and no longer stop for you: <Text>{runs.map((r) => r.item).join(", ")}</Text>
            </p>
            <div className="actions">
              <button className="primary" disabled={busy} onClick={() => void onGo(repository, runs).then((done) => done && setAsking(undefined))}>
                Yes, all {runs.length} go
              </button>
              <button onClick={() => setAsking(undefined)}>Cancel</button>
            </div>
          </div>
        );
      })}
    </>
  );
}

function Runs({ api, runs, roles, busy, onDone }: { api: Api; runs: RunToAnswer[]; roles: string[]; busy: boolean; onDone: () => void }) {
  const [open, setOpen] = useState<string>();
  useHold(`run ${open}`, open !== undefined);
  return (
    <ul className="rows">
      {runs.map((run) => (
        <li key={run.runId}>
          <ItemLink repository={run.repository} number={run.item} title={run.title} />
          <span className="under">
            <Text>{run.repository}</Text>, since <Time at={run.since} />, <Link to={`/runs/${run.runId}`}>its run</Link>
          </span>
          <button aria-expanded={open === run.runId} aria-label={`${open === run.runId ? "Close" : "Read"} ${run.item}`} onClick={() => setOpen(open === run.runId ? undefined : run.runId)}>
            {open === run.runId ? "Close" : run.kind === "plan" ? "Read the plan" : "Read the question"}
          </button>
          {open === run.runId && <OneRun api={api} run={run} roles={roles} busy={busy} onDone={onDone} />}
        </li>
      ))}
    </ul>
  );
}

/** The item next to the plan and the questions, from the same moment as the answer. */
function OneRun({ api, run, roles, busy, onDone }: { api: Api; run: RunToAnswer; roles: string[]; busy: boolean; onDone: () => void }) {
  const { data, error, loading, reload } = useLoad(async () => {
    const [now, item] = await Promise.all([api.runs.getRun({ runId: run.runId }), api.backlog.getItem({ repository: run.repository, number: run.item })]);
    return { now, details: item.details! };
  }, `${run.runId} ${run.itemVersion}`);
  if (!data) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  const { now, details } = data;
  if (!now.wait) return <p className="note">It does not wait any more.</p>;
  // The item can have a newer text than the one that the answer names.
  const same = details.item!.version === now.wait.itemVersion;
  return (
    <>
      {error && <Problem error={error} />}
      <button onClick={reload} disabled={loading}>
        Load it again
      </button>
      <h3>
        The item <Text>{run.item}</Text>
      </h3>
      <Block>{details.description || "(empty)"}</Block>
      {details.acceptanceCriteria.length > 0 && (
        <ol>
          {details.acceptanceCriteria.map((c) => (
            <li key={c.number} value={c.number}>
              <Text>{c.text}</Text>
            </li>
          ))}
        </ol>
      )}
      {details.comments.length > 0 && (
        <>
          <h3>Remarks on the item</h3>
          <ul className="rows">
            {details.comments.map((c, i) => (
              <li key={i}>
                <span className="under">
                  <Text>{c.author}</Text>, <Time at={c.createdAt} />
                </span>
                <Block>{c.text}</Block>
              </li>
            ))}
          </ul>
        </>
      )}
      {!same && <p className="warning">The item changed while the page loaded. Load it again before you answer.</p>}
      <AnswerRun key={now.wait.itemVersion} api={api} run={run.runId} wait={now.wait} roles={roles} busy={busy || loading || !same} onAnswered={onDone} />
      <p>
        Mode: <ModeControl api={api} repository={run.repository} number={run.item} version={now.itemVersion} mode={now.mode} plan={now.wait.kind === "plan"} roles={roles} busy={busy || loading || !same} onChanged={onDone} />
      </p>
      {now.review && (
        <p>
          Review: <ReviewControl api={api} repository={run.repository} number={run.item} version={now.itemVersion} review={now.review} roles={roles} busy={busy || loading || !same} onChanged={onDone} />
        </p>
      )}
    </>
  );
}

function Closed({ item, busy, onAgree }: { item: ClosedItem; busy: boolean; onAgree?: () => Promise<boolean> }) {
  return (
    <li>
      <ItemLink repository={item.repository} number={item.number} title={item.title} />
      <span className="under">
        <Text>{item.repository}</Text>, <Time at={item.closedAt} />, <Link to={`/runs/${item.runId}`}>its run</Link>
      </span>
      <Block>{item.reason}</Block>
      {onAgree && (
        <button aria-label={`Agreed: ${item.number}`} disabled={busy} onClick={() => void onAgree()}>
          Agreed
        </button>
      )}
    </li>
  );
}

function Change({ change }: { change: WaitingChange }) {
  const why = [...change.problems, ...change.needsPerson];
  return (
    <li>
      <Link to={`/runs/${change.runId}`}>
        <Text>{change.title}</Text>
      </Link>
      <span className="under">
        <Text>{change.repository}</Text>, since <Time at={change.since} />
        {change.problems.length > 0 && ". It cannot be approved, only rejected"}
      </span>
      {why.length > 0 && (
        <ul className="note">
          {why.map((text, i) => (
            <li key={i}>
              <Text>{text}</Text>
            </li>
          ))}
        </ul>
      )}
    </li>
  );
}
