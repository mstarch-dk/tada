import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import type { Api } from "./api";
import type { AgentPlan, PlannedTest, RunWait } from "./gen/tada/v1/run_pb";
import { useHold } from "./live";
import { Formatted } from "./markdown";
import { Block, Text } from "./text";
import { mayChange, Problem } from "./ui";

function Texts({ title, texts }: { title: string; texts: string[] }) {
  if (texts.length === 0) return null;
  return (
    <>
      <h4>{title}</h4>
      <ul>
        {texts.map((text, i) => (
          <li key={i}>
            <Text>{text}</Text>
          </li>
        ))}
      </ul>
    </>
  );
}

const test = (t: PlannedTest) => [t.file, t.name].filter(Boolean).join(": ");

/** The plan of an agent. All of it is a claim of the agent, and the page says so. */
export function AgentsPlan({ plan }: { plan: AgentPlan }) {
  return (
    <>
      <h3>The plan of the agent</h3>
      <p className="note">The agent wrote it, and nothing has checked it. The gates look at the change later.</p>
      <Formatted>{plan.summary}</Formatted>
      <Texts title="Steps" texts={plan.steps} />
      <Texts title="Assumptions" texts={plan.assumptions} />
      <Texts title="Risks" texts={plan.risks} />
      <Texts title="Left out" texts={plan.notDone} />
      <Texts title="Existing tests that change" texts={plan.changedTests.map((t) => `${test(t)}${t.reason && `, because ${t.reason}`}`)} />
      <Texts
        title="How it shows the criteria"
        texts={plan.criteria.map((c) => `${c.criterion === 0 ? "The item as a whole" : `Criterion ${c.criterion}`}: ${c.tests.length > 0 ? c.tests.map(test).join(", ") : `no test${c.notShown && `, because ${c.notShown}`}`}`)}
      />
    </>
  );
}

/**
 * Answers a run that waits: its questions, or a yes to its plan. It names the
 * version of the item on this page, so the server refuses an answer to something
 * else than what the person has read.
 */
export function AnswerRun({ api, run, wait, roles, busy, onAnswered }: { api: Api; run: string; wait: RunWait; roles: string[]; busy: boolean; onAnswered: () => void }) {
  const [answers, setAnswers] = useState<Record<number, string>>({});
  const [comment, setComment] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<ConnectError>();
  const textOf = (number: number, there: string) => answers[number] ?? there;
  const isPlan = wait.questions.length === 0;
  const lacks = wait.questions.some((q) => !textOf(q.number, q.answer).trim());
  useHold(`answer ${run}`, comment.trim() !== "" || wait.questions.some((q) => textOf(q.number, q.answer) !== q.answer));
  const steers = !isPlan || comment.trim() !== "";

  const send = async () => {
    setSending(true);
    setError(undefined);
    try {
      // Only what the person changed: the rest is on the item already.
      const own = wait.questions.filter((q) => textOf(q.number, q.answer) !== q.answer).map((q) => [q.number, textOf(q.number, q.answer)]);
      await api.runs.answerRun({ runId: run, itemVersion: wait.itemVersion, answers: Object.fromEntries(own) as Record<number, string>, comment });
      onAnswered();
    } catch (e) {
      setError(ConnectError.from(e));
    } finally {
      setSending(false);
    }
  };
  return (
    <>
      {wait.plan && <AgentsPlan plan={wait.plan} />}
      {wait.questions.length > 0 && <h3>The agent asks</h3>}
      {wait.questions.map((q) => (
        <div key={q.number}>
          <Formatted>{q.text}</Formatted>
          {q.answer && (
            <p className="note">
              <Text>{q.answeredBy}</Text> has written an answer. It counts as yours when you send it.
            </p>
          )}
          {mayChange(roles) ? (
            <textarea aria-label={`Answer to question ${q.number}`} placeholder="Your answer" rows={2} value={textOf(q.number, q.answer)} onChange={(e) => setAnswers({ ...answers, [q.number]: e.target.value })} />
          ) : (
            q.answer && <Block>{q.answer}</Block>
          )}
        </div>
      ))}
      {mayChange(roles) ? (
        <form className="confirm" onSubmit={(e) => e.preventDefault()}>
          <label>
            {isPlan ? "What you want different (the agent follows it, and does not ask you again about the plan)" : "Anything else for the agent"}
            <textarea aria-label="Comment for the agent" rows={2} value={comment} onChange={(e) => setComment(e.target.value)} />
          </label>
          <p className="note">
            {isPlan ? "With a yes, the agent begins to change code. Nothing goes to GitHub before the gates have passed." : "The run goes on when each question has an answer."}
            {steers && " This counts as steering: somebody else approves the change then, if there is somebody with that role."}
          </p>
          <div className="actions">
            <button type="button" className="primary" disabled={busy || sending || lacks} onClick={() => void send()}>
              {isPlan ? (comment.trim() ? "Go, with this change" : "Go") : "Send the answers"}
            </button>
          </div>
        </form>
      ) : (
        <p className="note">You need the role operator to answer.</p>
      )}
      {error && <Problem error={error} />}
    </>
  );
}
