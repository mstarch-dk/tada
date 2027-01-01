import type { ReactNode } from "react";
import { accepting } from "./decision";
import type { DiffFile } from "./diff";
import { Diff } from "./diff";
import type { ChangedFile, ChangedTests, Criteria, Dependencies, GetChangeResponse, HandedInFinding, Review, ReviewFinding, WarningAnswer } from "./gen/tada/v1/change_pb";
import { Formatted, Note } from "./markdown";
import { reviewText } from "./review";
import { Block, Text } from "./text";
import { Badge, Fold, Jump, Section, Time } from "./ui";

/** The name of a gate, as a person reads it. */
export const gateName = (gate: string) => gate.replaceAll("_", " ");

/** "1 file", "2 files". */
export const many = (count: number, one: string, more = `${one}s`) => `${count.toLocaleString("en")} ${count === 1 ? one : more}`;

/** How often each outcome is there, such as "11 passed, 1 warned". It takes outcomes as they come. */
export function outcomes(gates: { outcome: string }[]): string {
  const count = new Map<string, number>();
  for (const { outcome } of gates) count.set(outcome, (count.get(outcome) ?? 0) + 1);
  return [...count].map(([outcome, times]) => `${times} ${gateName(outcome)}`).join(", ");
}

/** What the reviewer said, in a few words. Without a review it never looks like a pass. */
export function reviewed(review: Review | undefined): string {
  if (review?.result === "not_due") return "no reviewer has looked, and none had to";
  if (!review || !["passed", "blocked"].includes(review.result)) return "no reviewer has looked";
  const findings = review.findings.length > 0 ? `, ${many(review.findings.length, "finding")}` : "";
  return `${review.result === "passed" ? "nothing blocks" : "blocks the change"}${findings}${review.wanted > review.done ? `, ${review.done} of ${review.wanted} reviews` : ""}`;
}

/** Test files that only a person can judge. They have an entry of their own, with what the gate says. */
const unread = (change: GetChangeResponse) => (change.changedTests?.unread.length ?? 0) > 0;

/** All other gates that did not simply pass, also with an outcome that this page does not know. That of the criteria has its own entry. */
const doubtful = (change: GetChangeResponse) =>
  change.gates.filter((g) => g.outcome !== "passed" && !change.openGates.includes(g.gate) && !(g.outcome === "warned" && ((g.gate === "criteria" && change.criteria) || (g.gate === "test_integrity" && unread(change)))));

/** The gates whose summary stands in the list, so that no other part repeats it. */
export const listed = (change: GetChangeResponse) => new Set([...doubtful(change).map((g) => g.gate), ...change.openGates, ...(unread(change) ? ["test_integrity"] : [])]);

/**
 * What a person has to look at before a decision, the most important first. The
 * page shows each of them, never folded, and nothing of it a second time.
 */
