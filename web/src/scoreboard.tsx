import { useLoad, type Api } from "./api";
import type { Figure, ModelScore, ProviderUse, Ranking, Use } from "./gen/tada/v1/scoreboard_pb";
import { Text } from "./text";
import { Link, Problem, Section } from "./ui";

const results = (s: ModelScore) => s.unchanged + s.edited + s.editUnknown + s.reverted + s.closed + s.notFinished;
const percent = (share: number) => `${Math.round(100 * share)} %`;
const euros = (microeuro: number) => `€${(microeuro / 1e6).toFixed(2)}`;
const minutes = (seconds: number) => `${Math.round(seconds / 60)} min`;
const words = (type: string) => type.replaceAll("_", " ") || "type of work not known";

/** A number with its interval below it, which nobody should overlook. */
function Shown({ figure, as }: { figure?: Figure; as: (value: number) => string }) {
  if (!figure) return <>–</>;
  return (
    <>
      {as(figure.value)}
      <span className="under">
        {!figure.hasInterval ? "too few items for an interval" : figure.noHigh ? `${as(figure.low)} or more` : `${as(figure.low)} to ${as(figure.high)}`}
      </span>
    </>
  );
}

/** What is not in the share, so that nothing is hidden. It stands below the model, because a column of it would take the place of the numbers. */
function Rest({ score: s }: { score: ModelScore }) {
  const parts = [
    [s.open, "still open"],
    [s.otherEnd, "ended without a change for a good reason"],
    [s.unclear, "failed, and nobody has said why"],
    [s.apart, "not because of the model"],
  ] as const;
  const shown = parts.filter(([count]) => count > 0);
  return (
    <>
      {shown.map(([count, what]) => (
        <span className="under" key={what}>
          {count} {what}
        </span>
      ))}
      {s.costApartMicroeuro > 0n && <span className="under">{euros(Number(s.costApartMicroeuro))} of runs that failed for another reason, not in the cost</span>}
    </>
  );
}

function Best({ ranking, least }: { ranking: Ranking; least: number }) {
  if (ranking.byAccepted.length === 0) return <p className="note">No ranking: it needs two models with at least {least} items with a result each.</p>;
  const list = (title: string, models: string[], close: boolean) =>
    models.length > 0 && (
      <p>
        {title}:{" "}
        {models.map((model, i) => (
          <span key={model}>
            {i > 0 && ", "}
            {i + 1}. <Text>{model}</Text>
          </span>
        ))}
        {close && <span className="note"> (the first two are so close that it can be chance)</span>}
      </p>
    );
  return (
    <>
      {list("Most accepted", ranking.byAccepted, ranking.acceptedClose)}
      {list("Least cost for each accepted item", ranking.byCost, ranking.costClose)}
    </>
  );
}

/** Two versions under one name are two models. */
function Version({ of }: { of: { version: string; versionUnknown: boolean } }) {
  if (of.versionUnknown) return <span className="under">version not known</span>;
  return of.version ? (
    <span className="under">
      version <Text>{of.version}</Text>
    </span>
  ) : null;
}

function Calls({ use }: { use?: Use }) {
  if (!use) return null;
  return (
    <>
      <td className="number">{String(use.calls)}</td>
      <td className="number">{String(use.outages)}</td>
      <td className="number">{String(use.otherFailures)}</td>
      <td className="number">{String(use.retries)}</td>
      <td className="number">{Math.round(use.medianSeconds)} s</td>
      <td className="number">{percent(use.cached)}</td>
      <td className="number">{euros(Number(use.costMicroeuro))}</td>
    </>
  );
}

/** How the calls went. A provider can fail although its models are good. */
function Providers({ providers }: { providers: ProviderUse[] }) {
  return (
    <Section title="Providers" note="All calls that reached a provider, also for evaluations. Below each provider are its models. This says nothing about the quality of their work.">
      <div className="scores">
        <table>
          <thead>
            <tr>
              <th>Provider and model</th>
              <th className="number">Calls</th>
              <th className="number">Failed because of the provider</th>
              <th className="number">Failed for another reason</th>
              <th className="number">Tried again</th>
              <th className="number">Time of an answer (median)</th>
              <th className="number">Input from the cache</th>
              <th className="number">Cost</th>
            </tr>
          </thead>
          {providers.map((p) => (
            <tbody key={p.provider}>
              <tr>
                <th scope="rowgroup">
                  <Text>{p.provider}</Text>
                </th>
                <Calls use={p.total} />
              </tr>
              {p.models.map((m) => (
                <tr key={`${m.model} ${m.version}`}>
                  <td>
                    <Text>{m.model}</Text>
                    <Version of={m} />
                  </td>
                  <Calls use={m.use} />
                </tr>
              ))}
            </tbody>
          ))}
        </table>
      </div>
    </Section>
  );
}

