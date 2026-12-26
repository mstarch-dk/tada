import { useMemo, useState } from "react";
import type { BacklogItem } from "./gen/tada/v1/backlog_pb";
import { bandsOf, draw, groupOf, groups, isOpen, personReasons, type Band, type Known } from "./plan";
import { newItemAddress } from "./newitem";
import { plain, Text } from "./text";
import { Badge, ItemLink, backlogAddress, isNumber, Link } from "./ui";

// In the units of the drawing, which are pixels. The style sheet has the rest.
const width = 184;
const height = 92;
const gap = { x: 32, y: 14 };
const perRow = 5;

/** A drawing for each epic: its open items, and arrows from what has to be done first. */
export function BacklogMap({ repository, items, known, finished, canChange }: { repository: string; items: BacklogItem[]; known: Known; finished: boolean; canChange: boolean }) {
  const [near, setNear] = useState<string>();
  const bands = useMemo(() => bandsOf(items, known), [items, known]);
  // What the pointed item waits for, and what waits for it.
  const related = useMemo(() => {
    const item = near === undefined ? undefined : known.items.get(near);
    if (!item) return undefined;
    const waiting = items.filter((other) => other.openBlockers.includes(item.number) || other.finishedBlockers.includes(item.number));
    return new Set([item.number, ...item.openBlockers, ...item.finishedBlockers, ...waiting.map((other) => other.number)]);
  }, [near, items, known]);
  const shown = bands.filter((band) => finished || !band.epic || isOpen(band.epic) || band.items.some(isOpen));
  const hidden = bands.length - shown.length;
  return (
    <>
      {shown.map((band) => (
        <BandOfItems key={band.epic?.number ?? ""} repository={repository} band={band} known={known} finished={finished} canChange={canChange} related={related} onNear={setNear} />
      ))}
      {hidden > 0 && <p className="note">{hidden === 1 ? "One finished epic is" : `${hidden} finished epics are`} not shown.</p>}
    </>
  );
}

interface BandProps {
  repository: string;
  band: Band;
  known: Known;
  finished: boolean;
  canChange: boolean;
  related?: Set<string>;
  onNear: (number?: string) => void;
}

function BandOfItems({ repository, band, known, finished, canChange, related, onNear }: BandProps) {
  const { epic } = band;
  const drawing = useMemo(() => draw(band.items.filter((item) => finished || isOpen(item)), perRow), [band, finished]);
  const place = ({ column, row }: { column: number; row: number }) => ({ x: column * (width + gap.x), y: row * (height + gap.y) });
  const reasons = epic ? personReasons(epic, known) : [];
  return (
    <section className={band.depth > 0 ? "band inner" : "band"}>
      <div className="band-title">
        <h2>{epic ? <ItemLink repository={repository} number={epic.number} title={epic.title} /> : "Items without an epic"}</h2>
        {band.depth > 0 && (
          <span className="note">
            in <ItemLink repository={repository} number={epic!.parent} />
          </span>
        )}
        {epic && !isOpen(epic) && <Badge>{epic.state}</Badge>}
        <span className="progress">
          <progress max={Math.max(band.total, 1)} value={band.done} /> {band.done} of {band.total} done
        </span>
        {epic && canChange && isNumber(epic.number) && (
          <Link to={newItemAddress(repository, "parent", epic.number)} button label={`Add sub-task to ${plain(epic.number)}`}>
            Add sub-task
          </Link>
        )}
      </div>
      {epic && <Waiting repository={repository} item={epic} known={known} />}
      {reasons.length > 0 && (
        <p className="note">
          Waits for a person: <Text>{reasons.join(", ")}</Text>
        </p>
      )}
      {drawing.places.length > 0 && (
        <div className="drawing">
          <svg className="map" width={drawing.columns * (width + gap.x) - gap.x + 4} height={drawing.rows * (height + gap.y) - gap.y + 4} viewBox={`-2 -2 ${drawing.columns * (width + gap.x) - gap.x + 4} ${drawing.rows * (height + gap.y) - gap.y + 4}`}>
            {drawing.links.map(({ from, to }) => {
              const a = place(from);
              const b = place(to);
              const [x1, y1, x2, y2] = [a.x + width, a.y + height / 2, b.x - 6, b.y + height / 2];
              const both = related?.has(from.item.number) && related.has(to.item.number);
              return (
                <g key={`${from.item.number} ${to.item.number}`} className={`arrow ${from.item.state === "done" ? "met" : "open"} ${both ? "near" : ""}`}>
                  <path d={`M${x1} ${y1}C${x1 + gap.x / 2} ${y1} ${x2 - gap.x / 2} ${y2} ${x2} ${y2}`} />
                  <path className="head" d={`M${x2 + 5} ${y2}l-7 -4v8z`} />
                </g>
              );
            })}
            {drawing.places.map((at) => (
              <foreignObject key={at.item.number} {...place(at)} width={width} height={height}>
                <Card repository={repository} item={at.item} known={known} faded={related !== undefined && !related.has(at.item.number)} onNear={onNear} />
              </foreignObject>
            ))}
          </svg>
        </div>
      )}
      {drawing.places.length === 0 && band.items.length > 0 && <p className="note">All of its items are closed.</p>}
    </section>
  );
}

function Card({ repository, item, known, faded, onNear }: { repository: string; item: BacklogItem; known: Known; faded: boolean; onNear: (number?: string) => void }) {
  const group = groupOf(item, known);
  const reasons = personReasons(item, known);
  return (
    <div className={`card ${group} ${faded ? "faded" : ""}`} onMouseEnter={() => onNear(item.number)} onMouseLeave={() => onNear(undefined)} onFocus={() => onNear(item.number)} onBlur={() => onNear(undefined)}>
      <div className="card-top">
        <strong>
          <Text>{item.number}</Text>
        </strong>
        <span>{groups[group]}</span>
      </div>
      <Link to={backlogAddress(repository, item.number)}>
        <Text>{item.title}</Text>
      </Link>
      <div className="card-why">
        {group === "person" ? <Text>{reasons.join(", ")}</Text> : item.blocked && isOpen(item) ? <Blockers item={item} /> : item.takenBy ? <Text>{item.takenBy}</Text> : item.released ? "released to tada" : null}
      </div>
    </div>
  );
}

const Blockers = ({ item }: { item: BacklogItem }) => <Text>{`waits for ${[...item.openBlockers, ...item.openRequests.map((number) => `request ${number}`)].join(", ")}`}</Text>;

/** By what an item is blocked, with titles. */
export function Waiting({ repository, item, known }: { repository: string; item: BacklogItem; known: Known }) {
  if (!item.blocked) return null;
  return (
    <p className="note">
      Waits for{" "}
      {item.openBlockers.map((number, i) => (
        <span key={number}>
          {i > 0 && ", "}
          <ItemLink repository={repository} number={number} title={known.items.get(number)?.title} />
        </span>
      ))}
      {item.openRequests.map((number, i) => (
        <span key={number}>
          {(i > 0 || item.openBlockers.length > 0) && ", "}
          request {number}
        </span>
      ))}
    </p>
  );
}
