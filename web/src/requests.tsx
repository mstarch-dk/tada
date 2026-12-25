import { useState, type FormEvent, type ReactNode } from "react";
import type { BacklogRequest } from "./gen/tada/v1/backlog_pb";
import { Block, Text } from "./text";
import { Badge, ItemLink, Time } from "./ui";

/** Answers a request with yes or no. False: it was refused, and the page says why. */
export type SendAnswer = (answer: "yes" | "no", reason: string) => Promise<boolean>;

const isAdmin = (roles: string[]) => roles.includes("admin");

/** A request with its answer, or with the form to answer it. */
export function RequestEntry({ repository, request, roles, busy, onAnswer }: { repository: string; request: BacklogRequest; roles: string[]; busy: boolean; onAnswer?: SendAnswer }) {
  const open = !request.answer || request.answer === "withdrawn";
  return (
    <li>
      Request {request.number} <Badge>{request.answer || "no answer yet"}</Badge>
      <Block>{request.question}</Block>
      <span className="under">
        Asked by <Text>{request.askedBy}</Text>, <Time at={request.askedAt} />
        {request.item ? (
          <>
            , for <ItemLink repository={repository} number={request.item} />
          </>
        ) : (
          ", for the whole repository"
        )}
        {request.widens && ", and a yes widens what tada may do"}
      </span>
      {request.waiting.length > 0 && (
        <span className="under">
          It holds back{" "}
          {request.waiting.map((number, i) => (
            <span key={number}>
              {i > 0 && ", "}
              <ItemLink repository={repository} number={number} />
            </span>
          ))}
        </span>
      )}
      {request.reason && <Block>{request.reason}</Block>}
      {request.answeredBy && (
        <span className="under">
          Answered by <Text>{request.answeredBy}</Text>, <Time at={request.answeredAt} />
          {request.answerReason && (
            <>
              : <Text>{request.answerReason}</Text>
            </>
          )}
        </span>
      )}
      {open && onAnswer && (request.widens && !isAdmin(roles) ? <p className="note">Only an administrator can answer it.</p> : <AnswerForm name={`request ${request.number}`} busy={busy} onAnswer={onAnswer} />)}
    </li>
  );
}

/** What a yes does is said by tada, because the question can be the text of an agent. */
export function AnswerForm({ name, busy, onAnswer, children }: { name: string; busy: boolean; onAnswer: SendAnswer; children?: ReactNode }) {
  const [reason, setReason] = useState("");
  const send = (answer: "yes" | "no") => void onAnswer(answer, reason);
  const submit = (e: FormEvent) => e.preventDefault();
  return (
    <form className="confirm" onSubmit={submit}>
      {children}
      <label>
        Reason, which the agent gets too
        <textarea aria-label={`Reason for ${name}`} rows={2} maxLength={2000} value={reason} onChange={(e) => setReason(e.target.value)} />
      </label>
      <p className="note">A yes lets the items begin and is told to the agent. It opens nothing by itself. With a no, they stay blocked.</p>
      <div className="actions">
        <button type="button" aria-label={`Yes to ${name}`} disabled={busy || !reason.trim()} onClick={() => send("yes")}>
          Yes
        </button>
        <button type="button" aria-label={`No to ${name}`} disabled={busy || !reason.trim()} onClick={() => send("no")}>
          No
        </button>
      </div>
    </form>
  );
}
