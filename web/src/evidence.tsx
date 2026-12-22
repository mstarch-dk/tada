import { useState } from "react";
import { useLoad, type Api } from "./api";
import { Block, Text } from "./text";
import { Problem } from "./ui";

/** What a gate stored. The page does not know the fields, so a new gate needs no change here. */
function Value({ value }: { value: unknown }) {
  if (typeof value === "string") return value.includes("\n") ? <Block>{value}</Block> : <Text>{value}</Text>;
  if (Array.isArray(value)) {
    if (value.length === 0) return <span className="note">none</span>;
    return (
      <ol>
        {value.map((one, i) => (
          <li key={i}>
            <Value value={one} />
          </li>
        ))}
      </ol>
    );
  }
  if (typeof value === "object" && value !== null) {
    return (
      <dl>
        {Object.entries(value).map(([name, one]) => (
          <div key={name}>
            <dt>
              <Text>{name.replaceAll("_", " ")}</Text>
            </dt>
            <dd>
              <Value value={one} />
            </dd>
          </div>
        ))}
      </dl>
    );
  }
  return <>{String(value)}</>;
}

function Stored({ api, step, gate }: { api: Api; step: string; gate: string }) {
  const { data, error } = useLoad(() => api.overview.getGateEvidence({ stepId: step, gate }), `${step} ${gate}`);
  if (error) return <Problem error={error} />;
  if (!data) return <p className="note">Loading</p>;
  return (
    <div className="evidence">
      {data.cut && <p className="note">Long texts and lists are cut. All of it is in object storage.</p>}
      <Value value={JSON.parse(data.resultJson)} />
    </div>
  );
}

export function Evidence({ api, step, gate }: { api: Api; step: string; gate: string }) {
  const [open, setOpen] = useState(false);
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>Evidence</summary>
      {open && <Stored api={api} step={step} gate={gate} />}
    </details>
  );
}
