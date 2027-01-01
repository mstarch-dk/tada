import { type ReactNode, useMemo, useState } from "react";
import type { Api } from "./api";
import { AnswerRun } from "./answer";
import { attention, Changed, ChangeRecord, gateName, listed, many, outcomes, reviewed, Reviewer, tierText } from "./change";
import { Decision } from "./decision";
import { openAtFirst, parseDiff } from "./diff";
import { Evidence } from "./evidence";
import type { GetChangeResponse } from "./gen/tada/v1/change_pb";
import type { GetRunResponse, Step } from "./gen/tada/v1/run_pb";
import { Live, News, same, useLive, type Rules } from "./live";
import { ModeControl } from "./mode";
import { AskForReview, ReviewControl, reviewText, Rounds } from "./review";
import { Interventions, ResumeRun, Steer } from "./steer";
import { Block, Source, Text } from "./text";
import { Badge, duration, euro, Fold, ItemLink, Jump, Problem, Section, Time } from "./ui";

interface Shown {
  run: GetRunResponse;
  change: GetChangeResponse;
}

/** What the forms of the page are about, and whether they are there. */
const subject = ({ run, change }: Shown) => {
  const agent = run.steps.findLast((step) => step.status === "running" && step.agent && !step.agent.reason);
  return [change.tree, change.decision, change.promotion, goesOn(run), run.wait, run.pause, run.canPause, run.canTakeOver, agent?.id, agent?.agent?.interruptRequested, run.itemVersion, run.mode, run.review, run.reviewRounds];
};

const goesOn = (run: GetRunResponse) => ["queued", "running", "waiting"].includes(run.status);

const rules: Rules<Shown> = {
  // Afterwards the page never changes by itself, so neither does a change that somebody decides about.
  goesOn: ({ run }) => goesOn(run),
  mayReplace(shown, next, held) {
    const { change, run } = shown;
    if (change.tree && change.tree !== next.change.tree) return false;
    if (change.tree && !change.decision && !change.promotion && !same(change, next.change)) return false;
    // A plan or a question that somebody reads: another one must not come under the same button.
    if (run.wait && next.run.wait && !same(run.wait, next.run.wait)) return false;
    return held.length === 0 || same(subject(shown), subject(next));
  },
};

export function RunPage({ api, id, roles }: { api: Api; id: string; roles: string[] }) {
  // Together, so that the page never shows the steps of one moment and the tree of another.
  // The change comes second: a run that has ended then always has its change.
  const { data, error, loading, reload, news, holds } = useLive<Shown>(
    async (options) => {
      const run = await api.runs.getRun({ runId: id }, options);
      return { run, change: await api.changes.getChange({ runId: id }, options) };
    },
    id,
    rules,
  );

  if (!data) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  const { run, change } = data;
  return (
    <Live holds={holds}>
      <div className="title">
        <h1>
          <Text>{run.title}</Text>
        </h1>
        <button onClick={reload} disabled={loading}>
          Refresh
        </button>
      </div>
      {error && <Problem error={error} />}
      {news && (
        <News busy={loading} onShow={reload}>
          {change.tree && change.tree !== news.change.tree ? "The change is another one now" : "There is something new"}: {standing(news.run, news.change, roles)}. The page does not show it yet, so that nothing changes while you read or write. A text that you have not sent can be lost when you load it.
        </News>
      )}
      <dl className="line">
        <Fact name="Run">
          <Badge>{run.status}</Badge>
        </Fact>
        <Fact name="Repository">
          <Text>{run.repository}</Text>
        </Fact>
        <Fact name="Item">
          {run.item && <ItemLink repository={run.repository} number={run.item} />} <Badge>{run.workItemState}</Badge>
        </Fact>
        <Fact name="Cost of the model">{euro(run.costMicroeuro)}</Fact>
        {run.mode && (
          <Fact name="Mode">
            {goesOn(run) ? (
              <ModeControl api={api} repository={run.repository} number={run.item} version={run.itemVersion} mode={run.mode} plan={run.wait?.kind === "plan"} roles={roles} busy={loading} onChanged={reload} />
            ) : (
              <Text>{run.mode}</Text>
            )}
          </Fact>
        )}
        {run.review && (
          <Fact name="Review">
            {goesOn(run) && !run.reviewRound ? (
              <ReviewControl api={api} repository={run.repository} number={run.item} version={run.itemVersion} review={run.review} roles={roles} busy={loading} onChanged={reload} />
            ) : (
              <Text>{reviewText(run.review)}</Text>
            )}
          </Fact>
        )}
        {change.sourceUrl && (
          <Fact name="From">
            <Source url={change.sourceUrl} />
          </Fact>
        )}
      </dl>
      {/* Another tree is another change: nothing of the person stays, such as an open form. */}
      <Body key={change.tree} api={api} id={id} run={run} change={change} roles={roles} busy={loading} reload={reload} />
    </Live>
  );
}

