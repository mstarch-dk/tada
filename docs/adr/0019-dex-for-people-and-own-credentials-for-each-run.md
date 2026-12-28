# ADR-0019: Dex for people, and own credentials for each run

- **Status:** Accepted
- **Date:** 2026-12-19
- **Changed:** 2026-12-28, TASK-31.7
- **Deciders:** Martin Starch

## Context

tada needs to know who starts a run and who approves it ([T27](../threat-model.md#t27-stolen-account-or-malicious-insider)), and which run a request comes from ([T14](../threat-model.md#t14-one-run-reaches-another)). These are two questions: people log in through a browser, runs get credentials from tada. [Plan v3, section 14](../../plans/01-platform-plan-v3.md#14-infrastructure-mvp-cut-list-and-growth-path) leaves "Dex or Forgejo OIDC" open for people. [ADR-0015](0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md) and [ADR-0016](0016-protected-paths-and-dogfooding-rules.md) leave the issuer of run tokens and the Forgejo users of runs to this decision.

There is one person today, with a GitHub account. `mstarch-dk` is a user account and not an organisation, so GitHub has no teams that could become roles.

### People: the three candidates

Checked on 2026-12-19. Forgejo was tried in a throwaway container; Dex and Keycloak are from their documentation.

| | **Dex 2.46** | Forgejo 15.0.14 | Keycloak 26.8 |
| --- | --- | --- | --- |
| **Operation** | One small service, configured by a file. Keeps its state in Postgres | Nothing new: it runs already | One large service: [1250 MB of memory as a base](https://www.keycloak.org/high-availability/single-cluster/concepts-memory-and-cpu-sizing), own database, frequent releases |
| **Where accounts live** | Elsewhere, here GitHub, with its second factor | In Forgejo, with its own password and second factor | In Keycloak, or elsewhere |
| **Groups and roles** | Passes on groups, for GitHub from organisations only. No roles of its own | Organisations and teams are in the token (tried) | Groups, roles and rules, with a UI |
| **What an application gets at login** | A token that says who the person is | **All rights of the person in Forgejo, also as administrator.** Scopes are [not implemented](https://forgejo.org/docs/v15.0/user/authentication/oauth2-provider/). Tried: a login with only `openid profile groups` gave a token that created a user | A token with limited scopes |
| **If it fails** | Nobody can log in. Runs go on | Nobody can log in, and runs stop | Nobody can log in. Runs go on |
| **Local development** | One container with fixed users | Already there | Slow start, one more large container |
| **Way to another provider** | Easy: tada knows only OIDC. Dex can also pass logins on to Keycloak | Moving accounts by hand | – |

Forgejo would be the cheapest choice, but that one property rules it out: `api` faces the browser and would receive the owner's administrator rights over the place where [protected paths](0016-protected-paths-and-dogfooding-rules.md) are enforced.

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

1. **Dex knows no roles. tada's `role_bindings` decide,** and a person without one gets nothing. This matters: without an organisation to check, Dex lets *every* GitHub account log in. A person is recognised by the issuer and the fixed id (`iss` and `sub`), never by name or e-mail, which can change owners.
2. **Roles:**

   | Role | May |
   | --- | --- |
   | `viewer` | See work items, runs and results |
   | `operator` | Also start, steer, take over and stop runs |
   | `approver` | Also approve promotions and answer gates that need a person |
   | `admin` | Also change people, roles, budgets and repositories |

   Only people can be `approver` or `admin`. Nobody approves a run that they steered or took over. While there is one person, they may, and the approval is marked as an exception.
3. **The browser gets a session cookie, not a token.** `api` is a confidential client with PKCE and keeps the session on the server. It ends after 12 hours or 1 hour without use. Removing a role takes effect at the next request. An approval needs a login that is less than 1 hour old.
4. **The `tada` command line** uses the device login of Dex, with the same roles and limits.
5. **The owner's GitHub account must have a second factor.** Dex cannot tell tada whether one was used, so this is a rule and not a check.
6. **When GitHub or Dex is down,** runs go on and nobody can log in. An administrator on the platform server can stop all runs with a command that needs no login. There is no second way to approve.
7. **The first administrator** is named by their GitHub id in the configuration of the deployment.

Dex and login belong to phase 1, with the first real run. The UI follows in phase 2.

*Note 2026-12-22: [ADR-0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md) adds a third kind of token, for the assistant of a person, such as Claude Code. It has no more rights than the person, and can never release work to tada, start a run or approve.*

*Note 2026-12-23, TASK-29.4 [MCP for assistants]: that token is built. The owner decided that it lives longer than a session, 30 days or 7 days without use, because a person renews it by hand. The limits of 12 hours and 1 hour stay for the sessions of people.*

*Note 2026-12-20, TASK-9: built in `internal/auth` and `cmd/tada`, for the command line. The session cookie and PKCE come with the UI. What differs from the text above, or makes it more exact:*

- *`api` does the device login with Dex for the command line, which gets only a session token. Dex's client secret and identity token stay on the server, and the command line needs to know only the address of `api`.*
- *Each role includes the ones before it.*
- *A person who is refused is recorded without a role, so that an administrator can give them one. Sessions belong to one issuer: after a change of `AUTH` or of the address of Dex, everybody logs in again.*
- *The first administrator gets the role with each login while the configuration names them. Removing the role only in tada does not last.*
- *Having **started** a run marks an approval as an exception, but does not prevent it. Having **steered** it or taken it over prevents it as soon as somebody else could approve.*
- *The limit of 1 hour counts from the login in tada. While the browser is still logged in at GitHub, a new login needs no password there.*
- *Somebody can start a login and send another person the link. If that person confirms it, the sender has their session. So the command line shows the code and the page asks for confirmation, and `api` is reachable only through the VPN. Only confirm a login that you started.*

*Note 2026-12-22, TASK-21.20 [UI v1]: the session cookie and PKCE for browsers are built. [ADR-0035](0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md) has the details.*

### Development login

`Auth` has two implementations: `oidc` and `dev`. With `dev`, a person picks one of four fixed users, one per role, without a password. Three barriers keep it out of staging and production:

| Barrier | Effect |
| --- | --- |
| **Build tag `devauth`** | The code is not in the release binary at all. Compose and kind build with the tag, releases without |
| **Check at start** | `auth: dev` in a build without it is an unknown value, and `api` exits. A build with it exits unless the environment is `dev`. There is no default: a missing value exits too |
| **Check of the release** | CI looks for the tag in the build information of the release image and fails when it is there *(2026-12-20: `make release-check`, by hand and in `make dev-e2e`, because nothing publishes images yet)*. `values-staging` and `values-prod` are tested to have `oidc` |

The `auth` profile of the local stack runs Dex with fixed users, so that the real login is tested without GitHub.

### Runs

**Signed tokens, for tada's own services and agentgateway:**

| | |
| --- | --- |
| **Issuer** | `orchestrator-worker`, the only service that starts runs. The key signs the tokens of runs and of planning work ([ADR-0050](0050-planning-asks-models-without-a-run-and-has-an-account-of-its-own.md)), and nothing else. It is neither Dex's key nor the one that signs definitions |
| **Form** | JWT, signed with RS256, which the study of agentgateway used. Services get the public keys as a file, with two valid keys during a change |
| **One per service** | Own audience for `model-gateway`, tools, artifacts and the package mirror. None is accepted by another service or by `api` |
| **Content** | Run id, repository and expiry; for models the allowed models, for tools the allowed tools (ADR-0015). Budget and data level are *not* in it: the gateway looks them up with the run id, because they can change |
| **Lifetime** | The time limit of the step, at most 2 hours. No renewal from inside the sandbox |
| **End** | Each service checks with each request that the run is active, and keeps the answer for at most 10 seconds. The expiry is the second barrier. If the state cannot be read, the request is refused |

*Note 2026-12-20, TASK-12.3: the token also names the step, because each model call is recorded for a step. It ends with the step as well as with the run. `internal/runtoken` has the format.*

**Forgejo, which does not know these tokens.** What we tried on 15.0.14:

- A token has no expiry. It can be limited to one repository: the other one answered 404.
- It can neither make another token nor delete itself.
- An administrator's *token* can create users, but not tokens for them (401). That needs a password.
- Blocking the user (`prohibit_login`) stops its token at once, for the API and for git.

So:

1. **A new user for each run,** `run-<id>`, made by `orchestrator-worker` with a random password. It uses the password once, to make a token for one repository with `write:repository`, and then forgets it. The administrator's own password is never stored in tada.
2. The user becomes a collaborator of that repository and is named in the rule of the run's branch (ADR-0016).
3. **At the end, also after a crash, the user is blocked and loses access to the repository.** A check every 5 minutes blocks every `run-` user without an active run. This replaces the missing expiry.
4. Blocked users are kept as long as the run's data ([ADR-0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)), so that Forgejo still shows who pushed. Then they are deleted.

A run that waits for a person has no sandbox. Its credentials end too, and it gets new ones when it goes on.

*Note 2026-12-20, TASK-10: built in `internal/runcreds`, and tried on 15.0.14 with `make credentials-test`. What differs from the text above, or was still to be shown:*

- *Blocking alone does **not** end a push that is under way: it arrived. Taking the access to the repository away first does, so the end of a run does that, then blocks.*
- *The check runs every 15 seconds ([ADR-0026](0026-limits-of-runs-from-the-baseline-and-three-stops.md)) in `orchestrator-worker`, and at its start. It finds the users in Forgejo itself. It also deletes a blocked user whose run is no longer in the database.*
- *The users are called `run-<id>-<number>`. After a wait, a run gets a new user and not the old one: without the password nobody can delete its token, which would work again after unblocking.*
- *Blocking works with the administrator's token. 100 users were made and blocked in a row without an error, about one per second.*
- *The administrator is a user of its own, `tada-run-admin`, and its token has only the scopes `write:admin` and `write:repository`. It is not in the rule `**`, so `tada-bot` makes the branch. The scopes still let it change every user and rule.* *Note 2026-12-21, TASK-18: it also gets `write:issue`, to delete the pull requests of deleted runs in staging ([ADR-0029](0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md)).*
- *The user of a run can open a pull request and fork its repository, because a collaborator can. It cannot merge, and tada must not take a pull request for its own because it exists.*

*Note 2026-12-20, TASK-2: the package mirror gets no run token. The network decides which run reaches it ([ADR-0021](0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md)).*

*Note 2026-12-22, TASK-21.6: the token for artifacts is built, with run, step and expiry in it. It opens only the inputs of its step ([ADR-0033](0033-a-step-gets-its-inputs-when-it-begins.md)). No service accepts it from a sandbox yet.*

**The sandbox never gets** a token of Dex, a session, the signing key or the credentials of `tada-bot`. Whatever it gets counts as known to the agent.

### Between services

Out of scope here and part of TASK-4. One rule is fixed now: a service identifies itself with its own credential and never with a person's or a run's. When `api` passes on a command, it also says who gave it, and `orchestrator-worker` writes both down.

## Consequences

- **One more service, and one more outside dependency:** without GitHub nobody can log in. The product code lives there too, so promotion would wait in any case.
- **GitHub becomes the key to everything.** Whoever takes over the owner's account can approve in tada and merge on GitHub. The separation of the two layers does not protect against that. A second person is the real remedy.
- **The key for run tokens is worth a lot:** with it, anybody can be any active run. It stays on the platform server, encrypted with SOPS.
- **`orchestrator-worker` holds an administrator token for Forgejo,** as ADR-0016 expected. A flaw there opens staging, but not GitHub.
- **Every request needs the state of its run, or of its planning work.** `model-gateway` and `mcp-gateway` read it from the database, so they stop working when the database does. agentgateway cannot check it, `mcp-gateway` does.
- **Still to be shown in phase 1:** login through the real Dex and GitHub, the creation of 100 users in a row, blocking with the administrator's token (tried only with the password), and that blocking also ends a push that is under way.
- Threats T14 and T27 get their tests from here: another audience, an expired token, an ended run, a blocked user, and a release build with `auth: dev`.
- **On acceptance:** notes in sections 1 and 14 of plan v3 and in ADR-0012 (condition for Keycloak); O6 and T14 in the threat model; Dex and the credentials in [services.md](../architecture/services.md) and [agent-run.md](../architecture/agent-run.md); tasks for phase 1.

## Alternatives considered

- **Forgejo as the login:** no new service, and groups included. Rejected because of the rights that it hands out, see above. Forgejo would also be both the guard of staging and the source of identity.
- **Keycloak:** everything that a larger team needs. Too much to operate for one person, as the plan says.
- **GitHub directly, without Dex:** one service less. But GitHub's login for users is OAuth without an identity token, so tada would contain code for GitHub and could not be tested locally in the same way. The second choice if Dex becomes a burden.
- **No login in phase 1, only an SSH tunnel to `api`:** quickest. Approvals would not say who gave them, and development login would run next to real credentials.
- **Dex as issuer of run tokens:** one issuer for everything. Dex is made for people who log in, and can only exchange tokens from elsewhere, not make tokens with tools and models of a run.
- **Signed run tokens for Forgejo too:** from version 16, [authorized integrations](https://forgejo.org/docs/v16.0/user/api/authorized-integrations/) accept JWTs of another issuer for the API and git. That would replace the password, the token without an expiry and the check every 5 minutes. tada pins version 15 for its long support, which does not have it. It also needs tada's public keys at an `https` address. The best next step when tada changes version.
- **Opaque run tokens, looked up in the database:** end at once and need no key. But agentgateway was tested with signed tokens and checks them itself.
- **A fixed pool of Forgejo users:** fewer users. But a rule or token left over from one run would be valid for the next, and the history would not show which run pushed.

## Revisit trigger

- **Move to Keycloak** (or another full provider) when one of these happens: more than 10 people, a customer who brings their own login, or roles that must be managed outside tada.
- Forgejo implements scopes for OAuth2. Then compare again whether Dex is still needed.
- **tada moves to Forgejo 16 or later,** at the latest with the next release with long support. It accepts signed tokens from other issuers (see the alternatives), so the token without an expiry could go. Whether the user per run is still needed depends on the branch rules of ADR-0016.
- Dex has no release for 12 months, or a serious flaw stays open for more than two weeks.
- A second person gets access. Then the exception for approving one's own runs ends.
