import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import type { Api } from "./api";
import type { GetChangeResponse } from "./gen/tada/v1/change_pb";
import { Text } from "./text";
import { Badge, Problem, Section, Time } from "./ui";

/** What an approval in spite of a gate means. tada review has the same words. */
export const accepting = (gate: string) =>
  ({
    lint: "the findings of the linters go to the product with the change.",
    test_integrity: "the change to the tests that were there goes to the product. A fault can hide behind it.",
    existing_tests: "tests as they were before the change do not pass on it. Something that worked can be broken.",
    reproduction: "no new test shows that the change repairs what it should. Only you have judged it.",
  })[gate] ?? "the change goes to the product although it does not meet this rule.";

/**
 * Approves or rejects the tree that this page shows, and no other: the tree
 * comes from the same answer as the diff above it. If the change has another
 * tree by now, the server refuses, and the person has to look again.
 */
export function Decision({ api, run, change, roles, onDecided }: { api: Api; run: string; change: GetChangeResponse; roles: string[]; onDecided: () => void }) {
  const [asking, setAsking] = useState<"approve" | "reject">();
  const [reason, setReason] = useState("");
  const [error, setError] = useState<ConnectError>();
  const [busy, setBusy] = useState(false);
  const [confirmed, setConfirmed] = useState(false);
  const [without, setWithout] = useState(false);

  const { tree, decision, promotion, openGates } = change;
  const unseen = change.files.filter((file) => file.unseen);
  const notShown = change.criteria?.toConfirm ?? 0;
  const mayDecide = roles.includes("approver") || roles.includes("admin");
  const over = promotion?.status === "merged" || promotion?.status === "closed";
  const canApprove = mayDecide && !decision && change.problems.length === 0;
  // An approval can be taken back until the merge. A change without a decision can always be rejected.
  const canReject = mayDecide && !over && (!decision || (decision.decision === "approved" && change.problems.length === 0));

  const needsReason = asking === "reject" || openGates.length > 0;
  const notReady =
    (needsReason && reason.trim() === "") || (asking === "approve" && ((unseen.length > 0 && !confirmed) || (notShown > 0 && !without)));

  const send = async () => {
    setBusy(true);
    setError(undefined);
    try {
      if (asking === "approve") await api.changes.approveChange({ runId: run, tree, reason, unseen: unseen.length, notShown, inSpiteOf: openGates });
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
    <Section title="Decision">
      <p>
        Tree <code className="tree">{tree}</code>
      </p>
      {decision && (
        <p>
          <Badge>{decision.decision}</Badge> by <Text>{decision.login}</Text>, <Time at={decision.decidedAt} />
          {decision.exception && <span className="tag">exception: this person also started or steered the run</span>}
          {decision.inSpiteOf.length > 0 && (
            <span className="under">
              In spite of these gates, which failed: <Text>{decision.inSpiteOf.join(", ").replaceAll("_", " ")}</Text>
            </span>
          )}
          {decision.reason && (
            <span className="under">
              <Text>{decision.reason}</Text>
            </span>
          )}
        </p>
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
              {change.closingNote ? "Later agents of this repository can read the closing note above." : "There is no closing note for later agents."}
            </p>
          ) : (
            <p>
              The change with the tree <code className="tree">{tree}</code> leaves staging, and a person must look at the work item.
              {promotion && " tada closes its pull request."}
            </p>
          )}
          {asking === "approve" && openGates.length > 0 && (
            <>
              <p className="warning">You accept that {openGates.length === 1 ? "this gate" : "these gates"} failed:</p>
              <ul>
                {openGates.map((gate) => (
                  <li key={gate}>
                    <strong>
                      <Text>{gate.replaceAll("_", " ")}</Text>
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
    </Section>
  );
}
