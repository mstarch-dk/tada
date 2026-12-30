import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import type { Api } from "./api";
import type { GetChangeResponse } from "./gen/tada/v1/change_pb";
import { useHold } from "./live";
import { Text } from "./text";
import { Badge, Jump, Problem, Time } from "./ui";

/** What an approval in spite of a gate or the reviewer means. tada review has the same words. */
export const accepting = (gate: string) =>
  ({
    "reviewer:blocked": "the change goes to the product with these findings. Whoever can read it sees that there were some, and not what they say.",
    "reviewer:missing": "only the gates and you have judged the change.",
    "reviewer:second": "one reviewer has looked, and its risk tier asks for two.",
    unchanged_tests: "tests that were there changed, although the work is a refactoring. A fault can hide behind that.",
    lint: "the findings of the linters go to the product with the change.",
    test_integrity: "the change to the tests that were there goes to the product. A fault can hide behind it.",
    existing_tests: "tests as they were before the change do not pass on it. Something that worked can be broken.",
    reproduction: "no new test shows that the change repairs what it should. Only you have judged it.",
  })[gate] ?? "the change goes to the product although it does not meet this rule.";

/** What an approval can name, in words. */
const named = (name: string) =>
  ({ "reviewer:blocked": "the reviewer has findings that block", "reviewer:missing": "no reviewer has looked", "reviewer:second": "the second review is missing" })[name] ?? `the gate ${name.replaceAll("_", " ")} failed`;

/**
 * unopened are files of the difference that the person has not opened.
 * Approves or rejects the tree that this page shows, and no other: the tree
 * comes from the same answer as the diff above it. If the change has another
 * tree by now, the server refuses, and the person has to look again.
 */
