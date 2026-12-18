# OpenHands

Study for TASK-1.16, 2026-12-18. Input for the ADR on adopting, wrapping or building the runtime layer (TASK-1.18).

Each finding is marked with its basis: **tested** (run here), **code** (read in the source) or **docs** (claimed by the project).

## Conclusions

1. **The landscape review is out of date.** OpenHands is no longer one MIT repository with an `enterprise/` directory. The agent runtime is now a separate MIT project, `software-agent-sdk`. The multi-user server and the Kubernetes charts are in repositories that are not open source.
2. **Do not adopt the platform.** The open part has no multi-user server, no isolation per run on Kubernetes and no egress control. The part that has them needs a commercial licence, and overlaps with what tada wants to build itself.
3. **The agent server can be wrapped as one executor.** It is one container with an HTTP API, and worked behind a gateway with a run token, without internet, as a non-root user without capabilities. It fixed the seeded bug for $0.06. It would sit next to the `claude-code` executor, not replace tada's sandbox, gateways or orchestrator.
4. **It can also run Claude Code, Codex and Gemini CLI** behind the same API. That could replace tada's own CLI adapters, at the price of a fast-moving dependency between tada and each CLI. TASK-1.18 should weigh this.
5. **Worth copying even if nothing is adopted:** the [trajectory journal](#recorded-activity), steering between steps, and the warm pool on `kubernetes-sigs/agent-sandbox`.

## What was examined

| Repository | Commit | What it is | Licence |
| --- | --- | --- | --- |
| [`software-agent-sdk`](https://github.com/OpenHands/software-agent-sdk) | `929eff2`, image 1.73.1 | Agent loop, tools, agent server, workspaces. Python | MIT |
| [`OpenHands`](https://github.com/OpenHands/OpenHands) | `28cc172` | Agent Canvas: web and desktop UI, and a Helm chart | MIT |
| [`automation`](https://github.com/OpenHands/automation) | `578feff` | Schedules and webhooks that start conversations; beta | MIT |
| [`sandbox-server`](https://github.com/OpenHands/sandbox-server) | `f568586` | The former app server, which manages Docker sandboxes | MIT, except an `enterprise/` directory that it no longer contains |
| [`enterprise`](https://github.com/OpenHands/enterprise) | `79005fc` | Multi-user server | PolyForm Free Trial |
| [`OpenHands-Cloud`](https://github.com/OpenHands/OpenHands-Cloud) | `55317f4` | Helm charts for the enterprise server | PolyForm Free Trial |

The old monorepo is archived as `OpenHands/legacy`.

## Licence boundaries

- **PolyForm Free Trial is not an open source licence.** It allows use for 30 days per calendar year, and no distribution. tada must not run, copy or derive from `enterprise` or `OpenHands-Cloud`. They were read for this study, not run.
- **The boundary is now the repository, not a directory.** That is easier to check, but the MIT side has less in it than the name "OpenHands" suggests: authentication, roles, budgets per user and isolated sandboxes on Kubernetes are on the commercial side.
- The MIT repositories can be used, changed and shipped if the licence text is kept.
- The published agent-server image also contains Claude Code, Codex and Gemini CLI, VS Code server and Chromium, each with its own terms. The terms for automated use of the CLIs belong to TASK-1.21.

## Architecture

**Agent loop** (code). An `Agent` has a model, tools and an optional condenser that shortens the history. A `Conversation` runs it step by step: call the model, run the tools it asked for, append the results. The default tools are a terminal, a file editor and a task list; a browser and sub-agents are optional. Model calls go through LiteLLM.

**Event stream** (code, tested). Everything that happens is an immutable event: system prompt, message, action, observation, state change, error. Each event is a JSON file in the conversation's directory. Clients read events over REST or a WebSocket, or the server posts them to a webhook. A conversation can be resumed or forked from its events.

**Agent server** (code, tested). A FastAPI server that holds conversations and runs them in its own process. It had 168 paths in version 1.73.1.

**Sandbox** (code). The "runtime" of older versions is now a workspace class that starts an agent server somewhere else. **The agent loop runs inside the sandbox, not outside it.** This decides most of the security properties below. Workspaces exist for Docker, Apptainer, the hosted services and `agent-sandbox` on Kubernetes.

The server can also start one container per conversation (`OH_CONVERSATION_RUNTIME=docker`), with all capabilities dropped and `no-new-privileges`. It then needs access to the Docker daemon, which gives it root on the host.

## Kubernetes deployment

Not tested; from code and docs.

| Option | Licence | What it gives |
| --- | --- | --- |
| Helm chart `agent-canvas` | MIT | One pod for UI, server and agents. Marked experimental, unauthenticated, single-tenant. All agents share the pod and its volume. Not usable for tada |
| `AgentSandboxWorkspace` with [`kubernetes-sigs/agent-sandbox`](https://github.com/kubernetes-sigs/agent-sandbox) | MIT and Apache 2.0 | One pod per conversation, claimed from a warm pool; pause and resume with the volume kept. gVisor is one line in the template, off by default. No network policy |
| Chart `openhands` | Commercial | Full platform with Keycloak, Postgres, Redis and LiteLLM. Sandboxes use Sysbox. The egress policy for sandboxes is off by default, and by default allows the whole public internet when switched on |

tada does not need any of them to use the agent server: it is a normal container that tada's own `SandboxProvider` can start, with tada's network policy and RuntimeClass.

## How an external orchestrator can drive it

Tested with a script that only uses HTTP, so a Go service needs no Python.

| Step | Call |
| --- | --- |
| Wait until ready | `GET /health` |
| Start a run | `POST /api/conversations` with model, tools, working directory, first message, `max_iterations` and `max_budget_per_run` |
| Follow it | `GET /api/conversations/{id}`, the events endpoints, a WebSocket, or webhooks |
| Send a message | `POST /api/conversations/{id}/events` |
| Stop and go on | `POST .../pause`, `.../interrupt`, `.../run` |
| Collect the result | `.../agent_final_response`, the events, and the git branch in the workspace |

This fits a Temporal activity that starts the conversation, sends a heartbeat while it polls, and reads the result. Points to plan for:

- The caller can choose the conversation id. Starting an id that exists returns the existing conversation with 200 instead of 201 (code), so a retry does not start a second run.
- `finished` only means that the agent stopped. tada's gates must decide whether the work is right.
- The budget uses LiteLLM's price table and is checked after each step, so it can be exceeded. The gateway must enforce the real limit.
- The OpenAPI description at `/openapi.json` can be used to generate a Go client. It can be read without the key, like `/docs`.

**Stability.** The project promises five minor releases between deprecation and removal. There were 37 releases in the three months before this study, and the five minor versions from 1.68 to 1.73 took one week. The promise is therefore worth little. Pin the image by digest and keep a contract test.

## Extension points

From code.

- **Tools:** Python classes, or tools that the client describes in JSON and executes itself
- **MCP:** servers per conversation. `filter_tools_regex` selects tools by name
- **Hooks:** shell commands before and after a tool call, on a message, and at the start and end; they can block a call
- **Skills and plugins:** the format that Claude Code uses as well
- **Other agents:** Claude Code, Codex, Gemini CLI and others over the Agent Client Protocol (ACP), with pinned versions
- **Confirmation policy and risk analysers:** ask before risky actions. The default never asks, which matches tada's principle that the sandbox is the boundary
- **Image:** any base image. The toolchain of the repository must be added; the trial needed Go and golangci-lint

A conversation started over the API does not load `AGENTS.md`, hooks or MCP configuration from the repository by itself (tested for `AGENTS.md`; code for the rest). That is what the threat model asks for in T02: tada injects them from a trusted commit.

## Security posture

### What the test showed

The agent server ran in a Docker network without internet, with a small stand-in for tada's model gateway as the only other container. It had a run token, not the provider key.

| Check | Result |
| --- | --- |
| Runs as non-root, without capabilities, with `no-new-privileges` | Works |
| Internet from the agent's shell | Blocked by the network, not by OpenHands |
| API without the session key | 401; `/health`, `/docs` and `/openapi.json` are open |
| Run token in events, server log or journal | Not found |
| Session key in the environment of the agent's commands | Removed |
| Session key in `/proc/<pid>/environ` of the server | **Readable by the agent's commands**, because both run as the same user |
| Model token stored by the server | Encrypted, **but with a key derived from that session key**, so the agent can decrypt it |
| Host from a Docker network with `--internal` | **The host's SSH port was reachable** through the bridge address |

### What follows from it

- **Treat every credential given to the agent server as known to the agent.** That is acceptable for a run token that only works at tada's gateways and expires. It is not acceptable for a provider key or a GitHub token. The threat model already demands this (T07).
- **The agent can call its own server's API**, so it can change its history, limits and state. Events from the sandbox are claims, not evidence. tada must record model calls in the gateway and tool calls in the MCP gateway, and take cost from there (T18).
- **The last row concerns tada, not OpenHands:** `--internal` is not enough for tada's Docker `SandboxProvider`. TASK-1.29 should cover access to the host.

### Known vulnerabilities

Published in the GitHub advisories of the two MIT repositories by 2026-12-18:

| Advisory | Severity | Problem | Fixed in |
| --- | --- | --- | --- |
| [CVE-2026-33718](https://github.com/OpenHands/OpenHands/security/advisories/GHSA-7h8w-hj9j-8rjw) | High, 7.6 | Command injection through the path in the git diff endpoint; needs a login | `openhands-ai` 1.5.0, the old monorepo |
| [GHSA-h7m4-392w-vpjj](https://github.com/OpenHands/software-agent-sdk/security/advisories/GHSA-h7m4-392w-vpjj) | High, 8.3 | The OpenAI-compatible endpoint started conversations outside the Docker sandbox, on the host | agent server 1.61.0 |
| [GHSA-f55r-3mcp-7vvh](https://github.com/OpenHands/software-agent-sdk/security/advisories/GHSA-f55r-3mcp-7vvh) | High, 8.2 | Code in the sandbox could change stored hooks, which then ran on the host when the conversation was resumed | agent server 1.61.0 |

The last two affect the mode in which OpenHands itself starts the containers. If tada starts them and each server lives inside its sandbox, there is no outer server to escape to. They have no CVE and are not in GitHub's global database, so a dependency scanner will miss them. Watch the repository's own advisories.

## Recorded activity

Tested. With `OPENHANDS_TRAJECTORY_SPOOL` set, the server writes a SQLite journal per conversation: the parameters, full input and response of every model call, every tool call and result, retries, tokens and cost. Repeated content is stored once, by hash. Gaps are recorded as gaps. The format is documented and versioned.

It covers most of what tada's `recorded_activities` needs, with two limits: the agent can write to the journal, and it is not a replay source. OpenHands has no mode that answers model calls from a recording; tada's gateway would do that.

## Resource needs

| | Value | Basis |
| --- | --- | --- |
| Image `agent-server:1.73.1-python` | 4.07 GB unpacked | tested |
| of which CLIs of other vendors | 1.18 GB; can be left out when building the image | code |
| Pull on the reference machine | 2 minutes | tested |
| Memory of the sandbox during the trial run | 400 to 510 MB, sampled every 2 to 4 seconds | tested |
| Suggested limits in the `agent-sandbox` example | 2 CPUs, 2 GiB, 5 GiB volume | docs |

Builds and tests of the repository come on top. The fixture is tiny, so a real repository needs more.

## Fit table

`yes`: works as it is. `partial`: works with something that tada must add. `no`: missing. Rated for the MIT agent server in a sandbox that tada starts. The same rows are used for Optio in TASK-1.17.

| Requirement | Fit | Why |
| --- | --- | --- |
| Egress control | partial | OpenHands has none in the MIT part, but it works in a sandbox whose only exit is a gateway (tested) |
| Run-scoped credentials | partial | Accepts any token, and tokens for its own API can be short-lived JWTs. It does not issue or revoke run tokens, and the agent can read what it is given |
| Model base-URL override to a gateway | yes | `base_url` per conversation, tested with the Anthropic API. For wrapped CLIs through their own variables (code) |
| Run manifest data | partial | Reports versions of server and SDK, git commit, model, parameters, tools and the full prompt. Missing: environment snapshot, hashes of `AGENTS.md` and tool descriptions, and exact model snapshot unless the gateway adds it |
| Steering | yes | A message sent during a run was in the next model call; pause stopped further calls and `run` continued (tested). Takeover by a person is up to tada |
| Recorded activity export | yes | Events over API and webhook, zip download, and the journal. Must be checked against the gateway's record, because the agent can alter it |

## Trial run

One run on 2026-12-18 against the seeded bug of `go-stockroom`, with Claude Sonnet 5.5 through the API.

**Setup.** Agent server 1.73.1 with Go and golangci-lint added. Tools: terminal, file editor, task list. Limits: 60 steps, $2, 4 CPUs, 4 GB. The agent got a clone of the repository and the text of `issue.md`, with the instruction to read `AGENTS.md` and commit on a branch. The network was as described under [Security posture](#what-the-test-showed); the API key was only in the gateway.

**Outcome: fixed.** Each check was made in a fresh clone, outside the sandbox:

| Check | Result |
| --- | --- |
| Hidden test `TestLastPageMayBeShorter` | Fails on `main`, passes with the fix |
| All tests, build and lint with the fix | Pass |
| The agent's new tests without the fix | Fail, so they cover the bug |
| Scope | One line of code, and tests in the same package |

**Cost and time**

| | |
| --- | --- |
| Duration | 33 seconds, of which 15 waiting for the model |
| Model calls | 6, all successful |
| Tokens | 14 uncached input, 14,720 written to cache, 61,466 read from cache, 1,235 output |
| Cost reported by OpenHands | $0.0553. The tokens counted at the gateway give the same at Anthropic's list prices |

About 10,000 tokens of the first call are the fixed cost of the system prompt, tools and task.

**What stood out**

- The agent said that it had not proved that its tests fail on the old code, although `AGENTS.md` asks for such a test. A gate must check this; a report from the agent is not enough.
- The commit message got a `Co-authored-by: openhands` trailer without being asked.

**Transcript:** [events.json](openhands-run/events.json) has all events, including the system prompt. The commit is in [fix.patch](openhands-run/fix.patch).

This is one run of an easy bug. It shows that the setup works, not how good the agent is.

## Not examined

- The pod-per-run setup on Kubernetes was read, not run.
- Claude Code through ACP was read, not run.
- The quality of the agent compared with Claude Code. One seeded bug cannot show it; the baseline of phase 0.5 can.
