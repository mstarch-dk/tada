import { Lexer, type Token, type Tokens } from "marked";
import { type ReactNode, useMemo, useState } from "react";
import { Block, hidden, Text } from "./text";

/*
 * Shows Markdown of an agent (threat T12). marked only splits the text into
 * tokens. The elements are made here, and each piece of text goes through Text.
 * HTML, images and all that this file does not know stay as they are written. An
 * address is never a link.
 */

const longest = 60_000; // characters
// The time of the parser grows with the marks for emphasis times the length. A
// hostile text could hold the page of an approver up for a minute. With this, a
// text needs about 0.1 s at most.
const most = 4_000_000;
const deepest = 12;

/** What a reader must not lose: words, numbers and characters that are invisible. */
const pieces = new RegExp(`[\\p{L}\\p{M}\\p{N}]+|${hidden.source}`, "gu");

function count(text: string) {
  const found = new Map<string, number>();
  for (const [piece] of text.matchAll(pieces)) found.set(piece, (found.get(piece) ?? 0) + 1);
  return found;
}

/** Whether text lacks something of source. A hidden link target or a dropped cell of a table would be such a thing. */
function lacks(text: string, source: string) {
  const there = count(text);
  return [...count(source)].some(([piece, times]) => (there.get(piece) ?? 0) < times);
}

/** The elements for a text, or undefined if it has to be shown as it is written. */
export function format(source: string): { elements: ReactNode; same: boolean } | undefined {
  if (source.length > longest || source.length * (source.match(/[*_]/g)?.length ?? 0) > most) return undefined;
  const said: string[] = [];
  const say = (text: string) => {
    said.push(text, " ");
    return <Text>{text}</Text>;
  };

  const all = (tokens: Token[], depth: number): ReactNode => {
    if (depth > deepest) throw new RangeError("the text is nested too deeply");
    return tokens.map((token, i) => <One key={i}>{one(token as Tokens.Generic, depth + 1)}</One>);
  };
  const cells = (row: Tokens.TableCell[], Cell: "td" | "th", depth: number) => row.map((cell, i) => <Cell key={i}>{all(cell.tokens, depth)}</Cell>);

  const one = (token: Tokens.Generic, depth: number): ReactNode => {
    const inner = () => all(token.tokens ?? [], depth);
    switch (token.type) {
      case "space":
        return null;
      case "br":
        return <br />;
      case "hr":
        return <hr />;
      case "paragraph":
        return <p>{inner()}</p>;
      case "heading": // no h1 to h6: the headings of the page are those of tada
        return <p className="heading">{inner()}</p>;
      case "strong":
        return <strong>{inner()}</strong>;
      case "em":
        return <em>{inner()}</em>;
      case "del":
        return <del>{inner()}</del>;
      case "blockquote":
        return <blockquote>{inner()}</blockquote>;
      case "codespan":
        return <code>{say(token.text)}</code>;
      case "code":
        return (
          <>
            {token.lang && <span className="under">{say(token.lang)}</span>}
            <pre>{say(token.text)}</pre>
          </>
        );
      case "list": {
        const items = (token as Tokens.List).items;
        if (!token.ordered) return <ul>{items.map((item, i) => <li key={i}>{all(item.tokens, depth)}</li>)}</ul>;
        return (
          <ol>
            {items.map((item, i) => {
              const number = /\d+/.exec(item.raw)![0];
              said.push(number, " ");
              return (
                <li key={i} value={Number(number)}>
                  {all(item.tokens, depth)}
                </li>
              );
            })}
          </ol>
        );
      }
      case "table": {
        const { header, rows } = token as Tokens.Table;
        return (
          <div className="scrolls">
            <table>
              {header.some((cell) => cell.text) && (
                <thead>
                  <tr>{cells(header, "th", depth)}</tr>
                </thead>
              )}
              <tbody>
                {rows.map((row, i) => (
                  <tr key={i}>{cells(row, "td", depth)}</tr>
                ))}
              </tbody>
            </table>
          </div>
        );
      }
      case "link": {
        const target = [token.href !== token.text && token.href, token.title && `"${token.title}"`].filter(Boolean).join(" ");
        return (
          <>
            {inner()}
            {target && <> ({say(target)})</>}
          </>
        );
      }
      case "text":
        return token.tokens ? inner() : say(token.text);
      case "escape":
        return say(token.text);
      default:
        return <span className="as-written">{say(token.raw)}</span>;
    }
  };

  try {
    const elements = all(new Lexer({ gfm: true, breaks: true }).lex(source), 0);
    const text = said.join("");
    if (lacks(text, source)) return undefined;
    const bare = (s: string) => s.replace(/\s/g, "");
    return { elements, same: bare(text) === bare(source) };
  } catch {
    return undefined;
  }
}

const One = ({ children }: { children: ReactNode }) => children;

/** A text of an agent with its Markdown. What the agent wrote is one click away. */
export function Formatted({ children }: { children: string }) {
  const [written, setWritten] = useState(false);
  const formatted = useMemo(() => format(children), [children]);
  if (!formatted) return <Block>{children}</Block>;
  return (
    <div className="formatted">
      {written ? <Block>{children}</Block> : formatted.elements}
      {!formatted.same && (
        <button type="button" className="written" onClick={() => setWritten(!written)}>
          {written ? "Show with its format" : "Show as written"}
        </button>
      )}
    </div>
  );
}

/** The three parts of the closing note of an agent. */
export function Note({ note }: { note: { done: string; decided: string; notChecked: string } }) {
  return (
    <>
      <h3>Done</h3>
      <Formatted>{note.done}</Formatted>
      <h3>Decided, and why</h3>
      <Formatted>{note.decided}</Formatted>
      <h3>Not checked, says the agent</h3>
      <Formatted>{note.notChecked}</Formatted>
    </>
  );
}
