import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import { useLoad, type Api } from "./api";
import { Source, Text } from "./text";
import { Badge, euro, Link, Problem, Time } from "./ui";

interface Page<T> {
  rows: T[];
  more: boolean;
}

/** A list that grows by a page when a person asks for older rows. */
function usePages<T extends { id: string }>(load: (before: string) => Promise<Page<T>>, key: string) {
  const first = useLoad(() => load(""), key);
  const [older, setOlder] = useState<Page<T>>();
  const [error, setError] = useState<ConnectError>();
  const rows = [...(first.data?.rows ?? []), ...(older?.rows ?? [])];
  const next = async () => {
    try {
      const page = await load(rows.at(-1)?.id ?? "");
      setOlder({ rows: [...(older?.rows ?? []), ...page.rows], more: page.more });
      setError(undefined);
    } catch (e) {
      setError(ConnectError.from(e));
    }
  };
  const reload = () => {
    setOlder(undefined);
    first.reload();
  };
  return { rows, more: (older ?? first.data)?.more ?? false, next, reload, error: first.error ?? error, ready: first.data !== undefined, loading: first.loading };
}

type Pages = ReturnType<typeof usePages>;

function End({ pages, empty }: { pages: Omit<Pages, "rows"> & { rows: unknown[] }; empty: string }) {
  return (
    <>
      {pages.error && <Problem error={pages.error} />}
      {pages.ready && pages.rows.length === 0 && <p className="note">{empty}</p>}
      {pages.more && <button onClick={() => void pages.next()}>Show older ones</button>}
    </>
  );
}

const changes: Record<string, string> = { undecided: "waits for a decision", open: "pull request open", opening: "pull request opening", closed: "pull request closed" };

export function Runs({ api, undecided, item }: { api: Api; undecided: boolean; item: string }) {
  const pages = usePages(
    async (before) => {
      const answer = await api.overview.listRuns({ before, undecided, workItemId: item });
      return { rows: answer.runs, more: answer.more };
    },
    `runs ${undecided} ${item}`,
  );
  return (
    <>
      <div className="title">
        <h1>{item ? "Runs of one work item" : "Runs"}</h1>
        <div className="choices">
          <Link to="/" current={!undecided && !item}>
            All
          </Link>
          <Link to="/?undecided" current={undecided}>
            Waiting for a decision
          </Link>
          <button onClick={pages.reload} disabled={pages.loading}>
            Refresh
          </button>
        </div>
      </div>
      {pages.rows.length > 0 && (
        <table>
          <thead>
            <tr>
              <th>Work</th>
              <th>Run</th>
              <th>Change</th>
              <th className="number">Cost</th>
              <th>Started</th>
            </tr>
          </thead>
          <tbody>
            {pages.rows.map((run) => (
              <tr key={run.id}>
                <td>
                  <Link to={`/runs/${run.id}`}>
                    <Text>{run.title}</Text>
                  </Link>
                  <div className="under">
                    <Text>{run.repository}</Text>
                    {run.madeUp && <span className="tag">test, without a model</span>}
                  </div>
                </td>
                <td>
                  <Badge>{run.status}</Badge>
                  {run.endReason && (
                    <div className="under reason">
                      <Text>{run.endReason}</Text>
                    </div>
                  )}
                </td>
                <td>{run.change && <Badge>{changes[run.change] ?? run.change}</Badge>}</td>
                <td className="number">{euro(run.costMicroeuro)}</td>
                <td>
                  <Time at={run.createdAt} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <End pages={pages} empty={undecided ? "No change waits for a decision." : "There are no runs yet."} />
    </>
  );
}

export function WorkItems({ api }: { api: Api }) {
  const pages = usePages(async (before) => {
    const answer = await api.overview.listWorkItems({ before });
    return { rows: answer.workItems, more: answer.more };
  }, "work items");
  return (
    <>
      <div className="title">
        <h1>Work items</h1>
        <button onClick={pages.reload} disabled={pages.loading}>
          Refresh
        </button>
      </div>
      {pages.rows.length > 0 && (
        <table>
          <thead>
            <tr>
              <th>Work</th>
              <th>State</th>
              <th>Last run</th>
              <th className="number">Runs</th>
              <th>Created</th>
            </tr>
          </thead>
          <tbody>
            {pages.rows.map((item) => (
              <tr key={item.id}>
                <td>
                  <Text>{item.title}</Text>
                  <div className="under">
                    <Text>{item.repository}</Text>
                    {item.sourceUrl && (
                      <>
                        {" · "}
                        <Source url={item.sourceUrl} />
                      </>
                    )}
                  </div>
                </td>
                <td>
                  <Badge>{item.state}</Badge>
                </td>
                <td>
                  {item.lastRunId && (
                    <Link to={`/runs/${item.lastRunId}`}>
                      <Badge>{item.lastRunStatus}</Badge>
                    </Link>
                  )}
                </td>
                <td className="number">{item.runs > 0 ? <Link to={`/?item=${item.id}`}>{item.runs}</Link> : 0}</td>
                <td>
                  <Time at={item.createdAt} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <End pages={pages} empty="There are no work items yet." />
    </>
  );
}
