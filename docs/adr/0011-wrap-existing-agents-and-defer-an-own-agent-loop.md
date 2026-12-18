# ADR-0011: Wrap existing agents and defer an own agent loop

- **Status:** Accepted
- **Date:** 2026-12-18 (recorded; decided on 2026-12-17)
- **Deciders:** Martin Starch

## Context

An executor is the part that does the actual work in a sandbox: it calls a model, runs commands and edits files in a loop. tada can write this loop itself, or run an existing agent.

Plan v3: [section 7, Execution, environments and sandboxing](../../plans/01-platform-plan-v3.md#7-execution-environments-and-sandboxing) and [section 4, Definition layer](../../plans/01-platform-plan-v3.md#4-definition-layer). The decision was made in two steps on 2026-12-17: first both kinds side by side, then, after the landscape review, existing agents first.

**One part has changed since.** The plan named the Claude Code CLI as the default. [ADR-0003](0003-run-agents-with-the-openhands-agent-server.md) replaced it with the OpenHands agent server, which is a server and not a CLI. This ADR records the general decision, which still holds.

## Decision

**tada runs existing agents behind its own executor interface. It does not write an agent loop in the MVP. Such a loop (`native`) may be added later behind the same interface.**

- Which agent comes first, and what the interface must guarantee, is in ADR-0003.
- Claude Code, Codex and Gemini CLI can follow as further executors. Their versions are pinned in the images, and each has a contract test.
- Every executor calls models through tada's model gateway only.

## Consequences

- The first real run comes earlier, and tada benefits when others improve their agents.
- tada depends on tools that change often. Each needs an adapter, and an update can break it.
- tada cannot fully control or see what happens inside the loop. Events from an agent are claims and not evidence, so control must come from the sandbox, the gateways and the gates.
- Terms of use matter for each agent. They are covered in [ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md).

## Alternatives considered

- **Only an own loop in Go:** full control over prompts, tools and recording. The landscape review called it the weakest bet: a very simple loop does about as well as complex ones, and the agents of the model makers improve every month.
- **Only wrapped CLIs, without an interface for anything else:** less to design, but binds tada to the way a CLI works. ADR-0003 shows that the interface was needed within a day.
- **Both from the start** (the owner's first choice, plan v1): twice the work before the first result. Given up in plan v2.

## Revisit trigger

- The trial run and the baseline show failures that come from the loop of the existing agents, and that tada cannot fix with prompts, tools or settings.
- The terms or licences of the wrapped agents no longer allow this use.
- An evaluation in phase 5 or later needs control over the loop that no existing agent offers.