export function attention(change: GetChangeResponse, run: string): ReactNode[] {
  const { review, criteria, changedTests } = change;
  const found: ReactNode[] = [];
  const add = (title: ReactNode, body: ReactNode, more?: ReactNode) =>
    found.push(
      <>
        <h3>{title}</h3>
        {body}
        {more}
      </>,
    );

  for (const gate of change.gates.filter((g) => change.openGates.includes(g.gate)))
    add(
      <>
        The gate <Text>{gateName(gate.gate)}</Text> failed, and an approval accepts that
      </>,
      <Block>{gate.summary}</Block>,
      <p className="note">The agent had its last try. If you approve: {accepting(gate.gate)}</p>,
    );
  const blocking = review?.findings.filter((f) => f.blocks) ?? [];
  if (review && (review.inSpiteOf || review.result === "blocked"))
    add(
      review.result === "blocked"
        ? `The reviewer has findings that block${review.inSpiteOf ? ", and an approval accepts that" : ""}`
        : review.inSpiteOf === "reviewer:second"
          ? "The second review that the risk tier asks for is missing, and an approval accepts that"
          : "No reviewer has looked at this change, and an approval accepts that",
      review.result === "blocked" && (blocking.length > 0 ? <Findings findings={blocking} /> : <p className="warning">The findings are not stored.</p>),
      <p className="note">
        {review.result === "blocked" && "The agent had its last try. The reviewer is an agent too, and can be wrong. "}
        {review.result === "none" && "That is no pass. "}
        {review.inSpiteOf && `If you approve: ${accepting(review.inSpiteOf)}`}
      </p>,
    );
  if (review?.advice)
    add(
      "A risky change that no reviewer has looked at",
      <p>
        <Text>{review.advice}</Text>
      </p>,
    );
  if (changedTests && unread(change)) {
    const answer = review?.result === "not_due" ? undefined : review?.warnings.find((w) => w.gate === "test_integrity");
    add(
      `This change alters ${many(changedTests.unread.length, "test file")} in which tada cannot tell tests apart`,
      <ul>
        {changedTests.unread.map((f) => (
          <li key={f.file}>
            <Text>{f.how}</Text>{" "}
            <code>
              <Text>{f.file}</Text>
            </code>{" "}
            (<Text>{f.language}</Text>)
            {f.notRun && <strong className="under">The old version did not run with the new code, because the environment does not name it as a test</strong>}
          </li>
        ))}
      </ul>,
      <>
        <p className="note">No gate says whether a test is weaker or gone. Compare the files in the difference, line by line.</p>
        {answer && <Answer answer={answer} />}
        <Jump to="difference">Difference</Jump>
      </>,
    );
  }
  if (changedTests && changedTests.tests.length > 0)
    add(
      "This change alters tests of the product",
      <Tests changed={changedTests} />,
      <p className="note">The agent says that a criterion asks for it. Nobody has checked that. If it does not, a fault can hide behind the new test.</p>,
    );
  const open = criteria?.criteria.filter((c) => !c.shown) ?? [];
  if (open.length > 0)
    add(
      `No test shows ${many(open.length, "acceptance criterion", "acceptance criteria")}`,
      <ul>
        {open.map((c) => (
          <li key={c.number}>
            {c.number}. <Text>{c.text}</Text>
            <span className="under">
              Not shown: <Text>{c.why}</Text>
            </span>
          </li>
        ))}
      </ul>,
      <Jump to="criteria">All criteria and their tests</Jump>,
    );
  if (criteria && criteria.unknown.length > 0)
    add("The plan of the agent names criteria that the item does not have", <p>{criteria.unknown.join(", ")}</p>);
  const unseen = change.files.flatMap((file, i) => (file.unseen ? [{ file, number: i + 1 }] : []));
  if (unseen.length > 0)
    add(
      `This page does not show the content of ${many(unseen.length, "file")}`,
      <ul>
        {unseen.map(({ file, number }) => (
          <li key={number}>
            <code>
              <Text>{file.path}</Text>
            </code>
            <span className="under">
              {file.notShown === "too_long" ? "The difference is too long for this page" : "The difference does not show its content"}. To look at it:{" "}
              <code>
                tada file {run} {number} &lt;new file&gt;
              </code>
            </span>
          </li>
        ))}
      </ul>,
    );
  const early = change.dependencies?.packages.filter((p) => p.repairs.length > 0) ?? [];
  if (early.length > 0)
    add(
      "Versions of packages that are newer than this repository wants",
      <ul>
        {early.map((p, i) => (
          <li key={i}>
            <code>
              <Text>{`${p.name} ${p.version}`}</Text>
            </code>
            , let through because no older version repairs <Text>{p.repairs.join(", ")}</Text>
          </li>
        ))}
      </ul>,
      <Jump to="packages">All packages</Jump>,
    );
  if (!change.dependencies) add("No gate looked at new or changed packages", <p>Look for them in the difference.</p>);
  for (const gate of doubtful(change)) {
    const answer = review?.warnings.find((w) => w.gate === gate.gate);
    add(
      <>
        {gate.outcome === "warned" ? "Warning of the gate" : "The gate"} <Text>{gateName(gate.gate)}</Text>
        {gate.outcome !== "warned" && <> has the result <Text>{gateName(gate.outcome)}</Text></>}
      </>,
      <Block>{gate.summary}</Block>,
      answer && review?.result !== "not_due" ? <Answer answer={answer} /> : gate.outcome === "warned" && <p className="note">It did not stop the change, and leaves it to you.{review?.result === "not_due" && " No reviewer has judged it."}</p>,
    );
  }
  return found;
}

/** What the reviewer says to the warning of a gate. */
function Answer({ answer }: { answer: WarningAnswer }) {
  if (!answer.answered)
    return (
      <p>
        The reviewer: <strong>not checked, the reviewer gave no answer</strong>
      </p>
    );
  return (
    <>
      <p>The reviewer, also an agent: {answer.acceptable ? "right for this change" : <strong>not right for this change</strong>}</p>
      <Formatted>{answer.explanation}</Formatted>
    </>
  );
}

