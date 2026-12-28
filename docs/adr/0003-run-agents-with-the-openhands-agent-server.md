# ADR-0003: Run agents with the OpenHands agent server in a thin runtime layer

- **Status:** Accepted
- **Date:** 2026-12-18
- **Changed:** 2026-12-28, TASK-34.2: with ADR-0011
- **Deciders:** Martin Starch

## Context

An executor does the actual work in a sandbox: it calls a model, runs commands and edits files in a loop. tada can write this loop itself, run an existing agent, or adopt a whole platform.

**Requirement from the owner:** agents must be able to run on the open-weight models of the Hetzner Inference API, and not only on those of Anthropic. So the choice may not bind tada to one model maker.

Two studies give the evidence: [OpenHands](../research/openhands.md) and [Optio](../research/optio.md).

## Decision

**tada runs existing agents behind its own executor interface, and writes no agent loop for now. One could be added later behind the same interface. The first executor is the open-source OpenHands agent server, for the models of all providers. tada builds only a thin layer around it: the sandbox, the model gateway and an adapter.**

| Part | Choice |
| --- | --- |
| Agent loop: prompts, tools, context handling | **Wrap** the OpenHands agent server (MIT), unchanged and pinned by digest |
| Access to models: keys, budgets, recording | **Build** `model-gateway` ([ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md)) |
| Starting and removing sandboxes | **Build** `SandboxProvider` for Docker and Kubernetes ([ADR-0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md)) |
| Preparing the workspace and following the agent | **Build** a small `agent-runner` and an adapter |
| Retries, timers and recovery | **Temporal** |
| Claude Code, Codex and other command lines | **Later,** if there is a reason |

**An agent always speaks Anthropic's Messages format with `model-gateway`.** The gateway translates for a provider that needs another one, such as Mistral, so an executor does not see the difference.

### What every executor must keep

1. **Nothing specific to one agent is in the interface.** Events use tada's own schema, and the raw ones are stored as well.
2. **Starting twice is safe.** The caller chooses the id, and starting one that exists attaches to the running agent.
3. **The agent does not depend on the connection.** A reader continues from a position.
4. **A lost sandbox is a new attempt,** in a new sandbox.
5. **The executor gets only run tokens and gateway addresses.** Everything it is given counts as known to the agent.
6. **tada decides the configuration.** Settings, hooks, MCP servers and context files in the repository are ignored, and tada adds them from a trusted commit (T02).
7. **Events are claims, not evidence.** The agent can reach its own server and change its history. Cost comes from the gateway, and gates decide whether the work is right.
8. **The result says why the agent stopped,** and "finished" does not mean that the work is right.

A contract test proves this for each executor, also for the scripted `fake-agent`, and at each new version.

### Why OpenHands

| | **OpenHands server** | Claude Code first | Own loop | A platform (Optio, commercial OpenHands) |
| --- | --- | --- | --- | --- |
| **Other models than Claude** | Built for many providers | [Not supported by Anthropic](https://code.claude.com/docs/en/llm-gateway.md) | Yes | Not examined |
| **Sandbox and credentials** | tada's own. Works with a run token and only a gateway as exit | The same | tada's own | Optio gives agents the real key, and runs share a pod |
| **Recording** | Events and a journal of each call | Its own format | Full control | Command output is cut short |
| **Licence** | MIT | Proprietary | No issue | Optio MIT, OpenHands platform commercial |
| **Effort** | One adapter | Adapter, and a second executor for other models | The most, for a part that does not set tada apart | High: overlaps with tada's own orchestrator |

**Shown by trials:** on 2026-12-19 it fixed the seeded bug with GLM 5.3 on Hetzner and with Mistral 5 Flash, and the [baseline](../research/baseline.md) ran on it. **Not known:** whether Claude Code does better with a Claude model.

## Consequences

- tada benefits when others improve their agents, and depends on a tool that is released several times a week. It pins one version, updates on purpose, and watches the security advisories of the project.
- **tada cannot fully control or see what happens inside the loop.** So control comes from the sandbox, the gateways and the gates.
- Claude models do not run in the agent that Anthropic maintains for them.
- The budget inside OpenHands is only a second limit, because it does not know the prices of every provider.

## Alternatives considered

- **Claude Code first, OpenHands for other models:** two executors from the start, and a proprietary tool on the path of every run.
- **An own agent loop in Go:** full control over prompts and tools. A very simple loop does about as well as complex ones, and others improve theirs every month.
- **Only wrapped command lines, without an interface:** less to design, but binds tada to the way one tool works.
- **OpenCode:** not studied. The next candidate if OpenHands has to go.
- **Adopt or fork Optio:** it wants to be the platform around tada, has one maintainer, and no part can be used alone.
- **Adopt the OpenHands platform:** isolated sandboxes on Kubernetes and several users are not open source.

## Revisit trigger

- **Claude Code does clearly better** than OpenHands with the same Claude model. Then add it as an executor.
- **Another command line is about to be added.** Compare an own adapter with OpenHands, which can also run some of them through the Agent Client Protocol.
- **Failures come from the loop,** and prompts, tools or settings cannot repair them.
- **OpenHands changes its licence,** or its updates break the contract test in three releases within three months.
