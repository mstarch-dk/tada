---
id: TASK-12.13
title: Command line for the pilot
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-21T22:52:38Z'
field_updated_at:
  content: '2026-12-21T22:52:38.880Z'
  status: '2026-12-21T22:52:38.880Z'
labels:
  - phase-1
  - cli
milestone: m-1
dependencies:
  - TASK-12.10
  - TASK-9
references:
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-12
priority: medium
type: feature
ordinal: 54000
workflow_history:
  - at: '2026-12-21T22:29:43Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-21T22:52:38Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
There is no UI before phase 2, so the command line is the only way to use the pilot. The owner must be able to follow a run and to stop it without reading logs on a server. Commands follow the flow and grow with it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Create a work item, start a run, follow it live, send a message, interrupt, stop, approve and reject all work against compose
- [x] #2 A finished or failed run shows why it ended, what it cost, and where its patch, transcript and gate results are
- [x] #3 Text from agents and repositories cannot send control characters to the terminal
- [x] #4 A command without the needed role is refused with a clear message
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. API (RunService): SendMessage and Interrupt for the agent that works in a run (role operator, action steer a run); a message is stored in a new table run_messages and counts as steering (event run.steered); an interrupt sets interrupt_requested_at, as the worker already reads it, and writes run.interrupted. GetPatch returns the last patch of the run (role viewer). GetRun also returns the gate results, the progress of the agent (events, cost), the patch, the number of transcript events and the messages that did not reach the agent.
2. Worker (internal/agentrun): the loop that follows an agent gives it the stored messages in order and marks them delivered. Runner.Message, which needed the sandbox and was not reachable from api, goes away.
3. Migration 00012_run_messages.sql, queries, sqlc; rules in internal/auth/check.go for the new RPCs.
4. CLI (cmd/tada): tada item (create a work item), tada start (start a run on it), tada follow, tada show (why it ended, cost, where patch, transcript and gates are), tada message, tada interrupt, tada patch. tada run stays as item + start + follow. follow ends with the same summary as show.
5. Every line that the CLI writes, to stdout and stderr, goes through one writer that shows control characters, C1 and invalid UTF-8 as <U+...>, on top of revealed for agent text. Unit tests for the writer and for the summary.
6. A refusal for a missing role names the role, the roles that the caller has, and how to get one.
7. e2e test against compose (dev/e2e): item, start, follow, message delivered, interrupt ends the run with the patch kept, show; viewer refused for message and interrupt.
8. docs/architecture (agent-run.md, schema, services if needed), dev/affected rules for new files, make check, PR.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built as planned, except: no tada patch command. api's object-storage user may read only artifacts/changes, so a failed run shows the key of its patch and the command on the server (orchestrator-worker patch). Reading patches from the CLI would widen the rights of api in MinIO and on the pilot; a decision for later.
Interrupt counts as stopping (role operator, event run.interrupted), not as steering; a message counts as steering (run.steered), so its sender may not approve while somebody else could.
The agent contract test (dev/agentrun) now leaves the message in run_messages, as api does. dev/fakes/agent/listens.json waits for a message, for the e2e test TestSteerAgent, which is skipped on kind (no fake agents there).
Migration 00012_run_messages.sql: if another branch also adds 00012, the second one to merge must renumber.

Merged in PR #63.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The tada command can now be used for the whole pilot: item, start, follow, show, message and interrupt are new; run, stop, approve and reject already existed. api stores messages in run_messages and interrupt requests in agent_runs, and the worker gives them to the agent. A message counts as steering. GetRun shows the cost, the agent and the gates of each step. All output goes through one writer that cannot control the terminal, and a refusal names the role that is missing. Evidence: make check passed on 9fa5e6e (auth, migrations, recorded-data, dev-e2e with the new TestSteerAgent, kind-e2e, agentrun, bugfix), and agentrun-test with runsc passed. PR #63. Open: no tada patch, because api may not read patches in MinIO; migration 00012 may clash with another branch.
<!-- SECTION:FINAL_SUMMARY:END -->
