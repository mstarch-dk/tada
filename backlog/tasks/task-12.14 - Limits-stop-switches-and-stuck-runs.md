---
id: TASK-12.14
title: Limits, stop switches and stuck runs
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-21T13:15:00Z'
labels:
  - phase-1
  - operations
  - security
milestone: m-1
dependencies:
  - TASK-12.3
  - TASK-12.10
references:
  - docs/threat-model.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 55000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent that loops spends money until something stops it. In the baseline, one run reached its cost limit after 27 minutes, and others ended with cut-off answers. A stop switch that was never tried is no control (threat T29).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A run ends at its limit for cost, time or steps, and work that is already done stays available
- [x] #2 There is a limit per day and for runs at the same time, and further runs wait
- [x] #3 Stopping one run, one repository or everything takes effect within 30 seconds, also when the API is down
- [x] #4 Several failures in a row, or an unusual cost, pause the repository and tell the owner
- [x] #5 A run without progress is found and ended
- [x] #6 The limits are set from the costs measured in the baseline
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
What exists: a cost limit per run in model-gateway (safe for calls at the same time), limits on steps and time per try, and stop-all-runs, which ends runs in the database; the worker sees that within 5 seconds. What is missing: waiting, a limit per day, a pause, runs without progress, stops for one run or repository, and stops that do not depend on a healthy worker.

1. Migration 00009: one row run_controls with the limits and the pause of everything; pause of a repository; per run its admission and its limits for steps and time; the time of the last progress of an agent.
2. Admission, only in the worker and in one transaction that locks run_controls: a queued run begins when nothing is paused, a place is free, and the money of the last 24 hours, plus what active runs may still spend, plus its own limit fits in the limit per day. So the day limit holds although no gateway call looks at it. api only stores a run. The workflow does not change, so the replay stays as it is.
3. Limits: steps and time of a try come from the run. An agent without events for a while is interrupted and its patch kept, also if it does not react. model-gateway also counts calls, because the agent in the sandbox counts its own steps. A watch in the worker ends runs that are over their whole time or show no sign of life.
4. Breaker: several failures in a row or an unusual cost pause the repository, in the transaction that ends the run. The owner is told by the audit log, the worker's log and every tada command that shows runs. No outside service.
5. Stops: orchestrator-worker stop run|repository|all and resume, on the server without api and login; it also removes sandboxes through the common interface and ends credentials itself. The same through api for people: tada stop, resume, status. stop-all-runs stays.
6. Limits from the stored results of TASK-6 [Baseline] and TASK-8 [Mistral], with the reasoning in ADR-0026.
7. Tests with fakes on throwaway stacks: SQL with many workers at once, limits, each stop with its time, api down, worker down. Runbook, diagrams, threat model, note for TASK-12.12 [Promotion to GitHub]. Then make check and the pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence for each criterion:
1. Time and silence: TestLimitsOnTime in bugfix-test ends a run with a working agent, gives the work item to a person with the reason, and reads the patch afterwards. Cost and steps: TestExecutors in agentrun-test, with OpenHands. model-gateway refuses the calls of an agent that ignores its limit on steps: gateway-test.
2. runcontrol-test: 16 workers admit 20 runs at the same moment, and neither the limit at once nor that of a day is passed. Status names the reason for waiting.
3. TestStop in bugfix-test, for each of the three stops, with the client and on the server while api and the worker are down: nothing left after 3 to 9 seconds. That means: no model call, no sandbox, no Forgejo login. TestStopWorkingAgent does it for one run on compose and in Kubernetes: sandbox gone after 1 to 8 seconds; these stacks clean up every 2 seconds, and the default is 15.
4. runcontrol-test: three failures in a row, or a run of EUR 1. The owner is told by tada status, whoami and run, the audit log and the log of the worker. Nobody gets a message.
5. An agent without events for 20 minutes: TestLimitsOnTime with a short limit. A run without any sign of life for 90 minutes: TestWatch in runcontrol-test.
6. ADR-0026 has the measured numbers and the reason for each limit.

Differs from the plan: the migration is 00010, because 00009 is that of TASK-12.12 [Promotion to GitHub]. That one must be merged first, and then the promotion must ask GetPause before it opens a pull request.

After the merge of TASK-12.12 [Promotion to GitHub]: a pause of the repository or of everything now holds back promotions, before one begins, before the push and right before the pull request opens. Following open pull requests and closing withdrawn ones goes on. Tests: TestPaused, TestPausedWithOpenPull and TestPausedEverything in promotion-test.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Runs now wait until limits and pauses allow them, end at limits taken from the baseline, and can be stopped one by one, per repository or all together, also when api and the worker are down.

- Limits: EUR 2 per run, EUR 10 per 24 hours, 2 runs at once, 150 steps, 45 minutes per try, 4 hours per run. An administrator changes them on the server.
- What an agent changed before its limit is kept; orchestrator-worker patch shows it.
- A repository pauses after 3 failures in a row or a run of EUR 1. Only an admin resumes it.
- A pause also holds back new pull requests on GitHub.
- The checks and their results are in pull request 52.

Remaining: nobody gets a message about a pause.
<!-- SECTION:FINAL_SUMMARY:END -->
