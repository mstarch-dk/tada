import { ConnectError, type CallOptions } from "@connectrpc/connect";
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { isLoggedOut, useLoad, type Loaded } from "./api";

/** How often a page looks for something new. With the time for an answer, it is less than a minute. */
export const every = 30_000;
const patience = 20_000;

/** api does not count such a request as use of the session (internal/auth/sessions.go). */
export const byItself = "Tada-Unattended";

/** What a person writes or decides on now, by a name that the page knows. */
type Holds = Map<object, string>;
const Held = createContext<Holds | undefined>(undefined);

/**
 * A form says with this that a person writes or decides something in it, so the
 * page does not take it away. On a page that is not live it does nothing.
 */
export function useHold(about: string, holds: boolean) {
  const all = useContext(Held);
  useEffect(() => {
    if (!all || !holds) return;
    const me = {};
    all.set(me, about);
    return () => void all.delete(me);
  }, [all, about, holds]);
}

/** Around everything on a live page that can use useHold. */
export const Live = ({ holds, children }: { holds: Holds; children: ReactNode }) => <Held value={holds}>{children}</Held>;

/** Whether two answers of api say the same. */
export const same = (a: unknown, b: unknown) => textOf(a) === textOf(b);
const textOf = (value: unknown) => JSON.stringify(value, (_, one: unknown) => (typeof one === "bigint" ? `${one}n` : one));

export interface Rules<T> {
  /** Whether anything can still change. If not, the page asks for nothing. */
  goesOn: (newest: T) => boolean;
  /** Whether the page may show next in place of shown at once. If not, it says that there is news, and the person decides when to see it. */
  mayReplace: (shown: T, next: T, held: string[]) => boolean;
}

/**
 * Loads like useLoad, and then looks by itself for something new while the tab
 * is visible. That never switches a button off, and never brings an answer that
 * is older than what the person did or loaded.
 */
export function useLive<T>(load: (options?: CallOptions) => Promise<T>, key: string, rules: Rules<T>): Omit<Loaded<T>, "replace"> & { news?: T; holds: Holds } {
  const { replace, ...loaded } = useLoad(() => load(), key);
  const { data, loading } = loaded;
  const [holds] = useState<Holds>(() => new Map());
  const [news, setNews] = useState<T>();
  const [failed, setFailed] = useState<ConnectError>();
  const now = useRef({ load, rules, data });
  now.current = { load, rules, data };
  useEffect(() => {
    setNews(undefined);
    setFailed(undefined);
  }, [data]);

  const newest = news ?? data;
  const looks = newest !== undefined && !loading && !isLoggedOut(failed) && rules.goesOn(newest);
  useEffect(() => {
    if (!looks) return;
    let current = true;
    let asking = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const look = async () => {
      clearTimeout(timer);
      if (asking || document.hidden) return;
      asking = true;
      try {
        const next = await now.current.load({ headers: { [byItself]: "1" }, timeoutMs: patience });
        const shown = now.current.data;
        if (!current || shown === undefined) return;
        setFailed(undefined);
        if (same(shown, next)) setNews(undefined);
        else if (now.current.rules.mayReplace(shown, next, [...holds.values()])) replace(next);
        else setNews(next);
      } catch (e) {
        // What the page shows stays, but nobody should believe that it is new.
        if (current) setFailed(ConnectError.from(e));
      } finally {
        asking = false;
        if (current) wait();
      }
    };
    const wait = () => {
      clearTimeout(timer);
      timer = setTimeout(() => void look(), every);
    };
    // Whoever comes back to the tab sees at once what happened.
    const turned = () => (document.hidden ? clearTimeout(timer) : void look());
    document.addEventListener("visibilitychange", turned);
    wait();
    return () => {
      current = false;
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", turned);
    };
  }, [looks, key, holds, replace]);
  return { ...loaded, error: loaded.error ?? failed, news, holds };
}

/** Says that the page shows something older on purpose. */
export function News({ children, busy, onShow }: { children: ReactNode; busy: boolean; onShow: () => void }) {
  return (
    <div className="warning news" role="status">
      <p>{children}</p>
      <button onClick={onShow} disabled={busy}>
        Show what is new
      </button>
    </div>
  );
}
