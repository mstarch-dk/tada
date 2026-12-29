import { timestampDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import type { ConnectError } from "@connectrpc/connect";
import { useEffect, useState, type MouseEvent, type ReactNode } from "react";
import { isLoggedOut } from "./api";
import { Text } from "./text";

/** The address of the page, and a way to another one without loading the app again. */
export function useAddress(): string {
  const here = () => window.location.pathname + window.location.search;
  const [address, setAddress] = useState(here);
  useEffect(() => {
    const changed = () => setAddress(here());
    window.addEventListener("popstate", changed);
    return () => window.removeEventListener("popstate", changed);
  }, []);
  return address;
}

/** state is for the page that opens, and stays with its entry in the history of the browser. */
export function go(to: string, state: unknown = null) {
  window.history.pushState(state, "", to);
  window.dispatchEvent(new PopStateEvent("popstate"));
  window.scrollTo?.(0, 0);
}

/** label is for those who cannot see what stands around the link, and has its text in it. */
export function Link({ to, children, current, button, label }: { to: string; children: ReactNode; current?: boolean; button?: boolean; label?: string }) {
  const follow = (e: MouseEvent) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    go(to);
  };
  return (
    <a href={to} onClick={follow} aria-current={current ? "page" : undefined} aria-label={label} className={button ? "button" : undefined}>
      {children}
    </a>
  );
}

/** The address of the backlog of a repository, or of something in it. The name can be any text. */
export const backlogAddress = (repository: string, rest = "") => `/backlog/${repository.split("/").map(encodeURIComponent).join("/")}${rest && `/${rest}`}`;

/** Whether it is the number of an item, and not any other text. */
export const isNumber = (number: string) => /^[A-Z][A-Z0-9]*-[0-9.]+$/.test(number);

/** An item with its number, and a link to its page if the number is one. */
export function ItemLink({ repository, number, title }: { repository: string; number: string; title?: string }) {
  const name = (
    <>
      <Text>{number}</Text>
      {title !== undefined && (
        <>
          {" "}
          <Text>{title}</Text>
        </>
      )}
    </>
  );
  return isNumber(number) ? <Link to={backlogAddress(repository, number)}>{name}</Link> : name;
}

/** Whether to show what changes the backlog. api decides it again for each write. */
export const mayChange = (roles: string[]) => roles.some((role) => ["operator", "approver", "admin"].includes(role));

// Good and bad are known. Everything else, such as an outcome that a new gate
// brings, asks for a look.
const good = new Set(["passed", "succeeded", "merged", "approved", "done", "finished"]);
const bad = new Set(["failed", "error", "rejected", "stopped"]);
const quiet = new Set(["queued", "draft", "closed", "replaced", "withdrawn", "declined", ""]);

export function Badge({ children }: { children: string }) {
  const tone = good.has(children) ? "good" : bad.has(children) ? "bad" : quiet.has(children) ? "quiet" : "notice";
  return (
    <span className={`badge ${tone}`}>
      <Text>{children.replaceAll("_", " ")}</Text>
    </span>
  );
}

export const euro = (microeuro: bigint) => `${(Number(microeuro) / 1e6).toFixed(4)} EUR`;

const clock = new Intl.DateTimeFormat("en-GB", { dateStyle: "medium", timeStyle: "short" });

export function Time({ at }: { at?: Timestamp }) {
  if (!at) return null;
  const date = timestampDate(at);
  return <time dateTime={date.toISOString()}>{clock.format(date)}</time>;
}

export function duration(from?: Timestamp, to?: Timestamp): string {
  if (!from || !to) return "";
  const seconds = Math.round((timestampDate(to).getTime() - timestampDate(from).getTime()) / 1000);
  if (seconds < 60) return `${seconds} s`;
  const minutes = Math.floor(seconds / 60);
  return minutes < 60 ? `${minutes} min ${seconds % 60} s` : `${Math.floor(minutes / 60)} h ${minutes % 60} min`;
}

export const loginAddress = () => `/auth/login?back=${encodeURIComponent(window.location.pathname + window.location.search)}`;

/** Says what went wrong, and offers the login when that helps. */
export function Problem({ error }: { error: ConnectError }) {
  return (
    <p className="problem" role="alert">
      <Text>{error.rawMessage}</Text>
      {isLoggedOut(error) && (
        <>
          {" "}
          <a href={loginAddress()}>Log in again</a>
        </>
      )}
    </p>
  );
}

export function Section({ title, note, id, children }: { title: string; note?: string; id?: string; children: ReactNode }) {
  return (
    <section id={id}>
      <h2>{title}</h2>
      {note && <p className="note">{note}</p>}
      {children}
    </section>
  );
}

/** A part that can be closed. result says what is in it while it is closed, so a closed part never hides that something is missing. */
export function Fold({ title, result, open = false, id, children }: { title: string; result: ReactNode; open?: boolean; id?: string; children: ReactNode }) {
  return (
    <details className="fold" id={id} open={open}>
      <summary>
        <h3>{title}</h3> <span className="result">{result}</span>
      </summary>
      {children}
    </details>
  );
}

/** Goes to a part of the page, and opens it. */
export function Jump({ to, children }: { to: string; children: ReactNode }) {
  const jump = () => {
    const part = document.getElementById(to);
    if (part instanceof HTMLDetailsElement) part.open = true;
    part?.scrollIntoView();
  };
  return (
    <button type="button" className="jump" onClick={jump}>
      {children}
    </button>
  );
}
