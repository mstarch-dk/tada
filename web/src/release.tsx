import { ConnectError } from "@connectrpc/connect";
import { useRef, useState } from "react";
import { useLoad, type Api } from "./api";
import { checksAddress } from "./checks";
import { Choice } from "./edit";
import type { BacklogItemDetails } from "./gen/tada/v1/backlog_pb";
import type { ForeseenRequest, PreviewReleaseResponse, ReleasePreview } from "./gen/tada/v1/release_pb";
import { AnswerForm, RequestEntry, type SendAnswer } from "./requests";
import { modeChoices } from "./mode";
import { reviewChoices, reviewText } from "./review";
import { Costs, Duplicates, RefusedWorkForm } from "./releasecheck";
import { Block, Text } from "./text";
import { backlogAddress, Badge, go, ItemLink, Link, mayChange, Problem, Section } from "./ui";

/** The address of the page that releases these items. */
export const releaseAddress = (repository: string, numbers: string[] = []) => `${backlogAddress(repository, "release")}${numbers.length > 0 ? `?items=${numbers.map(encodeURIComponent).join(",")}` : ""}`;

export function ReleasePage({ api, repository, query, roles }: { api: Api; repository: string; query: URLSearchParams; roles: string[] }) {
  const numbers = (query.get("items") ?? "").split(",").filter(Boolean);
  return (
    <>
      <p className="note">
        <Link to={backlogAddress(repository)}>
          Backlog of <Text>{repository}</Text>
        </Link>
      </p>
      <h1>Release items to tada</h1>
      <p className="note">
        Before you do: <Link to={checksAddress(repository)}>what tada can check in this repository</Link>, and what it leaves to you.
      </p>
      {!mayChange(roles) ? (
        <p>You need the role operator to release items.</p>
      ) : numbers.length === 0 ? (
        <Choose api={api} repository={repository} />
      ) : (
        <Decide api={api} repository={repository} numbers={numbers} roles={roles} />
      )}
    </>
  );
}

function Choose({ api, repository }: { api: Api; repository: string }) {
  const { data, error } = useLoad(() => api.backlog.listItems({ repository, states: ["draft", "needs_info", "ready", "needs_person"] }), `release ${repository}`);
  const [chosen, setChosen] = useState<string[]>([]);
  if (!data) return error ? <Problem error={error} /> : <p className="note">Loading</p>;
  const items = data.items.filter((item) => !item.released && !item.forPerson);
  if (items.length === 0) return <p className="note">There is no item that can be released.</p>;
  return (
    <>
      <p className="note">Choose items. An epic stands for the open items inside it. You read them on the next page, before anything is released.</p>
      <ul className="rows">
        {items.map((item) => (
          <li key={item.number}>
            <label className="check">
              <input type="checkbox" checked={chosen.includes(item.number)} onChange={(e) => setChosen(e.target.checked ? [...chosen, item.number] : chosen.filter((number) => number !== item.number))} />{" "}
              <Text>{`${item.number} ${item.title}`}</Text> <Badge>{item.state}</Badge> {item.children > 0 && <span className="tag">epic with {item.children} items</span>}
            </label>
          </li>
        ))}
      </ul>
      <button className="primary" disabled={chosen.length === 0} onClick={() => go(releaseAddress(repository, chosen))}>
        Read them
      </button>
    </>
  );
}

/** All that an agent gets of an item. If it changes, the person has not accepted it. */
const textOf = (details: BacklogItemDetails, parents: BacklogItemDetails[]) => {
  const parent = parents.find((p) => p.item!.number === details.item!.parent);
  return JSON.stringify([details.item!.title, details.description, details.acceptanceCriteria.map((c) => c.text), parent?.item!.number, parent?.item!.title, parent?.description]);
};

