---
id: TASK-33.1
title: 'Limits: a model call is not paid twice when OpenHands gives up'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T18:39:34Z'
updated_date: '2026-12-23T20:41:23Z'
field_updated_at:
  status: '2026-12-23T20:41:23.338Z'
  assignee: '2026-12-23T19:46:45.689Z'
  content: '2026-12-23T20:41:23.339Z'
labels:
  - limits
  - money
dependencies: []
references:
  - internal/modelgateway/gateway.go
  - internal/executor/openhands/openhands.go
  - docs/limits/README.md
modified_files:
  - cmd/model-gateway/main.go
  - db/queries/agent_runs.sql
  - deploy/helm/tada/templates/model-gateway.yaml
  - deploy/pilot/platform/compose.yaml
  - docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md
  - docs/architecture/agent-run.md
  - docs/limits/README.md
  - docs/limits/limits.yaml
  - docs/runbooks/change-pilot-secrets.md
  - docs/threat-model.md
  - internal/evals/model.go
  - internal/executor/openhands/openhands.go
  - internal/gen/db/agent_runs.sql.go
  - internal/modelgateway/README.md
  - internal/modelgateway/calltime/calltime.go
  - internal/modelgateway/gateway.go
  - internal/modelgateway/repeat.go
  - internal/modelgateway/repeat_test.go
  - internal/modelgateway/store.go
  - internal/modelgateway/store_test.go
parent_task_id: TASK-33
priority: high
type: bug
ordinal: 103000
workflow_history:
  - at: '2026-12-23T18:39:34Z'
    status: To Do
  - at: '2026-12-23T19:46:45Z'
    from: To Do
    status: In Progress
  - at: '2026-12-23T20:41:23Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
model-gateway tries a provider up to 3 times with at most 10 minutes for each, so one call can take about 30 minutes. OpenHands waits 11 minutes for an answer and then asks again, up to 5 times. The first call can still be running, and both cost money. A restart of model-gateway has the same kind of conflict: it waits 5 minutes for calls that may take 10. Entries in the map: model-attempts, model-attempt-time, model-stop-time, openhands-model-time, openhands-model-retries. Known from reading only; nobody has seen it happen.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A test with a slow fake provider shows whether two calls for the same request can run and be paid at the same time today
- [x] #2 Whoever waits for an answer waits at least as long as the service behind it may work, or the service ends its call when nobody waits any more
- [x] #3 A repeated request does not pay for a second answer while the first one is still being made
- [x] #4 A restart of model-gateway does not cut a paid call that is within its time, or records what was lost
- [x] #5 A test fails if the times no longer fit together
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Show the problem: a slow stand-in for a provider over real connections, and an agent that gives up and asks again.
2. One time for a whole call in model-gateway (10 min, all attempts together), below what OpenHands waits. A further attempt begins only while the longest measured answer (7 min) still fits.
3. An equal request of the same step gets the answer of the earlier call if nobody waits for that one any more. If its agent still waits, both are meant and both are sent.
4. A call that the gateway cuts at its limit counts with its highest cost, because the provider may charge for it.
5. A restart waits for the whole time of a call. The times are in one Go package, and a test compares them with each other and with the files of the deployments.
6. Limits, ADR-0026, agent-run.md, threat model, READMEs.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Shown on 883427e with TestAgentThatGivesUpPaysOnce: the provider got 2 calls, both at the same time; model_calls had two rows with succeeded, and the run spent 7848 instead of 3924 millionths of a euro.

Solution. The times are in internal/modelgateway/calltime: a call has 10 min for all attempts, an agent waits 12, a restart waits up to 12. Another attempt begins only while 7 min are left. An equal request of the same step gets the answer of the first call, only if nobody waits for that one any more; this tells it from two equal requests that are meant. An answer that came in between is kept for 2 min.
Checked with the real OpenHands 1.73.1 without network, with a limit of 3 s: it hangs up at the limit and sends the same bytes again 8 s later.
Not solved, on purpose: the memory of repeated requests ends with the process, so an agent that hangs up and asks again after a restart pays again. An attempt that fails before the limit still counts as free, as before.
Fixed on the way: TestPostgresRecording failed on main since TASK-29.1, because an item may not change its repository. Only the test was wrong.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A model call has 10 minutes for all attempts, and an agent waits 12, so OpenHands no longer gives up on a call that still runs. If its connection breaks, the same request gets the answer of the first call instead of a second paid one. A cut call counts with its highest cost, and a restart waits for running calls. TestTimesFit compares the times, also with the files of the pilot and the chart. Shown before the change: 2 calls at once, 7848 instead of 3924. make check passed on 35536cc (gateway-test, dev-e2e, kind-e2e, agentrun-test, pilot-test), and agentrun-test also with gVisor. Open: repeated requests are remembered in memory, so not over a restart. Pull request: https://github.com/mstarch-dk/tada/pull/112
<!-- SECTION:FINAL_SUMMARY:END -->
