import { useMemo } from "react";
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

export function Diff({ diff }: { diff: string }) {
  const files = useMemo(() => parseDiff(diff), [diff]);
  return (
    <>
      {files.map((file, i) => (
        <details key={i} className="diff" open>
          <summary>
            <Text>{file.name}</Text>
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
