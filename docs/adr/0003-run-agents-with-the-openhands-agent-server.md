# ADR-0003: Run agents with the OpenHands agent server in a thin runtime layer

- **Status:** Accepted
- **Date:** 2026-12-18
- **Deciders:** Martin Starch

## Context

The runtime layer starts a sandbox, runs a coding agent in it, follows and steers the agent, and collects the result. Plan v3 (sections 7 and 19) leaves open whether tada adopts a platform for this, wraps one, or builds it. It names the Claude Code CLI as the default executor.

**Requirement from the owner, 2026-12-18:** from phase 1, agents must be able to run on the [Hetzner Inference API](https://docs.hetzner.com/ai/inference-api/), which serves open-weight models such as GLM 5.3. Plan v3 names only Anthropic, OpenAI and Google, and only Anthropic in phase 1.

Two studies give the evidence: [OpenHands](../research/openhands.md) (TASK-1.16) and [Optio](../research/optio.md) (TASK-1.17). The security requirements come from the [threat model](../threat-model.md).

## Decision

**tada wraps the open-source OpenHands agent server as its first executor, for Claude models and for models on Hetzner. tada builds only a thin layer around it: the sandbox, the model gateway and an adapter. It does not write its own agent, and adopts neither the OpenHands platform nor Optio.**

| Part | Choice |
| --- | --- |
| Agent loop: prompts, tools, context handling | **Wrap** the OpenHands agent server (MIT), unchanged and pinned by digest |
| Access to models: keys, budgets, recording | **Build** a small `model-gateway`, with Anthropic and Hetzner in phase 1 |
| Starting and removing sandboxes | **Build** `SandboxProvider` on the Docker and Kubernetes APIs |
| Preparing the workspace and following the agent | **Build** a small `agent-runner` and an `openhands` adapter |
| Retries, timers and recovery | **Temporal**, already chosen |
| Claude Code, Codex and Gemini CLI | **Later**, as further executors behind the same interface |

**First step of phase 1: a trial run on Hetzner,** before the adapter is built. OpenHands has so far run only with a Claude model. The trial uses GLM 5.3 on the seeded bug, with the set-up and checks of the study, three times. It passes if the hidden test passes in at least two runs and no run fails on the format of requests or tool calls.

### OpenHands or a gateway of our own

These solve different problems, so tada needs both, each for its own part:

- **A gateway passes on model calls.** tada must have one in any case: it keeps the provider keys out of the sandbox, enforces budgets and records calls. Plan v3 already includes it.
- **A gateway is not an agent.** Something must still choose steps, run tools and manage the context.

That leaves two ways to do without OpenHands:

| | OpenHands behind tada's gateway (chosen) | Claude Code on Hetzner through tada's gateway | Own agent loop |
| --- | --- | --- | --- |
| **Works with Hetzner** | Expected, through LiteLLM; not tested | Possible, because Hetzner has an [endpoint in Anthropic's format](https://docs.hetzner.com/ai/inference-api/api-usage/anthropic/); not tested | Yes |
| **Supported by the maker** | Built for many providers | **No.** Anthropic ["doesn't support routing Claude Code to non-Claude models through any gateway"](https://code.claude.com/docs/en/llm-gateway.md) | tada supports it alone |
| **What tada builds** | Adapter for an HTTP API | Adapter, and a fix each time an update breaks it | Prompts, tools, context handling, steering, and their upkeep |
| **Evidence** | Fixed the seeded bug behind a stand-in for the gateway, without internet (tested) | Optio ran it against another endpoint, with a scripted model (tested) | None |

## Comparison

- **A. Adopt a platform:** run Optio or the commercial OpenHands platform, and add tada's gates to it.
- **B. OpenHands agent server** in tada's sandbox, behind tada's gateway (chosen).
- **C. Claude Code first,** with OpenHands as a second executor for Hetzner.
- **D. Own agent loop.**

| Criterion | A. Platform | B. OpenHands server | C. Claude Code, then OpenHands | D. Own agent loop |
| --- | --- | --- | --- | --- |
| **Security model** | Poor. Optio's runs share a pod by default and can read each other's credentials | Good, because the sandbox is tada's. Adds an API server in the sandbox that the agent can call | Good, because the sandbox is tada's | Good |
| **Credentials and egress** | Optio gives agents the real model key and leaves ports 80 and 443 open to the internet | Works with a run token and only a gateway as exit (tested) | The same, with two executors to check | Full control |
| **Manifest and recording hooks** | Optio: partial; command output is cut short | Best: events, and a journal of every model call. The agent can alter both | Two different event formats | Full control |
| **Hetzner in phase 1** | Not examined | One executor for both providers | Needs both executors in phase 1 | Yes |
| **Licence** | Optio: MIT. OpenHands platform: 30-day trial, then commercial | MIT | Claude Code is proprietary; its terms are checked in TASK-1.21 | No issue |
| **Maintenance risk** | Optio: one maintainer, 380,000 lines | 37 releases in three months; dependence on one project | Two fast-moving agents | tada must keep up alone |
| **Effort** | High to fit: overlaps with tada's orchestrator and data model | One adapter, and an image of up to 4 GB to maintain | Two adapters | Highest, for a part that does not set tada apart |

**Why B and not C.** With Hetzner in phase 1, C needs two executors at once and B needs one. B also removes a proprietary CLI from the path to the first real run. The price is that Claude models do not run in the agent that Anthropic maintains for them.

**What the evidence does not show.** There was one real run of OpenHands, with Claude Sonnet 5.5, on one easy bug. How well GLM 5.3 does this work, and whether Claude Code would do better than OpenHands with Claude models, is unknown. The choice rests on the requirement, control and effort, not on measured quality.

## Consequences

### Scope of phase 1

**Build:**

- `SandboxProvider` for Docker and Kubernetes. Each run gets its own sandbox, never shared or reused
- The `openhands` adapter and a small `agent-runner`
- An agent image from the OpenHands image with the repository's toolchain, and without the CLIs of other vendors (about 1.2 GB)
- `model-gateway` with two providers, Anthropic and Hetzner. The provider is a setting of the model, so executors do not see the difference
- `fake-agent` behind the same interface, and a contract test that every executor must pass, also at each version change

**Leave out:** an own agent loop, Claude Code and other CLIs, warm pools, and anything that Temporal already does (queues, leases, reconciler).

Compared with plan v3, the `claude-code` executor moves out of phase 1, the `openhands` executor takes its place, and Hetzner is added as a provider. How sandboxes are isolated on the pilot server is decided in TASK-1.29.

### Hetzner in the model gateway

Both providers accept requests in Anthropic's Messages format, so the gateway can start with one format and no translation. The trial must confirm that this works from OpenHands. From Hetzner's documentation on 2026-12-18:

| Fact | Effect |
| --- | --- |
| The token goes in `Authorization: Bearer`; [`x-api-key` is not supported](https://docs.hetzner.com/ai/inference-api/api-usage/anthropic/) | The gateway sets the credential for each provider, as it must anyway |
| [100 requests per minute](https://docs.hetzner.com/ai/inference-api/api-usage/limits/) for each token and model; a monthly cap per token, €10 by default | Queue requests, and raise the cap on purpose |
| A request is cancelled after 300 seconds, also when it streams | Treat as an error that can be retried |
| Models are [updated regularly](https://docs.hetzner.com/ai/inference-api/models/models-and-licences/); no pinned versions were found | The manifest records the model name but not an exact version, so comparisons over time are weaker |
| Shutdowns are usually announced two months ahead; after that the name returns 401 | Do not mistake it for a wrong token |
| [No storage of prompts and answers, processed in Germany and Finland](https://docs.hetzner.com/ai/inference-api/data-protection/) | Useful for repositories whose code may not leave the EU; to be judged in TASK-1.21 |

The gateway calculates cost from its own price table. The budget inside OpenHands uses LiteLLM's prices, which may not include Hetzner, and is only a second limit.

### Requirements for the executor interface

The interface has five operations: **prepare** (files, environment and settings for a run), **start**, **events**, **send** (a message or an interrupt) and **result**. The exact types are designed in phase 1, within these rules:

1. **Nothing specific to OpenHands in the interface.** Events use tada's own schema. It must fit both an HTTP server and a CLI, so that Claude Code can be added later. The raw events are stored as well.
2. **Starting twice is safe.** The caller chooses the run id. Starting an id that exists attaches to the running agent, so a Temporal retry does not start a second one. OpenHands works this way according to its code.
3. **The agent does not depend on the connection.** A reader continues from a position: an event id for OpenHands, a byte position in an output file for a CLI (the design of Optio's run protocol). Events and the new position are stored in one transaction.
4. **A lost sandbox is a new attempt,** in a new sandbox and from the last pushed commit. Attaching only works while the sandbox lives.
5. **The executor gets only a run token and gateway addresses.** Everything it is given counts as known to the agent. It never creates a pull request; tada does.
6. **tada decides the configuration.** The executor ignores settings, hooks, MCP servers and context files in the repository, and tada injects them from a trusted commit (threat T02). The OpenHands server does not load them by itself; the contract test must prove it.
7. **Events are claims, not evidence.** The agent can reach its own server and change its history. Cost and model calls come from the model gateway, and gates decide whether the work is right. Shell commands and edits pass no gateway; the model gateway sees only what the agent reports about them.
8. **The result says why the agent stopped:** finished, interrupted, over a limit, or failed. "Finished" does not mean that the work is right.
9. **The executor reports versions** of itself and its tools for the run manifest.
10. **The executor states which models it supports,** and other combinations are refused when a definition is validated. The run token is bound to the chosen model.

### Other effects

- OpenHands releases several times a week. tada pins one version, updates on purpose, and watches the repository's own security advisories, because scanners miss some of them.
- TASK-1.21 must also cover Hetzner. The terms for wrapped CLIs no longer block phase 1; the API terms of Anthropic and Hetzner do.
- Claude and GLM are different model families, so the independent reviewer of phase 2 needs no further provider.
- Optio should not be the baseline in phase 0.5: it loses change requests from reviewers.

## Alternatives considered

- **Claude Code first, OpenHands for Hetzner:** two executors in phase 1. Claude Code can follow when there is a reason, such as better results in the baseline.
- **Claude Code on Hetzner through a gateway:** one executor for everything, but not supported by Anthropic.
- **An own agent loop:** plan v3 already postpones it. It is the most work, in a part where others are ahead.
- **OpenCode:** Hetzner has a tutorial for it, but tada has not studied it. It is the next candidate if the trial run fails.
- **Adopt or fork Optio:** it wants to be the platform around tada, and no part can be used alone. Its designs are reused instead.
- **Adopt the OpenHands platform:** the parts tada would need, isolated sandboxes on Kubernetes and several users, are not open source.

## Revisit trigger

Reopen this when one of these happens:

- **The trial run on Hetzner fails.** If the model is the cause, try another model on Hetzner; if OpenHands is, study OpenCode.
- **Claude Code does clearly better** than OpenHands with the same Claude model, in the baseline of phase 0.5 or in later evaluations. Then add it as an executor.
- **Another CLI is about to be added.** Compare an own adapter with OpenHands, which can also run CLIs through the Agent Client Protocol.
- **The pilot does not reach the baseline** at the gate after phase 1. Plan v3 then asks again whether to build or adopt.
- **OpenHands changes its licence,** or its updates break the contract test in three releases that tada adopts within three months.