export function Decision({ api, run, change, roles, unopened, onDecided }: { api: Api; run: string; change: GetChangeResponse; roles: string[]; unopened: string[]; onDecided: () => void }) {
  const [asking, setAsking] = useState<"approve" | "reject">();
  const [reason, setReason] = useState("");
  const [error, setError] = useState<ConnectError>();
  const [busy, setBusy] = useState(false);
  const [confirmed, setConfirmed] = useState(false);
  const [without, setWithout] = useState(false);

  useHold("decision", asking !== undefined);

  const { tree, decision, promotion, openGates } = change;
  const accepted = change.review?.inSpiteOf ? [...openGates, change.review.inSpiteOf] : openGates;
  const unseen = change.files.filter((file) => file.unseen);
  const notShown = change.criteria?.toConfirm ?? 0;
  const mayDecide = roles.includes("approver") || roles.includes("admin");
  const over = ["merged", "closed", "replaced"].includes(promotion?.status ?? "");
  const needsPerson = change.withoutApproval?.needsPerson ?? [];
  // The mode asks for no approval, and nothing speaks against that.
  const alone = !!change.withoutApproval && needsPerson.length === 0 && !decision;
  const canApprove = mayDecide && !decision && !alone && change.problems.length === 0;
  // An approval can be taken back until the merge. A change without a decision can always be rejected.
  const canReject = mayDecide && !over && (!decision || (decision.decision === "approved" && change.problems.length === 0));

  const needsReason = asking === "reject" || accepted.length > 0;
  const notReady =
    (needsReason && reason.trim() === "") || (asking === "approve" && ((unseen.length > 0 && !confirmed) || (notShown > 0 && !without)));

  const send = async () => {
    setBusy(true);
    setError(undefined);
    try {
      if (asking === "approve") await api.changes.approveChange({ runId: run, tree, reason, unseen: unseen.length, notShown, inSpiteOf: accepted });
      else await api.changes.rejectChange({ runId: run, tree, reason });
      setAsking(undefined);
      setReason("");
      onDecided();
    } catch (e) {
      setError(ConnectError.from(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      {decision && (
        <p>
          <Badge>{decision.decision}</Badge> by <Text>{decision.login}</Text>, <Time at={decision.decidedAt} />
          {decision.exception && <span className="tag">exception: this person also started or steered the run</span>}
          {decision.inSpiteOf.length > 0 && (
            <span className="under">
              In spite of this: <Text>{decision.inSpiteOf.map(named).join(", ")}</Text>
            </span>
          )}
          {decision.reason && (
            <span className="under">
              <Text>{decision.reason}</Text>
            </span>
          )}
        </p>
      )}
      {alone && (
        <p>
          This change needs no approval in tada, because of the mode of its run. The decision is the merge on GitHub.
          {!promotion && change.problems.length === 0 && " tada opens the pull request within a minute or two, or after a pause."}
        </p>
      )}
      {!decision && !over && needsPerson.length > 0 && (
        <>
          <p className="note">The mode of the run asks for no approval, but this change needs one:</p>
          <ul>
            {needsPerson.map((why) => (
              <li key={why}>
                <Text>{why}</Text>
              </li>
            ))}
          </ul>
        </>
      )}
      {promotion ? (
        <p>
          Pull request {promotion.pullRequestNumber || "without a number yet"}: <Badge>{promotion.status}</Badge>
        </p>
      ) : (
        decision?.decision === "approved" && <p className="note">There is no pull request yet. tada opens it within a minute or two, or after a pause.</p>
      )}
      {!mayDecide && <p className="note">Only a person with the role approver decides.</p>}

      {!asking && (
        <div className="actions">
          {canApprove && (
            <button className="primary" onClick={() => (setConfirmed(false), setWithout(false), setAsking("approve"))}>
              Approve this tree
            </button>
          )}
          {canReject && <button onClick={() => setAsking("reject")}>{decision ? "Take the approval back" : "Reject this tree"}</button>}
        </div>
      )}
      {asking && (
        <form
          className="confirm"
          onSubmit={(e) => {
            e.preventDefault();
            void send();
          }}
        >
          {asking === "approve" ? (
            <p>
              tada then opens a pull request on <strong><Text>{change.product}</Text></strong> for exactly the tree <code className="tree">{tree}</code>. Whoever can
              read that repository sees it. It merges nothing: a person does that on GitHub.{" "}
              {change.closingNote ? "Later agents of this repository can read the closing note." : "There is no closing note for later agents."}
            </p>
          ) : (
            <p>
              The change with the tree <code className="tree">{tree}</code> leaves staging, and a person must look at the work item.
              {promotion && " tada closes its pull request."}
            </p>
          )}
          {asking === "approve" && unopened.length > 0 && (
            <p className="warning">
              You have not opened the difference of {unopened.length === 1 ? "one file" : `${unopened.length} files`}. <Jump to="difference">Look at it</Jump>
            </p>
          )}
          {asking === "approve" && accepted.length > 0 && (
            <>
              <p className="warning">You accept this:</p>
              <ul>
                {accepted.map((gate) => (
                  <li key={gate}>
                    <strong>
                      <Text>{named(gate)}</Text>
                    </strong>
                    : {accepting(gate)}
                  </li>
                ))}
              </ul>
            </>
          )}
          {asking === "approve" && unseen.length > 0 && (
            <>
              <p className="warning">This page did not show you {unseen.length === 1 ? "one file" : `${unseen.length} files`} of this change:</p>
              <ul>
                {unseen.map((file) => (
                  <li key={file.path}>
                    <code>
                      <Text>{file.path}</Text>
                    </code>
                  </li>
                ))}
              </ul>
              <label>
                <input type="checkbox" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} /> I take {unseen.length === 1 ? "this file as it is" : "these files as they are"}
              </label>
            </>
          )}
          {asking === "approve" && notShown > 0 && (
            <>
              <p className="warning">No test shows {notShown === 1 ? "one acceptance criterion" : `${notShown} acceptance criteria`} of the item:</p>
              <ul>
                {change.criteria?.criteria
                  .filter((c) => !c.shown)
                  .map((c) => (
                    <li key={c.number}>
                      {c.number}. <Text>{c.text}</Text>
                    </li>
                  ))}
              </ul>
              <label>
                <input type="checkbox" checked={without} onChange={(e) => setWithout(e.target.checked)} /> The change may go on without a test for {notShown === 1 ? "it" : "them"}
              </label>
            </>
          )}
          <label>
            {asking === "reject"
              ? "Reason (a person must be able to go on from it)"
              : needsReason
                ? "Reason (it is on the pull request, for everybody who can read that repository)"
                : "Reason (can be empty)"}
            <textarea value={reason} maxLength={1900} rows={3} required={needsReason} onChange={(e) => setReason(e.target.value)} />
          </label>
          <div className="actions">
            <button className={asking === "approve" ? "primary" : "danger"} type="submit" disabled={busy || notReady}>
              {asking === "approve" ? `Approve ${tree.slice(0, 12)}` : `Reject ${tree.slice(0, 12)}`}
            </button>
            <button type="button" disabled={busy} onClick={() => setAsking(undefined)}>
              Cancel
            </button>
          </div>
        </form>
      )}
      {error && <Problem error={error} />}
    </>
  );
}
