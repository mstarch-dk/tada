import type { ReactNode } from "react";
import type { Api } from "./api";
import { useLoad } from "./api";
import { AnswerRun } from "./answer";
import { accepting, Decision } from "./decision";
import { Diff } from "./diff";
import { Evidence } from "./evidence";
import type { ChangedFile, ChangedTests, Criteria, Dependencies, GetChangeResponse, Review, RiskTier } from "./gen/tada/v1/change_pb";
import type { GetRunResponse, Step } from "./gen/tada/v1/run_pb";
import { ModeControl } from "./mode";
import { ReviewControl, reviewText } from "./review";
import { Interventions, ResumeRun, Steer } from "./steer";
import { Block, Note, Source, Text } from "./text";
import { Badge, duration, euro, ItemLink, Problem, Section, Time } from "./ui";

export function RunPage({ api, id, roles }: { api: Api; id: string; roles: string[] }) {
  // Together, so that the page never shows the steps of one moment and the tree of another.
  const { data, error, loading, reload } = useLoad(async () => {
    const [run, change] = await Promise.all([api.runs.getRun({ runId: id }), api.changes.getChange({ runId: id })]);
    return { run, change };
  }, id);

  if (!data) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  const { run, change } = data;
  return (
    <>
      <div className="title">
        <h1>
          <Text>{run.title}</Text>
        </h1>
        <button onClick={reload} disabled={loading}>
          Refresh
        </button>
      </div>
      {error && <Problem error={error} />}
      <dl className="facts">
        <Fact name="Run">
          <Badge>{run.status}</Badge>
        </Fact>
        <Fact name="Repository">
          <Text>{run.repository}</Text>
        </Fact>
        <Fact name="Work item">
          <Badge>{run.workItemState}</Badge>
        </Fact>
        <Fact name="Cost of the model">{euro(run.costMicroeuro)}</Fact>
        {run.mode && (
          <Fact name="Mode">
            {["queued", "running", "waiting"].includes(run.status) ? (
              <ModeControl api={api} repository={run.repository} number={run.item} version={run.itemVersion} mode={run.mode} plan={run.wait?.kind === "plan"} roles={roles} busy={loading} onChanged={reload} />
            ) : (
              <Text>{run.mode}</Text>
            )}
          </Fact>
        )}
        {run.review && (
          <Fact name="Review">
            {["queued", "running", "waiting"].includes(run.status) ? (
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
      {run.endReason && <Block>{run.endReason}</Block>}
      {run.wait && (
        <Section title={run.wait.kind === "takeover" ? "A person has the run" : run.wait.kind === "pause" ? "The run is paused" : run.wait.kind === "plan" ? "The run waits for your yes to its plan" : "The run waits for your answer"}>
          <p>
            The item: <ItemLink repository={run.repository} number={run.item} title={run.title} />
          </p>
          {run.wait.kind === "pause" || run.wait.kind === "takeover" ? (
            <ResumeRun api={api} id={id} wait={run.wait} roles={roles} busy={loading} onDone={reload} />
          ) : (
            <AnswerRun key={run.wait.itemVersion} api={api} run={id} wait={run.wait} roles={roles} busy={loading} onAnswered={reload} />
          )}
        </Section>
      )}
      <Steer api={api} id={id} run={run} roles={roles} busy={loading} onDone={reload} />
      {change.problems.length > 0 && change.promotion?.status !== "merged" && (
        <div className="warning">
          <h2>Cannot be approved</h2>
          <ul>
            {change.problems.map((problem, i) => (
              <li key={i}>
                <Text>{problem}</Text>
              </li>
            ))}
          </ul>
        </div>
      )}
      {change.tree && <Change run={id} change={change} />}
      <Gates api={api} run={run} />
      <Skipped change={change} />
      <Findings run={run} reviewed={!!change.review} />
      <NotChecked run={run} change={change} />
      <Interventions run={run} />
      <Steps run={run} />
      {change.tree && (
        <>
          <Section title="The pull request, as others will see it">
            <p>
              <strong>
                <Text>{change.pullRequestTitle}</Text>
              </strong>
            </p>
            <Block>{change.pullRequestBody}</Block>
          </Section>
          <Decision key={change.tree} api={api} run={id} change={change} roles={roles} onDecided={reload} />
        </>
      )}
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

/** What changed in a file. The page offers no download: it would come from the address of tada (threat T12). */
function Shown({ file, run, number }: { file: ChangedFile; run: string; number: number }) {
  return (
    <>
      {file.binary || file.notShown ? (
        <>
          <Text>{file.type || "unknown"}</Text>, {file.size.toLocaleString("en")} bytes, before {file.oldSize.toLocaleString("en")}
        </>
      ) : (
        `+${file.addedLines} −${file.removedLines}`
      )}
      {file.program && <strong className="under">Can run as a program</strong>}
      {file.unseen && (
        <span className="under">
          <strong>{file.notShown === "too_long" ? "The difference is too long for this page" : "The difference does not show its content"}</strong>. To look at it:{" "}
          <code>
            tada file {run} {number} &lt;new file&gt;
          </code>
        </span>
      )}
    </>
  );
}

function Packages({ dependencies }: { dependencies?: Dependencies }) {
  if (!dependencies) return <p className="warning">No gate looked at them. Look for them in the difference.</p>;
  if (dependencies.packages.length === 0) return <p>None.</p>;
  return (
    <table className="files">
      <thead>
        <tr>
          <th>Package</th>
          <th>Version</th>
          <th>Licence</th>
          <th>Published</th>
        </tr>
      </thead>
      <tbody>
        {dependencies.packages.map((p, i) => (
          <tr key={i}>
            <td>
              <Text>{p.system}</Text>{" "}
              <code>
                <Text>{p.name}</Text>
              </code>
              {!p.direct && <span className="under">Needed by another package</span>}
            </td>
            <td>
              <Text>{p.version}</Text>
              <span className="under">{p.before.length > 0 ? <Text>{`Before: ${p.before.join(", ")}`}</Text> : <strong>New</strong>}</span>
              {p.vulnerabilities.length > 0 && (
                <strong className="under">
                  <Text>{`Known vulnerabilities, as before: ${p.vulnerabilities.join(", ")}`}</Text>
                </strong>
              )}
            </td>
            <td>
              <Text>{p.licence}</Text>
            </td>
            <td>
              <Text>{p.published || "unknown"}</Text>
              {p.repairs.length > 0 && (
                <strong className="under">
                  <Text>{`Newer than this repository wants. Let through because no older version repairs ${p.repairs.join(", ")}`}</Text>
                </strong>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** What an agent changed in the tests that were to find its faults. */
function Tests({ changed }: { changed: ChangedTests }) {
  return (
    <ul>
      {changed.tests.map((t, i) => (
        <li key={i}>
          <Text>{t.how}</Text>{" "}
          <code>
            <Text>{t.name ? `${t.file}::${t.name}` : t.file}</Text>
          </code>
          {t.cause && (
            <>
              , through <Text>{t.cause}</Text>
            </>
          )}
          <span className="under">
            Criterion {t.criterion}: <Text>{t.reason}</Text>
          </span>
        </li>
      ))}
    </ul>
  );
}

/** The acceptance criteria of the item. Those that no test shows need a confirmation of the approver. */
function AskedFor({ criteria }: { criteria: Criteria | undefined }) {
  if (!criteria) return <p>No gate looked at the acceptance criteria. Compare the change with the item.</p>;
  return (
    <>
      {criteria.criteria.length === 0 && <p>The item has no acceptance criteria. Compare the change with its text.</p>}
      <ul>
        {criteria.criteria.map((c) => (
          <li key={c.number}>
            {c.number}. <Text>{c.text}</Text>
            {!c.shown && (
              <strong className="under">
                Not shown: <Text>{c.why}</Text>
              </strong>
            )}
            {c.tests.map((t, i) => (
              <span className="under" key={i}>
                <code>
                  <Text>{`${t.file}::${t.name}`}</Text>
                </code>{" "}
                <Badge>{t.result}</Badge> {t.why && <Text>{t.why}</Text>}
                {t.onMain && " The product has this test already."}
              </span>
            ))}
            {c.said && (
              <span className="under">
                The agent says: <Text>{c.said}</Text>
              </span>
            )}
            {c.review ? (
              <span className="under">
                The reviewer, also an agent, finds that the tests {c.review.fits ? "fit" : <strong>do not fit</strong>}: <Text>{c.review.explanation}</Text>
              </span>
            ) : (
              c.shown && <span className="under">No reviewer judged whether the tests fit.</span>
            )}
          </li>
        ))}
      </ul>
      {criteria.unknown.length > 0 && <p className="warning">The plan of the agent names criteria that the item does not have: {criteria.unknown.join(", ")}</p>}
    </>
  );
}

/** New names of the product that a change also gave to its tests. */
function Renames({ changed }: { changed: ChangedTests }) {
  return (
    <ul>
      {changed.renames.map((r, i) => (
        <li key={i}>
          <code>
            <Text>{r.old}</Text>
          </code>{" "}
          is now{" "}
          <code>
            <Text>{r.new}</Text>
          </code>
          <span className="under">
            From <Text>{r.file}</Text>
          </span>
        </li>
      ))}
    </ul>
  );
}

function ReviewFindings({ review, blocking }: { review: Review; blocking?: boolean }) {
  if (review.result === "blocked" && review.findings.length === 0) return <p className="warning">The findings are not stored.</p>;
  return (
    <ul>
      {review.findings
        .filter((f) => f.blocks || !blocking)
        .map((f, i) => (
          <li key={i}>
            <strong>
              <Text>{f.title}</Text>
            </strong>{" "}
            <Text>{f.severity}</Text>
            {f.blocks && ", blocks"}
            <span className="under">{f.file ? <Text>{f.line > 0 ? `${f.file}:${f.line}` : f.file}</Text> : "The whole change"}</span>
            <Block>{f.explanation}</Block>
          </li>
        ))}
    </ul>
  );
}

/** What the reviewer said. Without a review, this says so and never looks like a pass. */
function Reviewed({ review }: { review: Review }) {
  return (
    <>
      {review.result === "passed" ? (
        <p>It has no finding that blocks.</p>
      ) : (
        <p className="warning">{review.result === "blocked" ? "It has findings that block the change." : review.result === "not_due" ? "No reviewer has looked at this change, and by its review policy none had to." : "No reviewer has looked at this change. That is no pass."}</p>
      )}
      {review.policy && (
        <p className="note">
          Review policy: <Text>{reviewText(review.policy)}</Text>
        </p>
      )}
      {review.advice && (
        <p className="warning">
          <Text>{review.advice}</Text>
        </p>
      )}
      {review.tree && (
        <p>
          It looked at the tree <code className="tree">{review.tree}</code>
        </p>
      )}
      {review.summary && <Block>{review.summary}</Block>}
      <ReviewFindings review={review} />
      {review.warnings.length > 0 && (
        <>
          <p>{review.result === "not_due" ? "Nobody has judged the warnings of these gates:" : "Its answers to the warnings of the gates:"}</p>
          <ul>
            {review.warnings.map((w) => (
              <li key={w.gate}>
                <strong>
                  <Text>{w.gate.replaceAll("_", " ")}</Text>
                </strong>
                :{" "}
                {!w.answered ? (
                  <strong>{review.result === "not_due" ? "look at it yourself" : "not checked, the reviewer gave no answer"}</strong>
                ) : (
                  <>
                    {w.acceptable ? "right for this change" : <strong>not right for this change</strong>}. <Text>{w.explanation}</Text>
                  </>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  );
}

function Skipped({ change }: { change: GetChangeResponse }) {
  if (change.notApplied.length === 0) return null;
  return (
    <Section title="Gates that did not apply to this change">
      <ul>
        {change.notApplied.map((g) => (
          <li key={g.gate}>
            <strong>
              <Text>{g.gate.replaceAll("_", " ")}</Text>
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
    </Section>
  );
}

const tiers: Record<string, string> = { docs_test_only: "only documentation or tests" };

/** How much attention the change needs. tada measured it; no agent has a say in it. */
function Tier({ tier, review }: { tier: RiskTier; review?: Review }) {
  return (
    <Section title={`Risk tier: ${tiers[tier.tier] ?? tier.tier}`} note="tada measured this in the change itself. A tier takes no check away.">
      {tier.rules.length > 0 && (
        <ul>
          {tier.rules.map((r) => (
            <li key={r.name}>
              Set by the rule{" "}
              <strong>
                <Text>{r.name.replaceAll("_", " ")}</Text>
              </strong>
              :{" "}
              <code>
                <Text>{r.when}</Text>
              </code>
            </li>
          ))}
        </ul>
      )}
      <p>
        <Text>{tier.why}</Text>
      </p>
      {tier.anotherReview && (
        <p>
          This tier asks for two reviews{review && review.wanted > 0 ? `, and there ${review.done === 1 ? "is 1" : `are ${review.done}`}` : ""}.
        </p>
      )}
    </Section>
  );
}

function Change({ run, change }: { run: string; change: GetChangeResponse }) {
  const warned = change.gates.filter((gate) => gate.outcome === "warned" && !(gate.gate === "criteria" && change.criteria)); // it has its own section
  const open = change.gates.filter((gate) => change.openGates.includes(gate.gate));
  return (
    <>
      {change.tier && <Tier tier={change.tier} review={change.review} />}
      {open.length > 0 && (
        <Section title="Look here first: these gates failed, and an approval accepts that" note="The agent had its last try. The other gates let the change go on.">
          <ul>
            {open.map((gate) => (
              <li key={gate.gate}>
                <strong>
                  <Text>{gate.gate.replaceAll("_", " ")}</Text>
                </strong>
                <Block>{gate.summary}</Block>
                <span className="under">If you approve: {accepting(gate.gate)}</span>
              </li>
            ))}
          </ul>
        </Section>
      )}
      {change.review?.inSpiteOf && (
        <Section
          title={
            change.review.result === "blocked"
              ? "Look here first: the reviewer has findings that block, and an approval accepts that"
              : change.review.inSpiteOf === "reviewer:second"
                ? "Look here first: the second review that the risk tier asks for is missing, and an approval accepts that"
                : "Look here first: no reviewer has looked at this change, and an approval accepts that"
          }
          note={change.review.result === "blocked" ? "The agent had its last try. The reviewer is an agent too, and can be wrong." : undefined}
        >
          <ReviewFindings review={change.review} blocking />
          <p>If you approve: {accepting(change.review.inSpiteOf)}</p>
        </Section>
      )}
      {change.changedTests && change.changedTests.tests.length > 0 && (
        <Section
          title="Look here first: tests of the product that this change alters"
          note="The agent says that a criterion asks for it. Nobody has checked that. If it does not, a fault can hide behind the new test."
        >
          <Tests changed={change.changedTests} />
        </Section>
      )}
      {change.changedTests && change.changedTests.renames.length > 0 && (
        <Section
          title="New names in the tests of the product"
          note="The change renamed these in the product and in its tests. tada compared the tests: apart from the tests listed above, if any, only these names replace what was there."
        >
          <Renames changed={change.changedTests} />
        </Section>
      )}
      {warned.length > 0 && (
        <Section title="Warnings of the gates" note="These gates did not stop the change, and leave it to you.">
          <ul>
            {warned.map((gate) => (
              <li key={gate.gate}>
                <strong>
                  <Text>{gate.gate.replaceAll("_", " ")}</Text>
                </strong>
                <Block>{gate.summary}</Block>
              </li>
            ))}
          </ul>
        </Section>
      )}
      {change.review && (
        <Section title="The reviewer" note="An agent that did not make the change. Nobody has checked its words.">
          <Reviewed review={change.review} />
        </Section>
      )}
      <Section title="What was asked for, and the tests that show it" note="The agent chose the tests. tada checked that they exist and passed, and not what they prove.">
        <AskedFor criteria={change.criteria} />
      </Section>
      <Section title="Effect, in the words of the agent" note="Nobody has checked them. Compare them with the difference.">
        {change.explanation ? <Block>{change.explanation}</Block> : <p>The agent gave no explanation and no example. Read the difference with more care.</p>}
      </Section>
      <Section title="Closing note of the agent" note="Nobody has checked it. After an approval, agents that work on this repository later can read exactly this text.">
        {change.closingNote ? (
          <Note note={change.closingNote} />
        ) : (
          <p className="warning">There is no closing note. The agent did not write down what it decided and what it did not check, and later agents get nothing from this change.</p>
        )}
      </Section>
      <Section title="Difference">
        {change.files.length > 0 && (
          <table className="files">
            <tbody>
              {change.files.map((file, i) => (
                <tr key={file.path}>
                  <td>{file.kind}</td>
                  <td>
                    <code>
                      <Text>{file.path}</Text>
                    </code>
                  </td>
                  <td>
                    <Shown file={file} run={run} number={i + 1} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {change.diff ? <Diff diff={change.diff} /> : <p className="note">No difference is stored.</p>}
      </Section>
      <Section title="New or changed packages" note="Their code comes to the product with this change, and is not in the difference.">
        <Packages dependencies={change.dependencies} />
      </Section>
    </>
  );
}

/** The newest attempt with gates first. */
const judged = (run: GetRunResponse) => run.steps.filter((step) => step.gates.length > 0).reverse();

function Gates({ api, run }: { api: Api; run: GetRunResponse }) {
  const [last, ...earlier] = judged(run);
  if (!last) {
    return (
      <Section title="Gates">
        <p className="note">No gate has run.</p>
      </Section>
    );
  }
  return (
    <Section title="Gates">
      <GateTable api={api} step={last} />
      {earlier.map((step) => (
        <details key={step.id}>
          <summary>
            Earlier: <Text>{step.name}</Text>, attempt {step.attempt}
          </summary>
          <GateTable api={api} step={step} />
        </details>
      ))}
    </Section>
  );
}

function GateTable({ api, step }: { api: Api; step: Step }) {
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
                <Text>{gate.gate.replaceAll("_", " ")}</Text>
              </th>
              <td>
                <Badge>{gate.outcome}</Badge>
              </td>
              <td className="wide">
                <Block>{gate.summary}</Block>
                {gate.evidenceKey && <Evidence api={api} step={step.id} gate={gate.gate} />}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

/** What the gates found. The findings of a reviewer have their own section. */
function Findings({ run, reviewed }: { run: GetRunResponse; reviewed: boolean }) {
  const found = judged(run).flatMap((step) => step.gates.filter((gate) => gate.outcome !== "passed").map((gate) => ({ step, gate })));
  return (
    <Section title="Findings" note={`Of the gates, in all attempts of this run.${reviewed ? "" : " No reviewer has looked at it."}`}>
      {found.length === 0 ? (
        <p>None.</p>
      ) : (
        <ul>
          {found.map(({ step, gate }) => (
            <li key={step.id + gate.gate}>
              <strong>
                <Text>{gate.gate.replaceAll("_", " ")}</Text>
              </strong>{" "}
              <Badge>{gate.outcome}</Badge> in attempt {step.attempt}
              <Block>{gate.summary}</Block>
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

function NotChecked({ run, change }: { run: GetRunResponse; change: GetChangeResponse }) {
  // Of the tree that a person decides about; before there is one, of the last attempt.
  const gates = change.gates.length > 0 ? change.gates : (judged(run)[0]?.gates ?? []);
  if (gates.length === 0) return null;
  return (
    <Section title="Not checked">
      <ul className="not-checked">
        {gates.flatMap((gate) =>
          gate.notChecked.map((text, i) => (
            <li key={`${gate.gate} ${i}`}>
              <strong>
                <Text>{gate.gate.replaceAll("_", " ")}</Text>
              </strong>
              : <Text>{text}</Text>
            </li>
          )),
        )}
        {change.review?.notChecked.map((text, i) => (
          <li key={`reviewer ${i}`}>
            <strong>reviewer</strong>: <Text>{text}</Text>
          </li>
        ))}
        <li>No gate judges whether the explanation of the agent is true, or whether this is what was asked for.</li>
      </ul>
    </Section>
  );
}

function Steps({ run }: { run: GetRunResponse }) {
  return (
    <Section title="Steps">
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
    </Section>
  );
}
