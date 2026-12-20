---
id: TASK-12.4
title: 'model-gateway: fake, record and replay'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:28:00Z'
labels:
  - phase-1
  - gateway
  - testing
milestone: m-1
dependencies:
  - TASK-12.3
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 45000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Tests with real models are slow, cost money and give another answer each time. The inner loop must work without spending anything (principle 11 of the plan). Recorded runs are also what later evaluations are built from.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The whole flow runs without network and without a provider key in the mode fake
- [ ] #2 A recorded run replays with the same answers, and a request that was not recorded fails clearly
- [ ] #3 Recorded data is redacted before it is stored, shown with a canary secret
- [ ] #4 A repository with the data level none works in fake and replay and in nothing else
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. The mode belongs to the run: the signed run token names it (live if absent), with the script for fake and the recorded run for replay. The gateway also has a list of allowed modes, GATEWAY_MODES, live only by default. Both must agree, so one wrong setting is refused. Calls in fake and replay have the provider fake or replay in model_calls, and the log names the mode.
2. All checks stay in one place (decide). Fake and replay skip only the route of the data level and the key. Their cost is simulated with the price table and counts against the run's budget.
3. fake: a script file per scenario in FAKE_SCRIPTS; the number of earlier answers in the conversation decides the step. After the end of the script the call fails.
4. record: as live, plus the redacted request (before it is sent) and answer in object storage and recorded_activities. Redaction works on decoded strings: the run token and provider keys by value, other secrets by pattern.
5. replay: a request is the same if a hash over its redacted, normalised form is the same. Times, durations, ids and temporary paths are normalised only for the hash. Only recordings of the same repository. Not recorded: refused, no provider in the code path. Migration for the hash.
6. Tests with stand-ins and canaries, SQL and S3 on throwaway containers, e2e on compose and kind.
7. A scripted OpenHands run through the real binary without internet: fake, then record from a stand-in, then replay in a new sandbox.
8. Documents, diagrams, full checks, pull request.
<!-- SECTION:PLAN:END -->
