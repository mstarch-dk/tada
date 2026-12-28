# ADR-0008: Temporal as the workflow engine

- **Status:** Accepted
- **Date:** 2026-12-17
- **Changed:** 2026-12-28, TASK-34.2
- **Deciders:** Martin Starch

## Context

A run takes minutes to days. It waits for people, retries failed steps, and must survive a restart of every service without losing its place or doing a step twice. Something has to keep that state.

## Decision

**Temporal, self-hosted and with Postgres as its store, runs all pipelines. tada writes no queue, timer, lease or retry mechanism of its own.**

These rules come with it, because a workflow's history is limited in size:

1. Transcripts, diffs, logs and artifacts go to object storage. Workflows pass references to them.
2. Each agent step is a child workflow, or one long activity with heartbeats.
3. Long loops use continue-as-new.
4. Changes to workflow code are versioned, and replay tests against recorded histories must pass.
5. A run that waits for a person keeps no sandbox. The state of the wait is in Postgres, and the workflow sleeps until a signal ([ADR-0032](0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md)).
6. Activities can safely run twice.

## Consequences

- Approvals, timeouts, retries and recovery after a crash are solved, and tested by others.
- `make test` replays recorded histories, and the end-to-end tests run workflows against a real server.
- Workflow code must be deterministic. This is a rule that every developer must learn, and a careless change can break running workflows.
- Temporal is one more service to operate, with its own databases and upgrades.
- Temporal has no rights for single callers. So it refuses everybody without a client certificate, and only the orchestrator has one ([ADR-0049](0049-encrypt-between-servers-and-only-the-orchestrator-uses-temporal.md)).
- Pipelines are definitions that one workflow interprets. Changing this interpreter is the riskiest kind of change under rule 4.

## Alternatives considered

- **Argo Workflows:** natural on Kubernetes and good for batch jobs. Weaker for flows that wait long for a person, and it would not run in Docker Compose.
- **An own engine on Postgres:** a state machine and a queue, with full control and one service less. But much more to build and harden, in a part that does not set tada apart.

## Revisit trigger

- Limits on history or payload size are hit although the rules above are followed.
- Running Temporal takes more than about a day per month, or its upgrades repeatedly break running workflows.
- Temporal changes the licence of its server.
