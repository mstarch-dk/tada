import { ConnectError } from "@connectrpc/connect";
import type { MessageInitShape } from "@bufbuild/protobuf";
import { useEffect, useRef, useState } from "react";
import { useLoad, type Api } from "./api";
import type { GetCriteriaProposalsResponse, ProposeCriteriaRequestSchema } from "./gen/tada/v1/planning_pb";
import { plain, Text } from "./text";
import { euro, Problem } from "./ui";

/** What the model reads: the number of an item, or the texts of one that is not stored yet. */
export type Asked = Omit<MessageInitShape<typeof ProposeCriteriaRequestSchema>, "$typeName" | "repository">;

const pause = 1000;
const longest = 4 * 60; // looks; the worker gives up before that

/** A criterion is one line of text, with how somebody sees that it is met. */
const line = (criterion: string, check: string) => plain(`${criterion.trim().replace(/[.;]$/, "")}. Check: ${check.trim()}`);

/**
 * Proposals of a model for the acceptance criteria. It is asked only when a
 * person clicks, because it costs money. Its text may come from somebody hostile
 * who wrote the item, so it is shown only as text, and nothing is taken over by
 * itself.
 */
export function Proposals({ api, repository, about, reads, busy = false, onTake, onAsked }: {
  api: Api;
  repository: string;
  about: () => Asked;
  /** Says what the model reads. */
  reads: string;
  busy?: boolean;
  /** Adds one criterion to those of the person. False: that was refused, and the page says why. */
  onTake: (criterion: string) => boolean | Promise<boolean>;
  onAsked?: (id: string) => void;
}) {
  const offer = useLoad(() => api.planning.getCriteriaOffer({ repository }), `offer ${repository}`);
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState<ConnectError>();
  const [answer, setAnswer] = useState<GetCriteriaProposalsResponse>();
  const [left, setLeft] = useState<{ key: number; text: string }[]>([]);
  const here = useRef(true);
  useEffect(() => {
    here.current = true;
    return () => void (here.current = false);
  }, []);

  const ask = async () => {
    setAsking(true);
    setError(undefined);
    setAnswer(undefined);
    setLeft([]);
    try {
      const { id } = await api.planning.proposeCriteria({ repository, ...about() });
      onAsked?.(id);
      for (let look = 0; here.current; look++) {
        const now = await api.planning.getCriteriaProposals({ id });
        if (!here.current) return;
        if (now.done) {
          setAnswer(now);
          setLeft(now.proposals.map((p, key) => ({ key, text: line(p.criterion, p.check) })));
          break;
        }
        if (look >= longest) throw new ConnectError("There is no answer yet. Ask again later");
        await new Promise((next) => setTimeout(next, pause));
      }
    } catch (problem) {
      if (here.current) setError(ConnectError.from(problem));
    }
    if (!here.current) return;
    setAsking(false);
    offer.reload();
  };
  const drop = (key: number) => setLeft((all) => all.filter((p) => p.key !== key));
  const take = async ({ key, text }: { key: number; text: string }) => {
    if (await onTake(text.replace(/\s+/g, " ").trim())) drop(key);
  };

  if (!offer.data) return offer.error ? <p className="note">No proposals of a model: <Text>{offer.error.rawMessage}</Text></p> : null;
  const { obstacle, model, highestCostMicroeuro, spentMicroeuro, limitMicroeuro } = offer.data;
  return (
    <div className="proposals" role="group" aria-label="Proposals of a model">
      {obstacle ? (
        <p className="note">
          No proposals of a model: <Text>{obstacle}</Text>
        </p>
      ) : (
        <>
          <button type="button" disabled={busy || asking || offer.loading} onClick={() => void ask()}>
            {asking ? "The model is thinking" : `Propose criteria, for at most ${euro(highestCostMicroeuro)}`}
          </button>{" "}
          <span className="note">
            <Text>{model}</Text> reads {reads}. Planning used {euro(spentMicroeuro)} of {euro(limitMicroeuro)} in 24 hours.
          </span>
        </>
      )}
      {error && <Problem error={error} />}
      <div role="status">
        {answer && (
          <p className="note">
            {answer.problem ? <Text>{`No proposals: ${answer.problem}.`}</Text> : "A model wrote this. Nothing of it is saved until you take it over."} This question cost {euro(answer.costMicroeuro)}.
            {answer.shortened && " A text was too long, so the model read only its beginning."}
          </p>
        )}
      </div>
      {answer && answer.questions.length > 0 && (
        <>
          <h3>The model asks</h3>
          <ul className="entries">
            {answer.questions.map((question, i) => (
              <li key={i}>
                <Text>{question}</Text>
              </li>
            ))}
          </ul>
          <p className="note">Answer in the description, and ask again.</p>
        </>
      )}
      {left.length > 0 && (
        <ul className="rows">
          {left.map((proposal, i) => (
            <li key={proposal.key}>
              <textarea aria-label={`Proposal ${i + 1}`} rows={2} value={proposal.text} onChange={(e) => setLeft((all) => all.map((p) => (p.key === proposal.key ? { ...p, text: e.target.value } : p)))} />
              <div className="actions">
                <button type="button" aria-label={`Take over proposal ${i + 1}`} disabled={busy || proposal.text.trim() === ""} onClick={() => void take(proposal)}>
                  Take over
                </button>
                <button type="button" aria-label={`Drop proposal ${i + 1}`} onClick={() => drop(proposal.key)}>
                  Drop
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
