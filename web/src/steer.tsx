import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import type { Api } from "./api";
import type { GetRunResponse, RunWait } from "./gen/tada/v1/run_pb";
import { useHold } from "./live";
import { Block, Text } from "./text";
import { Fold, mayChange, Problem, Time } from "./ui";

const steering = "This counts as steering: somebody else approves the change then, if there is somebody with that role.";

/** Sends one thing at a time, and shows the refusal of the server. After it, the page keeps what the person wrote. */
function useSend(onDone: () => void) {
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<ConnectError>();
  const send = async (work: () => Promise<unknown>) => {
    setSending(true);
    setError(undefined);
    try {
      await work();
      onDone();
      return true;
    } catch (e) {
      setError(ConnectError.from(e));
      return false;
    } finally {
      setSending(false);
    }
  };
  return { sending, error, send };
}

/** Message, pause and interrupt for a run that works. The server decides again who may do that, and whether it still can. */
export function Steer({ api, id, run, roles, busy, onDone }: { api: Api; id: string; run: GetRunResponse; roles: string[]; busy: boolean; onDone: () => void }) {
  const [message, setMessage] = useState("");
  const [reason, setReason] = useState("");
  const [asking, setAsking] = useState(false);
  const [taking, setTaking] = useState(false);
  const { sending, error, send } = useSend(onDone);
  useHold("steer", message.trim() !== "" || reason.trim() !== "" || asking || taking);
  const agent = run.steps.findLast((step) => step.status === "running" && step.agent && !step.agent.reason);
  const told = agent?.agent?.interruptRequested ?? false;
  if (!agent && !run.canPause && !run.canTakeOver && !run.pause) return null;
  const change = run.pause?.takeover ? "Do not take it over" : "Do not pause it";
  const off = busy || sending;
  return (
    <Fold title="Steer the run" result={run.pause ? "asked to stop" : "send a message, pause it, take it over or interrupt it"} open={!!run.pause}>
      {run.pause && (
        <p className="warning">
          <Text>{run.pause.askedBy}</Text> {run.pause.takeover ? "takes the run over" : "wants the run to pause"}. It stops as soon as its work is safe: an agent at once, gates and a reviewer after their step. This page shows when it has.
          {run.pause.reason && <Block>{run.pause.reason}</Block>}
        </p>
      )}
      {!mayChange(roles) ? (
        <p className="note">You need the role operator to steer a run.</p>
      ) : (
        <form className="confirm" onSubmit={(e) => e.preventDefault()}>
          {agent && !told && (
            <>
              <label>
                A message for the agent. It reads it before its next step.
                <textarea aria-label="Message for the agent" rows={2} value={message} onChange={(e) => setMessage(e.target.value)} />
              </label>
              <p className="note">{steering}</p>
              <div className="actions">
                <button type="button" disabled={off || !message.trim()} onClick={() => void send(() => api.runs.sendMessage({ runId: id, text: message })).then((done) => done && setMessage(""))}>
                  Send the message
                </button>
              </div>
            </>
          )}
          {(run.canPause || run.canTakeOver || (agent && !told)) && (
            <label>
              Why you do one of these. It can be empty.
              <input aria-label="Reason" value={reason} onChange={(e) => setReason(e.target.value)} />
            </label>
          )}
          <div className="actions">
            {run.canPause && (
              <button type="button" disabled={off} onClick={() => void send(() => api.runs.pauseRun({ runId: id, reason })).then((done) => done && setReason(""))}>
                Pause the run
              </button>
            )}
            {run.canTakeOver && !taking && (
              <button type="button" disabled={off} onClick={() => setTaking(true)}>
                Take the run over
              </button>
            )}
            {run.pause && (
              <button type="button" disabled={off} onClick={() => void send(() => api.runs.resumeRun({ runId: id }))}>
                {change}
              </button>
            )}
            {agent && !told && !asking && (
              <button type="button" disabled={off} onClick={() => setAsking(true)}>
                Interrupt the agent
              </button>
            )}
          </div>
          {run.canPause && <p className="note">A paused run keeps its work and holds no sandbox. It waits until somebody lets it go on.</p>}
          {run.canTakeOver && taking && (
            <>
              <p>The run stops, and you have its item. You go on with its change in your own clone, and hand it back to the gates and the reviewer. {steering}</p>
              <div className="actions">
                <button type="button" className="primary" disabled={off} onClick={() => void send(() => api.runs.takeOverRun({ runId: id, reason })).then((done) => {
                  if (done) {
                    setTaking(false);
                    setReason("");
                  }
                })}>
                  Yes, take it over
                </button>
                <button type="button" disabled={sending} onClick={() => setTaking(false)}>
                  Cancel
                </button>
              </div>
            </>
          )}
          {agent && !told && asking && (
            <>
              <p>The agent stops, and the run ends. What the agent changed is kept, and the item goes to a person. To go on later, pause the run instead.</p>
              <div className="actions">
                <button type="button" className="primary" disabled={off} onClick={() => void send(() => api.runs.interruptRun({ runId: id, reason })).then((done) => done && setAsking(false))}>
                  Yes, interrupt it
                </button>
                <button type="button" disabled={sending} onClick={() => setAsking(false)}>
                  Cancel
                </button>
              </div>
            </>
          )}
        </form>
      )}
      {told && !run.pause && <p className="note">The agent has been told to stop.</p>}
      {error && <Problem error={error} />}
    </Fold>
  );
}

