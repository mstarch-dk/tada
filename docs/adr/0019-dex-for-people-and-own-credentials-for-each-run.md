# ADR-0019: Dex for people, and own credentials for each run

- **Status:** Accepted
- **Date:** 2026-12-19
- **Changed:** 2026-12-28, TASK-57
- **Deciders:** Martin Starch

## Context

tada needs to know who starts a run and who approves it ([T27](../threat-model.md#t27-stolen-account-or-malicious-insider)), and which run a request comes from ([T14](../threat-model.md#t14-one-run-reaches-another)). These are two questions: people log in through a browser, runs get credentials from tada.

There is one person today, with a GitHub account that is not an organisation, so GitHub has no teams that could become roles.

For people, three candidates were compared:

| | **Dex** | Forgejo 15 | Keycloak |
| --- | --- | --- | --- |
| **Operation** | One small service with its state in Postgres | Nothing new | One large service: [1250 MB of memory as a base](https://www.keycloak.org/high-availability/single-cluster/concepts-memory-and-cpu-sizing) |
| **Where accounts live** | Elsewhere, here GitHub, with its second factor | In Forgejo | In Keycloak, or elsewhere |
| **What an application gets at login** | A token that says who the person is | **All rights of the person in Forgejo, also as administrator** (tried) | A token with limited scopes |
| **If it fails** | Nobody can log in. Runs go on | Nobody can log in, and runs stop | Nobody can log in. Runs go on |

That one property rules Forgejo out: `api` faces the browser and would receive the owner's administrator rights over the place where [protected paths](0016-protected-paths-and-dogfooding-rules.md) are enforced.

## Decision

**People log in with GitHub through Dex, and tada itself decides what each may do. Each run gets short-lived tokens signed by `orchestrator-worker`, one per service, and its own Forgejo user. A login without a password exists only in development builds.**

```mermaid
flowchart LR
  P["Person"] -- "GitHub login" --> D["Dex"]
  D -- "who it is" --> A["api<br/>session, roles"]
  A -- "start, approve" --> O["orchestrator-worker<br/>signs run tokens"]
  O -- "run tokens,<br/>Forgejo token" --> S["Sandbox"]
  S -- "token for models" --> M["model-gateway"]
  S -- "token for tools" --> G["agentgateway"]
  S -- "Forgejo token" --> F["Forgejo"]
```

### People

1. **Dex knows no roles. tada's `role_bindings` decide,** and a person without one gets nothing. Without an organisation to check, Dex lets *every* GitHub account log in. A person is recognised by the issuer and the fixed id (`iss` and `sub`), never by name or e-mail, which can change owners.
2. **Four roles, and each includes the ones before it:**

   | Role | May |
   | --- | --- |
   | `viewer` | See work items, runs and results |
   | `operator` | Also write and release work, and start, steer, take over and stop runs |
   | `approver` | Also decide about changes |
   | `admin` | Also change people, roles, limits, models and repositories |

3. **Nobody approves a run that they steered or took over,** as soon as somebody else could. While there is one person, they may, and the approval is marked as an exception. So is that of a person who only started the run.
4. **A session ends 30 days after the login, or after 7 days without use.** It is enough for an approval too: people reach tada only through a VPN, and a login every hour cost more than it protected. So a stolen session can approve until it ends. Removing a role takes effect at the next request. A browser gets a cookie and not a token ([ADR-0035](0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md)). The command line `tada` gets a session token after a device login that `api` does with Dex, so Dex's secret and tokens stay on the server.
5. **The assistant of a person has a token of its own,** with fewer rights ([ADR-0050](0050-a-person-talks-to-tada-through-their-own-assistant.md)).
6. **The owner's GitHub account must have a second factor.** Dex cannot tell tada whether one was used, so this is a rule and not a check.
7. **When GitHub or Dex is down,** runs go on and nobody can log in. An administrator on the platform server can stop all runs with a command that needs no login. There is no second way to approve.
8. **The first administrator** is named by their GitHub id in the configuration of the deployment, and gets the role with each login while it names them.

[Give and take access](../admin/access.md) has the steps.

### Development login

With `auth: dev`, a person picks one of four fixed users, one per role, without a password. Three barriers keep it out of staging and production:

| Barrier | Effect |
| --- | --- |
| **Build tag `devauth`** | The code is not in the release binary at all |
| **Check at start** | `auth: dev` in a build without it is an unknown value, and `api` exits. A build with it exits unless the environment is `dev`. A missing value exits too |
| **Check of the release** | `make release-check` looks for the tag in the build information of the release image, and tests that the values for staging and production have `oidc` |

### Runs

**Signed tokens, for tada's own services and agentgateway:**

| | |
| --- | --- |
| **Issuer** | `orchestrator-worker`, the only service that starts runs. The key signs the tokens of runs and of planning work ([ADR-0052](0052-planning-asks-models-without-a-run-and-has-an-account-of-its-own.md)), and nothing else |
| **Form** | JWT, signed with RS256. Services get the public keys as a file, with two valid keys during a change |
| **One per service** | Own audience for `model-gateway`, tools and artifacts. None is accepted by another service or by `api` |
| **Content** | Run, step, repository and expiry; for models the allowed models, for tools the allowed tools ([ADR-0015](0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md)). Budget and data level are *not* in it: the gateway looks them up, because they can change |
| **Lifetime** | The time limit of the step plus 10 minutes, at most 2 hours. No renewal from inside the sandbox |
| **End** | Each service checks with each request that the run and the step are active, and keeps the answer for at most 10 seconds. If the state cannot be read, the request is refused |

The package mirror gets no token. The network decides which run reaches it ([ADR-0021](0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md)).

**Forgejo 15 does not know these tokens.** Its own token has no expiry and cannot delete itself, but blocking its user stops it at once. So:

1. **A new user for each run,** `run-<id>-<number>`, made with a random password that is used once, to make a token for one repository, and then forgotten.
2. The user becomes a collaborator of that repository and is named in the rule of the run's branch (ADR-0016). If tada takes no change from the agent, as with a planner, the user and its token can only read, and no rule names the user.
3. **At the end, also after a crash, the user first loses access to the repository and is then blocked.** Blocking alone does not end a push that is under way. A check every 15 seconds does this for every such user without an active run. This replaces the missing expiry.
4. Blocked users are kept as long as the run's data ([ADR-0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)), so that Forgejo still shows who pushed.
5. The administrator that makes them, `tada-run-admin`, is a user of its own, and its token has only the scopes for users, repositories and issues.

A run that waits for a person has no sandbox and no credentials. It gets new ones, with a new user, when it goes on.

**The sandbox never gets** a token of Dex, a session, the signing key or the credentials of `tada-bot`. Whatever it gets counts as known to the agent.

**Between services,** each identifies itself with its own credential and never with a person's or a run's. When `api` passes on a command, it also says who gave it.

## Consequences

- **One more outside dependency:** without GitHub nobody can log in. The product code lives there too, so promotion would wait in any case.
- **GitHub becomes the key to everything.** Whoever takes over the owner's account can approve in tada and merge on GitHub. A second person is the real remedy.
- **The key for run tokens is worth a lot:** with it, anybody can be any active run. It stays on the platform server, encrypted with SOPS.
- **`orchestrator-worker` holds an administrator token for Forgejo.** Its scopes let it change every user and rule there. A flaw there opens staging, but not GitHub.
- **Every request needs the state of its run, or of its planning work,** so the gateways stop working when the database does.
- **Somebody can start a device login and send another person the link.** If that person confirms it, the sender has their session. So the command line shows the code, the page asks for confirmation, and `api` is reachable only through the VPN. Only confirm a login that you started.

## Alternatives considered

- **Forgejo as the login:** no new service, but see above. Forgejo would also be both the guard of staging and the source of identity.
- **Keycloak:** everything that a larger team needs. Too much to operate for one person.
- **GitHub directly, without Dex:** one service less. But GitHub's login for users is OAuth without an identity token, so tada would contain code for GitHub and could not be tested locally in the same way. The second choice if Dex becomes a burden.
- **Dex as issuer of run tokens:** Dex can only exchange tokens from elsewhere, not make some with the tools and models of a run.
- **Opaque run tokens, looked up in the database:** end at once and need no key. But agentgateway checks signed tokens itself.
- **A fixed pool of Forgejo users:** a rule or token left over from one run would be valid for the next, and the history would not show which run pushed.

## Revisit trigger

- **Move to Keycloak** when one of these happens: more than 10 people, a customer who brings their own login, or roles that must be managed outside tada.
- **tada moves to Forgejo 16 or later.** It [accepts signed tokens of other issuers](https://forgejo.org/docs/v16.0/user/api/authorized-integrations/), so the token without an expiry could go.
- Dex has no release for 12 months, or a serious flaw stays open for more than two weeks.
- A second person gets access. Then the exception for approving one's own runs ends.
