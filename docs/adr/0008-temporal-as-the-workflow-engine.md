# ADR-0008: Temporal as the workflow engine

- **Status:** Accepted
- **Date:** 2026-12-18 (recorded; decided on 2026-12-17)
- **Deciders:** Martin Starch

## Context

A run takes minutes to days. It waits for people, retries failed steps, and must survive a restart of every service without losing its place or doing a step twice. Something has to keep that state.

Plan v3: [section 12, Temporal design rules](../../plans/01-platform-plan-v3.md#12-temporal-design-rules) and [section 1, Architecture](../../plans/01-platform-plan-v3.md#1-architecture). This ADR records a decision from the planning session on 2026-12-17.

## Decision

**Temporal, self-hosted and with Postgres as its store, runs all pipelines. tada writes no queue, timer, lease or retry mechanism of its own.**

These rules come with it, because a workflow's history is limited in size:

1. Transcripts, diffs, logs and artifacts go to object storage. Workflows pass references to them.
2. Each agent step is a child workflow, or one long activity with heartbeats.
3. Long loops use continue-as-new.
4. Changes to workflow code are versioned, and replay tests against recorded histories must pass.
5. Waiting for a person is a signal or a timer with a timeout. No sandbox is kept while waiting.
6. Activities can safely run twice.

## Consequences

- Approvals, timeouts, retries and recovery after a crash are solved, and tested by others.
- The hello path already uses it: `make test` replays a recorded history, and the end-to-end tests run a workflow against a real server.
- Workflow code must be deterministic. This is a rule that every developer must learn, and a careless change can break running workflows.
- Temporal is one more service to operate, with its own databases and upgrades.
- Temporal accepts every caller today, so access to it must be closed before real use (threat T24, TASK-4). *Note 2026-12-20: it now refuses callers without a [client certificate](../runbooks/change-temporal-certificates.md).*
- Generic pipelines, defined in YAML, will be interpreted by one workflow. Changing this interpreter is the riskiest kind of change under rule 4.

## Alternatives considered

- **Argo Workflows:** natural on Kubernetes and good for batch jobs. Weaker for flows that wait long for a person, and it would not run in Docker Compose.
- **An own engine on Postgres:** a state machine and a queue, with full control and one service less. But much more to build and harden, in a part that does not set tada apart.

## Revisit trigger

- Limits on history or payload size are hit although the rules above are followed.
- Running Temporal takes more than about a day per month, or its upgrades repeatedly break running workflows.
- Temporal changes the licence of its server.
