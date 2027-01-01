import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import { useLoad, type Api } from "./api";
import type { Limit } from "./gen/tada/v1/control_pb";
import { InstallationAskers } from "./review";
import { Text } from "./text";
import { Problem, Section } from "./ui";

/** Shows the limits of runs, and lets an administrator change those with a ceiling (ADR-0026). */
export function Limits({ api, roles }: { api: Api; roles: string[] }) {
  const { data, error, loading, reload } = useLoad(() => api.control.getLimits({}), "limits");
  const [values, setValues] = useState<Record<string, string>>({});
  const [reason, setReason] = useState("");
  const [failed, setFailed] = useState<ConnectError>();
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const mayChange = roles.includes("admin");
  const limits = data?.limits ?? [];
  const below = limits.filter((l) => l.ceiling !== undefined);
  const others = limits.filter((l) => l.ceiling === undefined);
  const changes = below.flatMap((l) => {
    const text = values[l.name] ?? "";
    return text.trim() === "" || Number(text) === l.value ? [] : [{ name: l.name, value: Number(text), before: l.value }];
  });

  const save = async () => {
    setBusy(true);
    setFailed(undefined);
    setSaved(false);
    try {
      await api.control.setLimits({ changes, reason });
      setValues({});
      setReason("");
      setSaved(true);
      reload();
    } catch (e) {
      setFailed(ConnectError.from(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div className="title">
        <h1>Limits</h1>
        <button onClick={reload} disabled={loading}>
          Refresh
        </button>
      </div>
      {error && <Problem error={error} />}
      {data && (
        <>
          <Section
            title="Money and work at the same time"
            note="A change counts at once for what begins next, and stops nothing that works. Each value goes up to its ceiling, which only a server administrator can raise."
          >
            <form
              className="limits"
              onSubmit={(e) => {
                e.preventDefault();
                void save();
              }}
            >
              <table>
                <thead>
                  <tr>
                    <th>Limit</th>
                    <th className="number">Now</th>
                    <th className="number">Ceiling</th>
                    {mayChange && <th>New value</th>}
                  </tr>
                </thead>
                <tbody>
                  {below.map((l) => (
                    <tr key={l.name}>
                      <Name of={l} />
                      <td className="number">{l.value}</td>
                      <td className="number">{l.ceiling}</td>
                      {mayChange && (
                        <td>
                          <input
                            type="number"
                            aria-label={`New value of ${l.name}`}
                            min={l.name.endsWith("-cost") ? 0.01 : 1}
                            max={l.ceiling}
                            step={l.name.endsWith("-cost") ? 0.01 : 1}
                            value={values[l.name] ?? ""}
                            onChange={(e) => {
                              setSaved(false);
                              setValues({ ...values, [l.name]: e.target.value });
                            }}
                          />
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
              {mayChange ? (
                <>
                  <label>
                    Why, for the audit log
                    <input value={reason} maxLength={1000} required onChange={(e) => setReason(e.target.value)} />
                  </label>
                  <p>
                    <button className="primary" type="submit" disabled={busy || loading || changes.length === 0 || reason.trim() === ""}>
                      Change
                    </button>
                  </p>
                </>
              ) : (
                <p className="note">An administrator can change them.</p>
              )}
            </form>
            {saved && <p role="status">Changed.</p>}
            {failed && <Problem error={failed} />}
          </Section>
          <InstallationAskers api={api} roles={roles} />
          <Section title="Only on the server" note="A server administrator changes these with orchestrator-worker limits. The definitions can set lower ones, and the lowest counts.">
            <table>
              <thead>
                <tr>
                  <th>Limit</th>
                  <th className="number">Now</th>
                </tr>
              </thead>
              <tbody>
                {others.map((l) => (
                  <tr key={l.name}>
                    <Name of={l} />
                    <td className="number">{l.value}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Section>
        </>
      )}
    </>
  );
}

function Name({ of }: { of: Limit }) {
  return (
    <td className="wide">
      <Text>{of.name}</Text>
      <span className="under">
        <Text>{of.about}</Text>
      </span>
    </td>
  );
}
