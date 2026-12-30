import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import type { Api } from "./api";
import { useHold } from "./live";
import { mayChange, Problem } from "./ui";

/** From the fewest stops to the most (ADR-0040). The gates are the same in all of them. */
export const modes: Record<string, string> = {
  auto: "auto: waits for nobody",
  plan: "plan: waits for your yes to the plan",
  manual: "manual: waits after the plan, at each question and before the pull request",
};

const order = Object.keys(modes);
export const modeChoices = order.map((mode): [string, string] => [mode, modes[mode]!]);

/** Shows the mode of an item, and changes it. The server decides again who may do that. */
export function ModeControl({ api, repository, number, version, mode, plan, roles, busy, onChanged }: { api: Api; repository: string; number: string; version: number; mode: string; plan?: boolean; roles: string[]; busy: boolean; onChanged: () => void }) {
  const [wanted, setWanted] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<ConnectError>();
  const chosen = wanted ?? mode;
  useHold(`mode ${number}`, chosen !== mode);
  const send = async () => {
    setSaving(true);
    setError(undefined);
    try {
      await api.release.changeMode({ repository, items: [{ number, version }], mode: chosen });
      setWanted(undefined);
      onChanged();
    } catch (e) {
      setError(ConnectError.from(e));
    } finally {
      setSaving(false);
    }
  };
  if (!mayChange(roles)) return <>{modes[mode] ?? mode}</>;
  const fewer = order.indexOf(chosen) < order.indexOf(mode);
  return (
    <>
      <select aria-label={`Mode of ${number}`} value={chosen} disabled={busy || saving} onChange={(e) => setWanted(e.target.value)}>
        {modeChoices.map(([key, shown]) => (
          <option key={key} value={key}>
            {shown}
          </option>
        ))}
      </select>
      {chosen !== mode && (
        <span className="confirm">
          <span className="note">
            It counts from the next point where tada could wait. The gates stay the same.
            {fewer && " tada stops for you less often."}
            {chosen === "auto" && (plan ? " The run waits for a yes to its plan: it goes on now, also if you have not read the plan." : " A run that waits for a yes to its plan goes on.")}
          </span>
          <span className="actions">
            <button type="button" disabled={busy || saving} onClick={() => void send()}>
              Change the mode to {chosen}
            </button>
            <button type="button" disabled={saving} onClick={() => setWanted(undefined)}>
              Leave it
            </button>
          </span>
        </span>
      )}
      {error && <Problem error={error} />}
    </>
  );
}
