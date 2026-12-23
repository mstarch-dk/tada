---
id: TASK-33.1
title: 'Limits: a model call is not paid twice when OpenHands gives up'
status: To Do
assignee: []
created_date: '2026-12-23T18:39:34Z'
labels:
  - limits
  - money
dependencies: []
references:
  - internal/modelgateway/gateway.go
  - internal/executor/openhands/openhands.go
  - docs/limits/README.md
parent_task_id: TASK-33
priority: high
type: bug
ordinal: 103000
workflow_history:
  - at: '2026-12-23T18:39:34Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
model-gateway tries a provider up to 3 times with at most 10 minutes for each, so one call can take about 30 minutes. OpenHands waits 11 minutes for an answer and then asks again, up to 5 times. The first call can still be running, and both cost money. A restart of model-gateway has the same kind of conflict: it waits 5 minutes for calls that may take 10. Entries in the map: model-attempts, model-attempt-time, model-stop-time, openhands-model-time, openhands-model-retries. Known from reading only; nobody has seen it happen.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A test with a slow fake provider shows whether two calls for the same request can run and be paid at the same time today
- [ ] #2 Whoever waits for an answer waits at least as long as the service behind it may work, or the service ends its call when nobody waits any more
- [ ] #3 A repeated request does not pay for a second answer while the first one is still being made
- [ ] #4 A restart of model-gateway does not cut a paid call that is within its time, or records what was lost
- [ ] #5 A test fails if the times no longer fit together
<!-- AC:END -->
