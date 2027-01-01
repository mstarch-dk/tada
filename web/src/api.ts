import { Code, ConnectError, createClient, type Client, type Transport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { useCallback, useEffect, useState } from "react";
import { SessionService } from "./gen/tada/v1/auth_pb";
import { AssistantService } from "./gen/tada/v1/assistant_pb";
import { BacklogService } from "./gen/tada/v1/backlog_pb";
import { ChangeService } from "./gen/tada/v1/change_pb";
import { ControlService } from "./gen/tada/v1/control_pb";
import { OverviewService } from "./gen/tada/v1/overview_pb";
import { PlanService } from "./gen/tada/v1/plan_pb";
import { PlanningService } from "./gen/tada/v1/planning_pb";
import { ReleaseService } from "./gen/tada/v1/release_pb";
import { RepositoryService } from "./gen/tada/v1/repository_pb";
import { RunService } from "./gen/tada/v1/run_pb";
import { ScoreboardService } from "./gen/tada/v1/scoreboard_pb";
import { asking } from "./secrets";

/** The services that the pages use. */
export interface Api {
  session: Client<typeof SessionService>;
  assistants: Client<typeof AssistantService>;
  overview: Client<typeof OverviewService>;
  runs: Client<typeof RunService>;
  repositories: Client<typeof RepositoryService>;
  changes: Client<typeof ChangeService>;
  backlog: Client<typeof BacklogService>;
  release: Client<typeof ReleaseService>;
  plans: Client<typeof PlanService>;
  planning: Client<typeof PlanningService>;
  scoreboard: Client<typeof ScoreboardService>;
  control: Client<typeof ControlService>;
}

/** The API is on the same site, so the browser sends the cookie of the session. */
export function connect(to: Transport = createConnectTransport({ baseUrl: window.location.origin })): Api {
  const transport = asking(to);
  return {
    session: createClient(SessionService, transport),
    assistants: createClient(AssistantService, transport),
    overview: createClient(OverviewService, transport),
    runs: createClient(RunService, transport),
    repositories: createClient(RepositoryService, transport),
    changes: createClient(ChangeService, transport),
    backlog: createClient(BacklogService, transport),
    release: createClient(ReleaseService, transport),
    plans: createClient(PlanService, transport),
    planning: createClient(PlanningService, transport),
    scoreboard: createClient(ScoreboardService, transport),
    control: createClient(ControlService, transport),
  };
}

export interface Loaded<T> {
  data?: T;
  error?: ConnectError;
  loading: boolean;
  reload: () => void;
  /** Shows data that was loaded in another way: only for useLive. */
  replace: (data: T) => void;
}

/**
 * Loads something when a page opens, and again only when a person asks for it.
 * What must show news by itself uses useLive in live.tsx, which protects what a
 * person reads, writes or decides.
 */
export function useLoad<T>(load: () => Promise<T>, key: string): Loaded<T> {
  const [round, setRound] = useState(0);
  const [state, setState] = useState<{ key: string; data?: T; error?: ConnectError; loading: boolean }>({ key, loading: true });
  useEffect(() => {
    let current = true;
    setState((before) => ({ key, data: before.key === key ? before.data : undefined, loading: true }));
    load().then(
      (data) => current && setState({ key, data, loading: false }),
      (error: unknown) => current && setState({ key, error: ConnectError.from(error), loading: false }),
    );
    return () => {
      current = false;
    };
    // load is a new function each time; key says what it loads.
  }, [key, round]);
  const reload = useCallback(() => {
    setRound((n) => n + 1);
    // At once, so that nobody can act on what is old in the moment before.
    setState((before) => ({ ...before, loading: true }));
  }, []);
  const replace = useCallback((data: T) => setState((before) => (before.key === key ? { key, data, loading: before.loading } : before)), [key]);
  return state.key === key ? { ...state, reload, replace } : { loading: true, reload, replace };
}

export const isLoggedOut = (error?: ConnectError) => error?.code === Code.Unauthenticated;