const abouts: Record<string, string> = {
  implementer: "An accepted change counts for the model that wrote it. Cost and time are those of whole runs, with reviews and further tries.",
  reviewer: "What became of the changes that it looked at. Cost and time are only its own. There is no ranking, because the implementer decides more about the result.",
  planner: "Accepted means that a person approved the plan.",
};

/** Which models did which work, how much was accepted, and what that cost. It changes nothing. */
export function Scoreboard({ api, days }: { api: Api; days: number }) {
  const { data, error } = useLoad(() => api.scoreboard.getScoreboard({ days }), `scoreboard ${days}`);
  const groups = new Map<string, ModelScore[]>();
  for (const s of data?.scores ?? []) {
    const key = `${s.role}, ${words(s.type)}`;
    groups.set(key, [...(groups.get(key) ?? []), s]);
  }
  return (
    <>
      <div className="title">
        <h1>Models</h1>
        <div className="choices">
          <Link to="/models" current={days !== 30}>
            180 days
          </Link>
          <Link to="/models?days=30" current={days === 30}>
            30 days
          </Link>
        </div>
      </div>
      <div className="warning">
        <p>
          <strong>Models get different items, so easy work flatters one of them.</strong> The small numbers are 95 % intervals: the truth can be anywhere in them.
        </p>
        <p>This page only informs you. An administrator changes a model with <code>tada models set</code>.</p>
      </div>
      {error && <Problem error={error} />}
      {data && data.scores.length === 0 && <p>No model has worked on an item in this time. Runs with a script or a recording in place of a model do not count.</p>}
      {[...groups].map(([title, scores]) => {
        const { role, type } = scores[0]!;
        const ranking = role === "implementer" ? data?.rankings.find((r) => r.type === type) : undefined;
        return (
          <Section key={title} title={title[0]!.toUpperCase() + title.slice(1)} note={abouts[role]}>
            {ranking && <Best ranking={ranking} least={data!.leastItems} />}
            <div className="scores">
              <table>
                <thead>
                  <tr>
                    <th>Model</th>
                    <th className="number">Accepted</th>
                    {role === "planner" ? (
                      <th className="number">Approved</th>
                    ) : (
                      <>
                        <th className="number">Merged unchanged</th>
                        <th className="number">Merged after an edit</th>
                        <th className="number">Merged, edit not known</th>
                        <th className="number">Reverted</th>
                      </>
                    )}
                    <th className="number">Closed</th>
                    <th className="number">Not finished</th>
                    <th className="number">Cost for each accepted</th>
                    <th className="number">Time for each accepted</th>
                  </tr>
                </thead>
                <tbody>
                  {scores.map((s) => (
                    <tr key={`${s.provider} ${s.model} ${s.version}`}>
                      <th scope="row">
                        <Text>{s.model}</Text>
                        <Version of={s} />
                        {s.provider && (
                          <span className="under">
                            from <Text>{s.provider}</Text>
                          </span>
                        )}
                        <span className="under">{results(s)} with a result</span>
                        <Rest score={s} />
                      </th>
                      <td className="number">
                        <Shown figure={s.accepted} as={percent} />
                      </td>
                      {role === "planner" ? (
                        <td className="number">{s.editUnknown}</td>
                      ) : (
                        <>
                          <td className="number">{s.unchanged}</td>
                          <td className="number">{s.edited}</td>
                          <td className="number">{s.editUnknown}</td>
                          <td className="number">{s.reverted}</td>
                        </>
                      )}
                      <td className="number">{s.closed}</td>
                      <td className="number">{s.notFinished}</td>
                      <td className="number">
                        <Shown figure={s.costPerAccepted} as={euros} />
                      </td>
                      <td className="number">
                        <Shown figure={s.secondsPerAccepted} as={minutes} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Section>
        );
      })}
      {data && data.providers.length > 0 && <Providers providers={data.providers} />}
    </>
  );
}
