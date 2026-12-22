---
id: TASK-24
title: 'Faster kill test in bugfix-test: shorter heartbeat timeout in tests'
status: To Do
assignee: []
created_date: '2026-12-22T15:39:12Z'
labels: []
dependencies: []
references:
  - cmd/orchestrator-worker/flow_test.go
  - internal/bugfix/workflow.go
priority: medium
type: chore
ordinal: 70000
workflow_history:
  - at: '2026-12-22T15:39:13Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
bugfix-test is the costliest local check: 28 recorded runs took 6 h 50 min from 2026-12-18 to 2026-12-22, and a full run takes about 20 minutes. TestKill in cmd/orchestrator-worker/flow_test.go was about 12 minutes of that (4 recorded results, 737 s median). It kills the worker in 16 cases, one after another, and most take 40 to 50 s, because Temporal notices a killed worker only after the HeartbeatTimeout of 30 s in internal/bugfix/workflow.go. The estimate, not tried yet, is 5 to 7 minutes less per full run. The worker already has a setting of this kind: CLEAN_UP_INTERVAL can only be shortened, and an invalid value stops the worker. A timeout that is too short makes a busy machine look like a killed worker, and several sessions often run suites at the same time.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 TestKill still kills the worker in the same 16 cases, with the same assertions
- [ ] #2 The timeout can only be shortened by configuration; a longer or invalid value stops the worker, and staging and prod keep 30 s
- [ ] #3 Recorded histories of workflows still replay
- [ ] #4 A test shows that a slow but living activity is not taken for a killed one with the shorter timeout
- [ ] #5 The time of TestKill and of a full bugfix-test is measured before and after, and is in the notes
<!-- AC:END -->
