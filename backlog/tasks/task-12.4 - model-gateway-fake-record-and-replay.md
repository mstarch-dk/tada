---
id: TASK-12.4
title: 'model-gateway: fake, record and replay'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:52:00Z'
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
- [x] #2 A recorded run replays with the same answers, and a request that was not recorded fails clearly
- [x] #3 Recorded data is redacted before it is stored, shown with a canary secret
- [x] #4 A repository with the data level none works in fake and replay and in nothing else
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence (2026-12-20), all without a key or cost. 2: TestReplay and TestMatch; make agentrun-test, where OpenHands 1.73.1 repeats a recorded run in a new sandbox with the same patch, and another task fails clearly. 3: TestRecordedWithoutSecrets with 12 kinds of canary; make agentrun-test searches MinIO, Postgres and the log after a run that saw canaries in a file, the environment and the model's answer. 4: TestModes and TestFake; dev/e2e on compose and kind at the level none.
1 is open: the whole flow is TASK-12.10 and does not exist. Shown instead: in the mode fake, OpenHands fixes the bug of go-stockroom through the real gateway image at the level none, without a key, on networks without internet. No gates, no staging, no work item.
What makes two requests the same for replay: equal after redaction, apart from dates, times, durations, UUIDs and generated names in /tmp. The list is short on purpose: a rule that is missing makes a replay fail, one too many could give a wrong answer. Commit hashes count, so an agent that commits itself does not match yet. The same request twice gets the last answer.
Choices: the mode is in the signed run token and must also be in GATEWAY_MODES of the deployment, which is only live by default; calls without a provider have the provider fake or replay in model_calls; their cost is simulated and counts against the budget; a recording is only for runs of the same repository; redaction is narrow, so that the code of an agent stays as it was.
Not shown: a recording of a real provider; the stand-in plays Anthropic. Not caught by the redaction: secrets without a known form, such as a Forgejo token, encoded or split ones, and personal data (TASK-3).
<!-- SECTION:NOTES:END -->