function Decide({ api, repository, numbers, roles }: { api: Api; repository: string; numbers: string[]; roles: string[] }) {
  const loaded = useLoad(() => api.release.previewRelease({ repository, numbers }), `release ${repository} ${numbers.join()}`);
  const { data, loading, reload } = loaded;
  // The text of each item that the person has accepted by leaving it ticked.
  const [changed, setAccepted] = useState<Record<string, string>>();
  // What was there first, and not what a refresh brings.
  const first = useRef<Record<string, string>>(undefined);
  if (data && !first.current) first.current = Object.fromEntries(data.items.filter((i) => !i.refused && !i.details!.item!.released).map((i) => [i.details!.item!.number, textOf(i.details!, data.parents)]));
  const accepted = changed ?? first.current;
  const [types, setTypes] = useState<Record<string, string>>({});
  const [mode, setMode] = useState<string>();
  const [modesOf, setModesOf] = useState<Record<string, string>>({});
  const [reviewsOf, setReviewsOf] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [refusal, setRefusal] = useState<ConnectError>();
  const [released, setReleased] = useState(0);
  if (!data) return loaded.error ? <Problem error={loaded.error} /> : <p className="note">Loading</p>;

  const busy = saving || loading;
  const now = (i: ReleasePreview) => textOf(i.details!, data.parents);
  const isChosen = (i: ReleasePreview) => !i.refused && accepted?.[i.details!.item!.number] === now(i);
  const isChanged = (i: ReleasePreview) => accepted?.[i.details!.item!.number] !== undefined && !isChosen(i) && !i.refused;
  const typeOf = (i: ReleasePreview) => types[i.details!.item!.number] ?? (data.types.includes(i.type) ? i.type : "");
  const modeOf = (i: ReleasePreview) => modesOf[i.details!.item!.number] ?? mode ?? data.defaultMode;
  const reviewOf = (i: ReleasePreview) => reviewsOf[i.details!.item!.number] ?? (i.details!.item!.reviewPolicy || "repository");
  const lacksCriteria = (i: ReleasePreview) => data.typesWithCriteria.includes(typeOf(i)) && i.details!.acceptanceCriteria.length === 0;
  const chosen = data.items.filter(isChosen);
  const accept = (i: ReleasePreview, on: boolean) => {
    const { [i.details!.item!.number]: _, ...others } = accepted ?? {};
    setAccepted(on ? { ...others, [i.details!.item!.number]: now(i) } : others);
  };

  const write = async (send: () => Promise<unknown>) => {
    setSaving(true);
    setRefusal(undefined);
    try {
      await send();
      return true;
    } catch (e) {
      setRefusal(ConnectError.from(e));
      return false;
    } finally {
      setSaving(false);
      reload(); // also after a refusal: the page then shows what is true now
    }
  };
  const release = () =>
    void write(async () => {
      const parent = (number: string) => data.parents.find((p) => p.item!.number === number)?.item!.version ?? 0;
      const items = chosen.map((i) => ({ number: i.details!.item!.number, version: i.details!.item!.version, type: typeOf(i), mode: modeOf(i), review: reviewsOf[i.details!.item!.number] ?? "", parentVersion: parent(i.details!.item!.parent) }));
      await api.release.releaseItems({ repository, items });
      setReleased(items.length);
      setAccepted({});
    });
  const overrule = async (i: ReleasePreview, reason: string) => {
    const { number, version } = i.details!.item!;
    const rules = i.refusedWork.filter((r) => !r.overruled).map((r) => r.rule);
    if (await write(() => api.release.overruleRules({ repository, number, version, rules, reason }))) accept(i, true);
  };
  const answer = (number: number, version: number, reply: "yes" | "no", reason: string) => api.backlog.answerRequest({ repository, number, version, answer: reply, reason });
  const answerForeseen = (f: ForeseenRequest): SendAnswer => (reply, reason) =>
    write(async () => {
      const { number } = await api.backlog.raiseRequest({ repository, question: f.question, reason: f.reason, item: f.item, notWidening: true, waiting: [f.item] });
      const { requests } = await api.backlog.listRequests({ repository });
      await answer(number, requests.find((r) => r.number === number)!.version, reply, reason);
    });

  return (
    <>
      {refusal && <Problem error={refusal} />}
      {loaded.error && <Problem error={loaded.error} />}
      {released > 0 && (
        <p className="note" role="status">
          {released === 1 ? "1 item is" : `${released} items are`} released.
        </p>
      )}
      <Conditions data={data} />
      <Section title="Where tada waits for you" note="The mode changes no check: the gates are the same in all three, and whether tada's reviewer looks at a change is a choice of its own, below. You can change it later, also while tada works.">
        {/* A choice for all takes back those for one item. */}
        <Choice name="Mode of all items" value={mode ?? data.defaultMode} options={modeChoices} onChange={(all) => (setMode(all), setModesOf({}))} />
        {data.needsApproval.length === 0 ? (
          <p className="note">In auto and plan, a change that meets its gates becomes a pull request without your approval in tada. A person merges it on GitHub, always.</p>
        ) : (
          <>
            <p className="note">In this repository, a person approves every change in tada before it goes to GitHub, in auto and plan too:</p>
            <ul>
              {data.needsApproval.map((why) => (
                <li key={why}>
                  <Text>{why}</Text>
                </li>
              ))}
            </ul>
          </>
        )}
      </Section>
      <Section title={`Questions to answer first: ${data.requests.length + data.foreseen.length}`} note="An item begins only when each request that it waits for has a yes.">
        {data.requests.length + data.foreseen.length === 0 && <p className="note">tada foresees none. A run can still find one: it then ends, and asks.</p>}
        <ul className="rows">
          {data.requests.map((request) => (
            <RequestEntry key={request.number} repository={repository} request={request} roles={roles} busy={busy} onAnswer={(reply, reason) => write(() => answer(request.number, request.version, reply, reason))} />
          ))}
          {data.foreseen.map((f) => (
            <li key={f.question}>
              <Badge>tada will ask with the release</Badge>
              <Block>{f.question}</Block>
              <AnswerForm name={f.item} busy={busy} onAnswer={answerForeseen(f)}>
                <Block>{f.reason}</Block>
              </AnswerForm>
            </li>
          ))}
        </ul>
      </Section>
      <Section title="What the agents get" note="You accept these texts with the release. If an assistant or an agent changes one, the release ends.">
        {data.items.length === 0 && <p className="note">There is no open item inside.</p>}
        {data.items.map((i) => {
          const item = i.details!.item!;
          return (
            <article key={item.number}>
              <div className="section-title">
                <h3>
                  <label className="check">
                    <input type="checkbox" aria-label={`Release ${item.number}`} checked={isChosen(i)} disabled={busy || !!i.refused} onChange={(e) => accept(i, e.target.checked)} /> <ItemLink repository={repository} number={item.number} title={item.title} />
                  </label>
                </h3>
                {isChosen(i) && <Choice name={`Type of ${item.number}`} value={typeOf(i)} options={data.types} empty="Choose" onChange={(type) => setTypes({ ...types, [item.number]: type })} />}
                {isChosen(i) && data.items.length > 1 && <Choice name={`Mode of ${item.number}`} value={modeOf(i)} options={modeChoices} onChange={(one) => setModesOf({ ...modesOf, [item.number]: one })} />}
              </div>
              {isChosen(i) && (
                <>
                  <Choice name={`Review of ${item.number}`} value={reviewOf(i)} options={reviewChoices} onChange={(one) => setReviewsOf({ ...reviewsOf, [item.number]: one })} />
                  {reviewOf(i) === "repository" && i.reviews[typeOf(i)] && (
                    <p className="note">
                      Here that is: <Text>{reviewText(i.reviews[typeOf(i)])}</Text>
                    </p>
                  )}
                </>
              )}
              {i.refused && (
                <p className="warning">
                  It cannot be released: <Text>{i.refused}</Text>
                </p>
              )}
              {isChosen(i) && lacksCriteria(i) && <p className="warning">It has no acceptance criteria, and this type needs them.</p>}
              <RefusedWorkForm item={i} busy={busy} onOverrule={(reason) => overrule(i, reason)} />
              <Duplicates repository={repository} item={i} />
              {isChanged(i) && (
                <p className="warning" role="alert">
                  Its text or that of its parent changed since you opened this page. Read it again before you tick it.
                </p>
              )}
              {item.released && <Badge>released to tada</Badge>}
              {item.openBlockers.length > 0 && (
                <p className="note">
                  It waits for <Text>{item.openBlockers.join(", ")}</Text>
                </p>
              )}
              {item.openQuestionCount > 0 && <p className="note">Nobody has answered {item.openQuestionCount} of its questions, and an agent does not see them.</p>}
              <Block>{i.details!.description || "(no description)"}</Block>
              {i.details!.acceptanceCriteria.length > 0 && (
                <ol>
                  {i.details!.acceptanceCriteria.map((c) => (
                    <li key={c.number} value={c.number}>
                      <Text>{c.text}</Text>
                    </li>
                  ))}
                </ol>
              )}
              {i.earlierRuns && (
                <>
                  <h4>About earlier runs</h4>
                  <Block>{i.earlierRuns}</Block>
                </>
              )}
            </article>
          );
        })}
      </Section>
      {data.parents.length > 0 && (
        <Section title="What they get about the parents" note="The agent of an item gets the text of its parent too.">
          {data.parents.map((parent) => (
            <article key={parent.item!.number}>
              <h3>
                <ItemLink repository={repository} number={parent.item!.number} title={parent.item!.title} />
              </h3>
              <Block>{parent.description || "(no description)"}</Block>
            </article>
          ))}
        </Section>
      )}
      {data.cost && <Costs cost={data.cost} types={chosen.map(typeOf)} />}
      <div className="actions">
        <button className="primary" disabled={busy || chosen.length === 0 || chosen.some((i) => !typeOf(i) || lacksCriteria(i))} onClick={release}>
          Release {chosen.length} {chosen.length === 1 ? "item" : "items"}
        </button>
        <button disabled={busy} onClick={reload}>
          Refresh
        </button>
      </div>
      {chosen.some((i) => !typeOf(i)) && <p className="note">Choose a type for each item. tada can do only these types.</p>}
    </>
  );
}

function Conditions({ data }: { data: PreviewReleaseResponse }) {
  return (
    <>
      {data.obstacles.length > 0 && (
        <div className="warning">
          <strong>Nothing begins at the moment.</strong> You can release the items now, and they begin later.
          <ul>
            {data.obstacles.map((obstacle) => (
              <li key={obstacle}>
                <Text>{obstacle}</Text>
              </li>
            ))}
          </ul>
        </div>
      )}
      <p className="note">
        {data.mayPullPackages
          ? "The runs may pull packages, as long as you have the role admin when they begin."
          : "The runs may pull no packages, because you are not an administrator. An item that needs a new one must be released by an administrator."}
      </p>
    </>
  );
}