/** What the run needs now, in one sentence. */
function standing(run: GetRunResponse, change: GetChangeResponse, roles: string[]): ReactNode {
  switch (run.wait?.kind) {
    case undefined:
      break;
    case "takeover":
      return "A person has the run";
    case "pause":
      return "The run is paused";
    case "plan":
      return "The run waits for your yes to its plan";
    default:
      return "The run waits for your answer";
  }
  if (run.status === "queued") return "The run waits for its turn";
  const working = run.steps.findLast((step) => step.status === "running");
  if (run.status === "running")
    return (
      <>
        The run works{working && <>: <Text>{working.name}</Text>, attempt {working.attempt}</>}
      </>
    );
  if (!change.tree)
    return (
      <>
        The run has ended without a change: <Text>{gateName(run.status)}</Text>
      </>
    );
  const { decision, promotion, withoutApproval } = change;
  if (promotion?.status === "merged") return "The change is merged";
  if (promotion?.status === "closed") return "The pull request was closed without a merge";
  if (decision?.decision === "rejected") return "The change was rejected";
  if (promotion?.status === "open") return "The pull request is open, and waits for a merge on GitHub";
  if (change.problems.length > 0) return "The change cannot be approved";
  if (decision) return "The change is approved";
  if (withoutApproval && withoutApproval.needsPerson.length === 0) return "The change goes on without an approval";
  return roles.includes("approver") || roles.includes("admin") ? "The change waits for your decision" : "The change waits for a decision";
}

