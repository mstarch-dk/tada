import { Text } from "./text";

export interface DiffLine {
  kind: "added" | "removed" | "same" | "place" | "about";
  text: string;
}

export interface DiffFile {
  name: string;
  lines: DiffLine[];
}

/**
 * Splits the output of git diff into files and lines. It counts the lines of
 * each part, because a removed line such as "-- x" looks like the name of a
 * file. No line is left out: what it does not know, it shows as it is.
 */
export function parseDiff(diff: string): DiffFile[] {
  const files: DiffFile[] = [];
  let before = 0;
  let after = 0;
  const lines = diff.split("\n");
  if (lines.at(-1) === "") lines.pop();
  for (const text of lines) {
    const inside = before > 0 || after > 0;
    let kind: DiffLine["kind"] = "about";
    if (inside && text.startsWith("+")) {
      kind = "added";
      after--;
    } else if (inside && text.startsWith("-")) {
      kind = "removed";
      before--;
    } else if (inside && !text.startsWith("\\")) {
      kind = "same";
      before--;
      after--;
    } else if (!inside) {
      const place = /^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@/.exec(text);
      if (place) {
        kind = "place";
        before = Number(place[1] ?? 1);
        after = Number(place[2] ?? 1);
      } else if (text.startsWith("diff --git ") || files.length === 0) {
        files.push({ name: text.replace(/^diff --git /, ""), lines: [] });
      }
    }
    files.at(-1)?.lines.push({ kind, text });
  }
  return files;
}

const manyLines = 400;

/** The files that are open at first: all of a small difference, and none of a large one. */
export function openAtFirst(files: DiffFile[]): ReadonlySet<number> {
  const lines = files.reduce((sum, f) => sum + f.lines.filter((l) => l.kind === "added" || l.kind === "removed").length, 0);
  return new Set(lines > manyLines ? [] : files.keys());
}

/** "a/x b/x" is only x. Any other name, such as of a moved file, stays as git writes it. */
export function fileName(name: string): string {
  const half = (name.length - 1) / 2;
  const [before, after] = [name.slice(0, half), name.slice(half + 1)];
  return before.startsWith("a/") && after.startsWith("b/") && before.slice(2) === after.slice(2) ? after.slice(2) : name;
}

export function Diff({ files, opened, onOpened }: { files: DiffFile[]; opened: ReadonlySet<number>; onOpened: (opened: ReadonlySet<number>) => void }) {
  const toggle = (i: number, open: boolean) => {
    if (open === opened.has(i)) return;
    const now = new Set(opened);
    if (open) now.add(i);
    else now.delete(i);
    onOpened(now);
  };
  return (
    <>
      {files.length > 1 && (
        <div className="actions">
          {opened.size < files.length && <button onClick={() => onOpened(new Set(files.keys()))}>Open all files</button>}
          {opened.size > 0 && <button onClick={() => onOpened(new Set())}>Close all files</button>}
        </div>
      )}
      {files.map((file, i) => (
        <details key={i} className="diff" open={opened.has(i)} onToggle={(e) => toggle(i, e.currentTarget.open)}>
          <summary>
            <Text>{fileName(file.name)}</Text>
          </summary>
          <pre>
            {file.lines.map((line, n) => (
              <span key={n} className={line.kind}>
                <Text>{line.text}</Text>
                {"\n"}
              </span>
            ))}
          </pre>
        </details>
      ))}
    </>
  );
}