function Findings({ findings }: { findings: (ReviewFinding | HandedInFinding)[] }) {
  return (
    <ul>
      {findings.map((f, i) => (
        <li key={i}>
          <strong>
            <Text>{f.title}</Text>
          </strong>{" "}
          <Text>{f.severity}</Text>
          <span className="under">{f.file ? <Text>{f.line > 0 ? `${f.file}:${f.line}` : f.file}</Text> : "The whole change"}</span>
          <Formatted>{f.explanation}</Formatted>
        </li>
      ))}
    </ul>
  );
}

/** What is different, for the person who decides. */
export function Changed({ change, files, opened, onOpened }: { change: GetChangeResponse; files: DiffFile[]; opened: ReadonlySet<number>; onOpened: (opened: ReadonlySet<number>) => void }) {
  const { criteria, dependencies, changedTests } = change;
  const shown = criteria?.criteria.filter((c) => c.shown).length ?? 0;
  const renames = changedTests?.renames ?? [];
  return (
    <>
      <h2>What changed</h2>
      <Fold title="Effect, in the words of the agent" result={change.explanation ? "nobody has checked it" : "the agent gave none"} open>
        <p className="note">Compare it with the difference.</p>
        {change.explanation ? <Formatted>{change.explanation}</Formatted> : <p>The agent gave no explanation and no example. Read the difference with more care.</p>}
      </Fold>
      <Fold
        id="criteria"
        title="What was asked for, and the tests that show it"
        result={!criteria ? "no gate looked at it" : criteria.criteria.length === 0 ? "the item has no criteria" : `${shown} of ${many(criteria.criteria.length, "criterion", "criteria")} shown by tests`}
        open={!criteria || shown < criteria.criteria.length || criteria.criteria.length === 0}
      >
        <p className="note">The agent chose the tests. tada checked that they exist and passed, and not what they prove.</p>
        <AskedFor criteria={criteria} />
      </Fold>
      <Section title="Difference" id="difference">
        {change.files.length > 0 && (
          <table className="files">
            <tbody>
              {change.files.map((file) => (
                <tr key={file.path}>
                  <td>{file.kind}</td>
                  <td>
                    <code>
                      <Text>{file.path}</Text>
                    </code>
                  </td>
                  <td>
                    <Shown file={file} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {files.length > 0 ? <Diff files={files} opened={opened} onOpened={onOpened} /> : <p className="note">No difference is stored.</p>}
      </Section>
      <Fold id="packages" title="New or changed packages" result={!dependencies ? "no gate looked at them" : dependencies.packages.length === 0 ? "none" : `${dependencies.packages.length}`} open={!!dependencies && dependencies.packages.length > 0}>
        <p className="note">Their code comes to the product with this change, and is not in the difference.</p>
        <Packages dependencies={dependencies} />
      </Fold>
      {changedTests && changedTests.levels.length > 0 && (
        <Fold title="How tada compares the tests of this change" result={<Text>{changedTests.levels.map((l) => `${l.language} ${gateName(l.level)}`).join(", ")}</Text>}>
          <ul>
            {changedTests.levels.map((l) => (
              <li key={l.language}>
                <strong>
                  <Text>{l.language}</Text>
                </strong>
                , <Text>{gateName(l.level)}</Text>: <Text>{l.means}</Text>
              </li>
            ))}
          </ul>
        </Fold>
      )}
      {renames.length > 0 && (
        <Fold title="New names in the tests of the product" result={`${renames.length}`}>
          <p className="note">The change renamed these in the product and in its tests. tada compared the tests: apart from the altered tests above, if any, only these names replace what was there.</p>
          <Renames changed={changedTests!} />
        </Fold>
      )}
    </>
  );
}

/** What the reviewer said, without what stands in the list of what to look at. */
export function Reviewer({ change }: { change: GetChangeResponse }) {
  const { review } = change;
  const rest = review?.findings.filter((f) => !f.blocks) ?? [];
  const above = listed(change);
  const answers = review?.warnings.filter((w) => !above.has(w.gate)) ?? [];
  return (
    <Fold id="reviewer" title="The reviewer" result={reviewed(review)} open={rest.length > 0}>
      {!review || !["passed", "blocked"].includes(review.result) ? (
        <p>{review?.result === "not_due" ? "No reviewer has looked at this change, and by its review policy none had to." : "No reviewer has looked at this change. That is no pass."}</p>
      ) : (
        <>
          <p className="note">An agent that did not make the change. Nobody has checked its words.</p>
          <p>{review.result === "passed" ? "It has no finding that blocks." : "What blocks the change stands above."}</p>
          {review.summary && <Formatted>{review.summary}</Formatted>}
          {rest.length > 0 && <Findings findings={rest} />}
          {answers.map((w) => (
            <div key={w.gate}>
              <h4>
                To the warning of the gate <Text>{gateName(w.gate)}</Text>
              </h4>
              <Answer answer={w} />
            </div>
          ))}
          {review.tree && review.tree !== change.tree && (
            <p className="warning">
              It looked at another tree: <code className="tree">{review.tree}</code>
            </p>
          )}
        </>
      )}
      {review?.policy && (
        <p className="note">
          Review policy: <Text>{reviewText(review.policy)}</Text>
        </p>
      )}
    </Fold>
  );
}

/** What the assistants of people found, apart from the reviewer of tada, because it decides nothing. */
export function HandedIn({ change }: { change: GetChangeResponse }) {
  const { handedIn } = change;
  if (handedIn.length === 0) return null;
  return (
    <Fold id="advice" title="Advice from assistants" result={`${many(handedIn.length, "review")}, which decide nothing`} open>
      <p className="note">Written by the assistant of a person. tada did not check which model wrote it or what it read. The change does not count as reviewed because of it.</p>
      {handedIn.map((r, i) => (
        <div key={i}>
          <h4>
            The assistant of <Text>{r.person}</Text>
          </h4>
          <p className="note">
            {r.assistant ? <Text>{r.assistant}</Text> : "It gave no name"}, <Time at={r.handedInAt} />
          </p>
          <Formatted>{r.summary}</Formatted>
          {r.findings.length > 0 ? <Findings findings={r.findings} /> : <p>It names no finding.</p>}
          {r.notChecked.length > 0 && (
            <>
              <p>It did not check:</p>
              <ul>
                {r.notChecked.map((text, n) => (
                  <li key={n}>
                    <Text>{text}</Text>
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      ))}
    </Fold>
  );
}

const tiers: Record<string, string> = { docs_test_only: "only documentation or tests" };

/** How much attention the change needs, in a few words. tada measured it; no agent has a say in it. */
export function tierText(change: GetChangeResponse): string {
  const { tier } = change;
  if (!tier) return "";
  const rules = tier.rules.map((r) => gateName(r.name)).join(", ");
  return `${tiers[tier.tier] ?? tier.tier}${rules && `, set by the rule ${rules}`}`;
}

/** What is kept about the change, for those who want to know it exactly. */
export function ChangeRecord({ change }: { change: GetChangeResponse }) {
  const { tier, review } = change;
  return (
    <>
      <Fold title="The pull request, as others will see it" result={<Text>{change.pullRequestTitle}</Text>}>
        <Formatted>{change.pullRequestBody}</Formatted>
      </Fold>
      <Fold id="closing-note" title="Closing note of the agent" result={change.closingNote ? "later agents read it after an approval" : "missing"} open={!change.closingNote}>
        {change.closingNote ? (
          <>
            <p className="note">Nobody has checked it. After an approval, agents that work on this repository later can read exactly this text.</p>
            <Note note={change.closingNote} />
          </>
        ) : (
          <p className="warning">There is no closing note. The agent did not write down what it decided and what it did not check, and later agents get nothing from this change.</p>
        )}
      </Fold>
      {tier && (
        <Fold id="tier" title="How the risk tier was set" result={tiers[tier.tier] ?? tier.tier}>
          <p className="note">tada measured this in the change itself. A tier takes no check away.</p>
          <ul>
            {tier.rules.map((r) => (
              <li key={r.name}>
                Rule{" "}
                <strong>
                  <Text>{gateName(r.name)}</Text>
                </strong>
                :{" "}
                <code>
                  <Text>{r.when}</Text>
                </code>
              </li>
            ))}
          </ul>
          <p>
            <Text>{tier.why}</Text>
          </p>
          {tier.anotherReview && (
            <p>
              This tier asks for two reviews{review && review.wanted > 0 ? `, and there ${review.done === 1 ? "is 1" : `are ${review.done}`}` : ""}.
            </p>
          )}
        </Fold>
      )}
    </>
  );
}

/** What changed in a file. The page offers no download: it would come from the address of tada (threat T12). */
function Shown({ file }: { file: ChangedFile }) {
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
      {file.unseen && <strong className="under">Not shown</strong>}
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
                  Newer than this repository wants, see above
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
              <strong className="under">No test shows it. The reason stands above.</strong>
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