function Body({ api, id, run, change, roles, busy, reload }: { api: Api; id: string; run: GetRunResponse; change: GetChangeResponse; roles: string[]; busy: boolean; reload: () => void }) {
  const files = useMemo(() => parseDiff(change.diff), [change.diff]);
  const [opened, setOpened] = useState<ReadonlySet<number>>(() => openAtFirst(files));
  // Also a file that was closed again was looked at.
  const [looked, setLooked] = useState(opened);
  const open = (now: ReadonlySet<number>) => {
    setOpened(now);
    setLooked(new Set([...looked, ...now]));
  };
  const ready = !!change.tree;
  const look = ready ? attention(change, id) : [];
  const problems = change.promotion?.status === "merged" ? [] : change.problems;
  const added = change.files.reduce((sum, f) => sum + f.addedLines, 0);
  const removed = change.files.reduce((sum, f) => sum + f.removedLines, 0);
  return (
    <>
      <section className="now" id="decision">
        <h2>{standing(run, change, roles)}</h2>
        {run.endReason && <Block>{run.endReason}</Block>}
        {ready && (
          <ul className="summary">
            {change.tier && (
              <li>
                <Jump to="tier">
                  <Text>{`Risk tier: ${tierText(change)}`}</Text>
                </Jump>
              </li>
            )}
            <li>{look.length > 0 ? <Jump to="look">{many(look.length, "thing")} to look at first</Jump> : "Nothing stands out"}</li>
            <li>
              <Jump to="gates">
                Gates: <Text>{outcomes(change.gates) || "none has run"}</Text>
              </Jump>
            </li>
            <li>
              <Jump to="reviewer">Reviewer: {reviewed(change.review)}</Jump>
            </li>
            <li>
              <Jump to="difference">
                Difference: {many(change.files.length, "file")}, +{added.toLocaleString("en")} −{removed.toLocaleString("en")}
              </Jump>
            </li>
          </ul>
        )}
        {problems.length > 0 && (
          <div className="warning">
            <h3>Cannot be approved</h3>
            <ul>
              {problems.map((problem, i) => (
                <li key={i}>
                  <Text>{problem}</Text>
                </li>
              ))}
            </ul>
          </div>
        )}
        {run.wait &&
          (run.wait.kind === "pause" || run.wait.kind === "takeover" ? (
            <ResumeRun api={api} id={id} wait={run.wait} roles={roles} busy={busy} onDone={reload} />
          ) : (
            <AnswerRun key={run.wait.itemVersion} api={api} run={id} wait={run.wait} roles={roles} busy={busy} onAnswered={reload} />
          ))}
        {ready && <Decision api={api} run={id} change={change} roles={roles} unopened={files.filter((_, i) => !looked.has(i)).map((f) => f.name)} onDecided={reload} />}
        <Rounds run={run} />
        {ready && <AskForReview api={api} id={id} run={run} roles={roles} busy={busy} onStarted={reload} />}
      </section>
      <Steer api={api} id={id} run={run} roles={roles} busy={busy} onDone={reload} />
      {look.length > 0 && (
        <Section title="Look here first" id="look">
          <ul className="look">
            {look.map((one, i) => (
              <li key={i}>{one}</li>
            ))}
          </ul>
        </Section>
      )}
      {ready && <Changed change={change} files={files} opened={opened} onOpened={open} />}
      {!ready && <Steps run={run} open />}
      <h2>Checks</h2>
      {ready && <Reviewer change={change} />}
      <Gates api={api} run={run} change={change} open={!ready} />
      <NotChecked run={run} change={change} />
      {ready && <RequiredChecks change={change} />}
      {ready && (
        <p>
          <Jump to="decision">Back to the decision</Jump>
        </p>
      )}
      {(ready || run.interventions.length > 0) && <h2>Record</h2>}
      {ready && <ChangeRecord change={change} />}
      <Interventions run={run} />
      {ready && <Steps run={run} open={false} />}
    </>
  );
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div>
      <dt>{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}

/** The newest attempt with gates first. */
const judged = (run: GetRunResponse) => run.steps.filter((step) => step.gates.length > 0).reverse();

function Gates({ api, run, change, open }: { api: Api; run: GetRunResponse; change: GetChangeResponse; open: boolean }) {
  const [last, ...earlier] = judged(run);
  const above = change.tree ? listed(change) : new Set<string>();
  const skipped = change.notApplied;
  return (
    <Fold
      id="gates"
      title="Gates"
      result={last ? <Text>{`${outcomes(last.gates)}${skipped.length > 0 ? `, ${skipped.length} did not apply` : ""}${earlier.length > 0 ? `, after ${many(earlier.length, "earlier attempt")}` : ""}`}</Text> : "none has run"}
      open={open}
    >
      {last ? <GateTable key={last.id} api={api} step={last} above={above} /> : <p className="note">No gate has run.</p>}
      {earlier.map((step) => (
        <details key={step.id}>
          <summary>
            Earlier: <Text>{step.name}</Text>, attempt {step.attempt}: <Text>{outcomes(step.gates)}</Text>
          </summary>
          <GateTable api={api} step={step} />
        </details>
      ))}
      {skipped.length > 0 && (
        <details>
          <summary>Gates that did not apply to this change: {skipped.length}</summary>
          <ul>
            {skipped.map((g) => (
              <li key={g.gate}>
                <strong>
                  <Text>{gateName(g.gate)}</Text>
                </strong>
                : <Text>{g.why}</Text>
                <span className="under">
                  It applies if:{" "}
                  <code>
                    <Text>{g.when}</Text>
                  </code>
                </span>
              </li>
            ))}
          </ul>
        </details>
      )}
    </Fold>
  );
}

/** What GitHub demands and tada does not check: it can still stop a change that passed here. */
function RequiredChecks({ change }: { change: GetChangeResponse }) {
  const checks = change.requiredChecks;
  if (!checks) return null;
  const open = checks.notCovered;
  return (
    <Fold
      title="Required checks on GitHub that can still fail"
      result={!checks.compared ? "nobody has compared them with those of tada" : open.length === 0 ? "none, tada checks the same" : <Text>{open.map((c) => c.name).join(", ")}</Text>}
    >
      {!checks.compared && <p>The environment of this repository does not say what GitHub demands, so each check there can fail.</p>}
      {open.length > 0 && (
        <>
          <p className="note">The same for each change of this repository. This is what tada does not check:</p>
          <ul>
            {open.map((c) => (
              <li key={c.name}>
                <strong>
                  <Text>{c.name}</Text>
                </strong>
                : <Text>{c.missing.join(". ")}</Text>
              </li>
            ))}
          </ul>
        </>
      )}
    </Fold>
  );
}

/** above has the gates whose summary the page has shown already. */
function GateTable({ api, step, above }: { api: Api; step: Step; above?: Set<string> }) {
  return (
    <>
      <p className="note">
        For the tree <code className="tree">{step.gates[0]?.treeHash}</code>. After the first gate that fails, the others do not run. After the last try of the agent they do, if a person can accept what failed.
      </p>
      <table>
        <tbody>
          {step.gates.map((gate) => (
            <tr key={gate.gate}>
              <th scope="row">
                <Text>{gateName(gate.gate)}</Text>
              </th>
              <td>
                <Badge>{gate.outcome}</Badge>
              </td>
              <td className="wide">
                {above?.has(gate.gate) ? <Jump to="look">Stands above</Jump> : <Block>{gate.summary}</Block>}
                {gate.evidenceKey && <Evidence api={api} step={step.id} gate={gate.gate} />}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

function NotChecked({ run, change }: { run: GetRunResponse; change: GetChangeResponse }) {
  // Of the tree that a person decides about; before there is one, of the last attempt.
  const gates = change.gates.length > 0 ? change.gates : (judged(run)[0]?.gates ?? []);
  if (gates.length === 0) return null;
  const said = [...gates.flatMap((g) => g.notChecked.map((text) => ({ by: gateName(g.gate), text }))), ...(change.review?.notChecked ?? []).map((text) => ({ by: "reviewer", text }))];
  return (
    <Fold title="Not checked" result={many(said.length + 1, "point")}>
      <ul className="not-checked">
        {said.map(({ by, text }, i) => (
          <li key={i}>
            <strong>
              <Text>{by}</Text>
            </strong>
            : <Text>{text}</Text>
          </li>
        ))}
        <li>No gate judges whether the explanation of the agent is true, or whether this is what was asked for.</li>
      </ul>
    </Fold>
  );
}

function Steps({ run, open }: { run: GetRunResponse; open: boolean }) {
  return (
    <Fold title="Steps" result={run.steps.length === 0 ? "none yet" : `${many(run.steps.length, "step")}, ${euro(run.costMicroeuro)}`} open={open}>
      {run.steps.length === 0 ? (
        <p className="note">The run has not begun.</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>Step</th>
              <th>Status</th>
              <th>Started</th>
              <th>Time</th>
              <th className="number">Cost</th>
            </tr>
          </thead>
          <tbody>
            {run.steps.map((step) => (
              <tr key={step.id}>
                <td>
                  <Text>{step.name}</Text> <span className="note">{step.attempt}</span>
                </td>
                <td>
                  <Badge>{step.status}</Badge>
                  {step.agent && (
                    <div className="under">
                      agent <Text>{step.agent.reason || "works"}</Text>, {String(step.agent.events)} events
                      {step.agent.messages > 0 && `, ${step.agent.messages} messages of a person`}
                      {step.agent.cutModelAnswers > 0 && <div>Answers of the model that were cut off at their limit: {step.agent.cutModelAnswers}</div>}
                      {step.agent.cutToolAnswers > 0 && <div>Answers of tools that the agent did not get as a whole: {step.agent.cutToolAnswers}</div>}
                      {step.agent.detail && <Block>{step.agent.detail}</Block>}
                    </div>
                  )}
                  {step.endReason && <Block>{step.endReason}</Block>}
                </td>
                <td>
                  <Time at={step.startedAt} />
                </td>
                <td>{duration(step.startedAt, step.endedAt)}</td>
                <td className="number">{euro(step.costMicroeuro)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Fold>
  );
}
