import type { ReactNode } from "react";

/*
 * Text of an agent, a repository or an issue can attack its reader (threat T12).
 * It reaches a page only through the components here. They put it into the page
 * as text, never as HTML or Markdown, and show what a person would not see.
 */

// The same characters as revealed in cmd/tada/output.go.
const hidden =
  /[\u2800\p{Default_Ignorable_Code_Point}\p{Variation_Selector}]|(?! )\p{Zs}|[^\p{L}\p{M}\p{N}\p{P}\p{S}\p{Zs}\n\t]/gu;

const code = (character: string) => `<U+${character.codePointAt(0)!.toString(16).toUpperCase().padStart(4, "0")}>`;

/** The same as Text, where only a string can be, such as in a choice. */
export const plain = (text: string) => text.replace(hidden, code);

/** Shows characters that are invisible or change the order of others, such as U+202E. */
export function Text({ children }: { children: string }): ReactNode {
  const parts: ReactNode[] = [];
  let from = 0;
  for (const match of children.matchAll(hidden)) {
    parts.push(children.slice(from, match.index));
    parts.push(
      <mark key={match.index} className="hidden-character" title="A character that you would not see">
        {code(match[0])}
      </mark>,
    );
    from = match.index + match[0].length;
  }
  if (from === 0) return children;
  parts.push(children.slice(from));
  return <>{parts}</>;
}

/** A text of several lines, as it is. */
export function Block({ children }: { children: string }) {
  return (
    <pre className="block">
      <Text>{children}</Text>
    </pre>
  );
}

/** The three parts of the closing note of an agent. */
export function Note({ note }: { note: { done: string; decided: string; notChecked: string } }) {
  return (
    <>
      <h3>Done</h3>
      <Block>{note.done}</Block>
      <h3>Decided, and why</h3>
      <Block>{note.decided}</Block>
      <h3>Not checked, says the agent</h3>
      <Block>{note.notChecked}</Block>
    </>
  );
}

/** Links only to web addresses, and shows where a link goes. */
export function Source({ url }: { url: string }) {
  if (!/^https?:\/\//i.test(url)) return <Text>{url}</Text>;
  return (
    <a href={url} target="_blank" rel="noopener noreferrer">
      <Text>{url}</Text>
    </a>
  );
}
