import { useLoad, isLoggedOut, type Api } from "./api";
import { Assistants } from "./assistants";
import { BacklogPage } from "./backlog";
import { ItemPage } from "./item";
import { ChecksPage } from "./checks";
import { Limits } from "./limits";
import { ReviewPolicies } from "./review";
import { Backlogs, Runs } from "./lists";
import { NewItem, originOf } from "./newitem";
import { PlanPage } from "./planpage";
import { ReleasePage } from "./release";
import { RunPage } from "./run";
import { Scoreboard } from "./scoreboard";
import { SecretQuestion } from "./secrets";
import { Text } from "./text";
import { Waiting } from "./waiting";
import { Link, loginAddress, Problem, useAddress } from "./ui";

export function App({ api }: { api: Api }) {
  const address = useAddress();
  const caller = useLoad(() => api.session.getCaller({}), "caller");
  const person = caller.data?.person;

  if (isLoggedOut(caller.error)) {
    return (
      <main className="login">
        <h1>tada</h1>
        <p>Think, Architect, Develop, Assure</p>
        <a className="button primary" href={loginAddress()}>
          Log in
        </a>
      </main>
    );
  }
  if (caller.error) {
    return (
      <main className="login">
        <h1>tada</h1>
        <Problem error={caller.error} />
      </main>
    );
  }
  if (!person) return null;

  const url = new URL(address, window.location.origin);
  const run = /^\/runs\/([0-9a-f-]{36})$/.exec(url.pathname)?.[1];
  const backlog = /^\/backlog\/([\w.-]+\/[\w.-]+)(?:\/(new|release|reviews|checks|[A-Z][A-Z0-9]*-[0-9.]+)(\/plan)?)?$/.exec(url.pathname);
  const logout = async () => {
    await api.session.logout({});
    window.location.assign("/");
  };
  return (
    <>
      <header>
        <nav>
          <strong>tada</strong>
          <Link to="/" current={url.pathname === "/"}>
            Runs
          </Link>
          <Link to="/waiting" current={url.pathname === "/waiting"}>
            Waiting for me
          </Link>
          <Link to="/backlog" current={url.pathname === "/backlog"}>
            Backlog
          </Link>
          <Link to="/models" current={url.pathname === "/models"}>
            Models
          </Link>
          <Link to="/limits" current={url.pathname === "/limits"}>
            Limits
          </Link>
          <Link to="/assistants" current={url.pathname === "/assistants"}>
            Assistants
          </Link>
        </nav>
        <div className="who">
          <span>
            <Text>{person.login}</Text> ({person.roles.join(", ")})
          </span>
          <button onClick={() => void logout()}>Log out</button>
        </div>
      </header>
      <main>
        {run ? (
          <RunPage key={run} api={api} id={run} roles={person.roles} />
        ) : url.pathname === "/" ? (
          <Runs key={url.search} api={api} undecided={url.searchParams.has("undecided")} item={url.searchParams.get("item") ?? ""} />
        ) : url.pathname === "/waiting" ? (
          <Waiting api={api} roles={person.roles} />
        ) : url.pathname === "/backlog" ? (
          <Backlogs api={api} roles={person.roles} />
        ) : backlog?.[2] === "new" ? (
          <NewItem key={address} api={api} repository={backlog[1]!} origin={originOf(url.searchParams)} roles={person.roles} />
        ) : backlog?.[2] === "reviews" ? (
          <ReviewPolicies key={address} api={api} repository={backlog[1]!} roles={person.roles} />
        ) : backlog?.[2] === "checks" ? (
          <ChecksPage key={address} api={api} repository={backlog[1]!} />
        ) : backlog?.[2] === "release" ? (
          <ReleasePage key={address} api={api} repository={backlog[1]!} query={url.searchParams} roles={person.roles} />
        ) : backlog?.[3] && /-/.test(backlog[2]!) ? (
          <PlanPage key={url.pathname} api={api} repository={backlog[1]!} number={backlog[2]!} roles={person.roles} />
        ) : backlog?.[2] ? (
          <ItemPage key={url.pathname} api={api} repository={backlog[1]!} number={backlog[2]} person={person} />
        ) : backlog ? (
          <BacklogPage key={url.pathname} api={api} repository={backlog[1]!} query={url.searchParams} roles={person.roles} />
        ) : url.pathname === "/models" ? (
          <Scoreboard key={url.search} api={api} days={url.searchParams.get("days") === "30" ? 30 : 180} />
        ) : url.pathname === "/limits" ? (
          <Limits api={api} roles={person.roles} />
        ) : url.pathname === "/assistants" ? (
          <Assistants api={api} />
        ) : (
          <p>There is no such page.</p>
        )}
      </main>
      <SecretQuestion />
    </>
  );
}