/** Lets a paused run go on, or one that a person has taken over. */
export function ResumeRun({ api, id, wait, roles, busy, onDone }: { api: Api; id: string; wait: RunWait; roles: string[]; busy: boolean; onDone: () => void }) {
  const [message, setMessage] = useState("");
  const { sending, error, send } = useSend(onDone);
  useHold("resume", message.trim() !== "");
  const taken = wait.kind === "takeover";
  return (
    <>
      <p>
        <Text>{wait.pause?.askedBy ?? "Somebody"}</Text> {taken ? "has it since" : "paused it at"} <Time at={wait.since} />. Its work is kept, and it holds no sandbox.
      </p>
      {wait.pause?.reason && <Block>{wait.pause.reason}</Block>}
      {taken && (
        <>
          <p>To get the change so far, call this in your own clone of the product. It makes a branch, and changes none of your files:</p>
          <pre className="block">tada takeover {id}</pre>
          <p>Commit your work on that branch. Then hand it back, and the gates and the reviewer judge it. Only the person who has the run can do that:</p>
          <pre className="block">tada hand-back {id}</pre>
          <h3>Or give it back without a change</h3>
          <p>An agent then goes on with the work as it was. Nobody gets commits that were not handed back.</p>
        </>
      )}
      {mayChange(roles) ? (
        <form className="confirm" onSubmit={(e) => e.preventDefault()}>
          <label>
            A message for the agent that goes on with the work. It can be empty.
            <textarea aria-label="Message for the next agent" rows={2} value={message} onChange={(e) => setMessage(e.target.value)} />
          </label>
          {message.trim() && <p className="note">{steering}</p>}
          <div className="actions">
            <button type="button" className="primary" disabled={busy || sending} onClick={() => void send(() => api.runs.resumeRun({ runId: id, message }))}>
              {message.trim() ? "Go on, with this message" : taken ? "Let tada go on" : "Go on"}
            </button>
          </div>
        </form>
      ) : (
        <p className="note">You need the role operator to let it go on.</p>
      )}
      {error && <Problem error={error} />}
    </>
  );
}

const words: Record<string, string> = {
  message: "sent the agent a message",
  answer: "answered the agent",
  yes: "said yes to the plan",
  interrupt: "interrupted the agent",
  pause: "asked for a pause",
  resume: "let the run go on",
  "take over": "took the run over",
  "hand back": "handed the run back",
  stop: "stopped the run",
};

/** Who stepped in, when and at which step, from the audit log. */
export function Interventions({ run }: { run: GetRunResponse }) {
  if (run.interventions.length === 0) return null;
  return (
    <Fold title="What people did" result={`${run.interventions.length}`}>
      <p className="note">From the audit log. It does not keep the text of a message or an answer.</p>
      <ul>
        {run.interventions.map((i, n) => (
          <li key={n}>
            <Time at={i.at} />: <Text>{i.assistant ? `${i.assistant}, the assistant of ${i.person},` : i.person}</Text> {words[i.what] ?? <Text>{i.what}</Text>}{" "}
            <span className="note">
              <Text>{i.step ? `at ${i.step}` : "before the first step"}</Text>
            </span>
            {i.reason && <Block>{i.reason}</Block>}
          </li>
        ))}
      </ul>
    </Fold>
  );
}
