---
id: TASK-8
title: Compare Mistral 5 Flash on the baseline tasks
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T13:54:00Z'
updated_date: '2026-12-19T21:13:00Z'
labels:
  - phase-0.5
dependencies:
  - TASK-6
references:
  - docs/research/baseline.md
  - docs/adr/0003-run-agents-with-the-openhands-agent-server.md
  - >-
    docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md
  - docs/adr/0017-approve-mistral-for-public-and-private-code.md
priority: medium
type: spike
ordinal: 37000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner wants to know whether Mistral 5 Flash is a better coding agent than GLM 5.3 on Hetzner, and how it compares with Claude. In TASK-6, GLM 5.3 gave up one of its first four tasks and made a major regression in another, and the few independent benchmarks of Mistral 5 Flash do not cover OpenHands.

It is separate from TASK-6 because the success criteria of tada must not wait for Mistral.

Context:
- Mistral 5 Flash is a public preview. Its terms let Mistral train on everything sent to preview models, whatever the opt-out or retention setting. The owner accepted this on 2026-12-19, only for market-radar, which is public, and the go-stockroom fixture.
- Mistral is not an approved provider of tada (ADR-0004), and this test does not make it one.
- Mistral's API does not accept the request format that the baseline proxy uses. The route for Mistral inside OpenHands removes earlier thinking, which Mistral says to send back.
- Runs cost money: ask the owner before the trial, and again before the six tasks.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Mistral runs use the same agent, settings, limits and checks as GLM 5.3 and Claude, and tests without cost show that tool calls, thinking, usage and cut-off answers survive the translation in both directions
- [x] #2 The proxy refuses content that it cannot translate, instead of dropping it
- [ ] #3 The key is made only for this test, with a spending limit at Mistral. The limit is recorded, and the key is revoked at the end
- [x] #4 The terms of Mistral and the exception of the owner are recorded, with the repositories it covers
- [x] #5 The trial of ADR-0003 is run three times with Mistral 5 Flash and its result is recorded. If it fails, no task of market-radar is run
- [x] #6 Tasks 01, 02, 03, 05, 07 and 08 are run from the same commits as the runs with GLM 5.3, and checked with the hidden tests
- [x] #7 A report compares the three models on tests, defects found in review, cost and duration, and says what so few runs cannot show
- [x] #8 An accepted ADR says whether tada may use Mistral as a provider, at which data levels, and the plan, the threat model and the architecture documents follow it
- [x] #9 The other tasks of the baseline that the owner chose for Mistral are run and reviewed, and it is recorded per task whether the patch was merged and what was corrected
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Approved by the owner on 2026-12-19.

1. Translate between Anthropic's Messages format and Mistral's chat completions in the proxy of dev/baseline, so that OpenHands and the checks of requests stay the same for every model.
2. Test without cost: both directions, and a run of OpenHands against a stand-in for Mistral that refuses requests without the earlier thinking.
3. Record the terms, the exception and the key in docs/research.
4. Owner: make a key with a limit of 10 euros that does not reset. Ask before the trial.
5. Trial of ADR-0003, three runs with a limit of 1 euro each. Stop if it fails.
6. Ask again, then run the six tasks from the commits of GLM's runs, 1 euro each. 05, 07 and 08 wait for GLM. Nothing is pushed or merged.
7. Compare and report. Revoke the key.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-19: the proxy of dev/baseline translates to and from Mistral's format. Tested without cost: OpenHands 1.73.1 works against a stand-in for Mistral, sends earlier thinking back on every step, and no request was rejected. Nothing has been sent to Mistral itself, so its real behaviour is still open, for example whether it accepts text from the user directly after the result of a tool. Terms and the exception are in docs/research. The branch starts from task-6-baseline, which is not merged yet. Waiting for the owner: a key with a limit of 10 euros, and the go-ahead for the trial.

2026-12-19: the owner made a key and approved the trial. The first run ended at its first request: Mistral answered 403, the model is not available in the subscription tier (code 1910). No cost, and not counted as a trial run. Waiting for the owner to get access to the model at Mistral.

2026-12-19: the owner got access to the model, and the trial of ADR-0003 passed: 3 of 3 runs pass the hidden test and the repository's checks, no request was rejected, 0.023 euros in total. Results are in docs/research/baseline.md. Waiting for the owner's go-ahead for the six tasks. 01, 02 and 03 can run now; 05, 07 and 08 wait for GLM.

2026-12-19: 01, 02 and 03 ran with Mistral 5 Flash for 0.20 euros in total. All hidden tests and checks pass, also the guard test for D2. Review found one major regression, M1 in patch 03: purchases of a day are always stored before its sales, so the average price and the taxed gain are wrong after selling everything and buying again on one day. Details in docs/research/baseline.md. 05 is running; 07 and 08 are queued behind GLM.

2026-12-19: 05 ran with Mistral 5 Flash for 0.09 euros. All checks pass; one minor defect in review, M2. GLM failed this task. 07 and 08 wait for GLM.

2026-12-19: handed over to the session that works on TASK-6, at the owner's request, so that all three models are run, reviewed and reported together.

State: the trial and 01, 02, 03 and 05 are done with Mistral 5 Flash. 07 and 08 are open. The branch mistral-baseline contains all of task-6-baseline as of 3714da3, so that branch can be fast-forwarded to it. The models share one table and one list of defects (D1 to D8) in docs/research/baseline.md.

How to go on:
- Run Mistral with: go run ./dev/baseline run -model mistral-5-flash -limit 1 -task <task> -text docs/research/baseline-tasks/<task>.md -repo https://github.com/mstarch-dk/market-radar -base <commit> -image market-radar. Use the same commit for every model. Then dev/baseline/check.sh <run> b07 or b08.
- The owner approved the Mistral runs of 07 and 08 on 2026-12-19, up to 1 euro each, to start when GLM has run them. If GLM will not run them, ask the owner whether Mistral should run them anyway.
- ~/tada-baseline/probes has the cases of the review for 01, 03 and 05. Run the same cases on the patches of every model. Copy the file to tests/test_probe.py in the sandbox image, apply the patch, and compare the printed values with and without the patch.
- 01 and 02 with Claude are still open in TASK-6. Use probe1.py for 01.
- The patches of Mistral are in ~/tada-baseline/runs and are only for the comparison. Nothing was pushed to market-radar.
- At the end: compare the calculated costs with the admin panel of Mistral, and the owner revokes the key.

2026-12-19: the session of TASK-6 took over the branch mistral-baseline by fast-forward at 145459f. make baseline-test passes there. All further work is in the worktree task-6-baseline.

2026-12-19: the owner paused GLM 5.3 and wants Mistral 5 Flash tested on more tasks, with Claude reviewing the results. So the scope grows beyond the six tasks of criterion 6, and 07 and 08 no longer wait for GLM. Which tasks, and whether these runs count for the baseline, is still to be decided. The criteria are unchanged until then. The full handover is in the notes of TASK-6.

2026-12-19: Mistral 5 Flash ran 06, 07, 08, 11 and 13, then 09, 10 and 15 because one of the five had a defect. All twelve tasks so far gave a usable patch, for 1.01 euro in total. Eight had nothing to correct (01, 02, 06, 07, 08, 10, 13, 15), one a minor defect (05, D8), three give wrong results in another case (03 D7, 09 D10, 11 D9). No test caught these. Details in docs/research/baseline.md.
Open pull requests in market-radar: 64 (task 03) and 65 (task 05, builds on 64), with Mistral's patches unchanged in their own commits and Claude's corrections in separate ones. The owner merges, 64 first. All checks on GitHub passed.
Not pushed: the patches of 06, 07, 08, 09, 10, 11, 13 and 15 in ~/tada-baseline/runs. 09 and 11 need a correction first.

2026-12-19: all criteria but 3 are checked; the key is not revoked yet. The limit was 1 euro per run instead of 3 for GLM, and no run reached it. GLM never ran 07 and 08, so for these two there is no run with GLM or Claude to compare with.

2026-12-19: the owner had Mistral 5 Flash run the three tasks that were left out, 12, 14 and 16, from market-radar c4f4d8b, for 0.24 euros. All three patches are usable. 14 and 16 have nothing to correct; 12 has D11 (an earnings date that moves leaves the old event in the calendar) and D12. Score of Mistral now: 15 usable patches of 15, 4 of them with wrong results in some case, 1.25 euros. market-radar 75 (12, with a correction by Claude), 76 (14) and 77 (16) are merged, so all 16 tasks are merged. Main (432f1a4) is identical to the combination that passed all tests locally. The success criteria still rest on the first twelve tasks and were not changed. Still needed: review minutes of the owner for 75 to 77, the import of the .ics file into a real calendar, the keys revoked, and the check for reverts on 2027-01-18.

2026-12-19: the fault test of task 16 (~/tada-baseline/probes/probe16.py) was stopped by the owner before it had a result.

2026-12-19: at the request of the owner, all work with Mistral 5 Flash is now this task, with its own pull request. It builds on the pull request of TASK-6, which has the runner and the runs of GLM 5.3 and Claude. Criteria 8 and 9 were added for work that was noted only in TASK-6 until now: the approval of Mistral (ADR-0017), and the nine tasks beyond criterion 6 (06, 09 to 16). The older commits about them still say TASK-6. The pull request also has the report over all models and the success criteria of TASK-6, because they rest on these runs. Open here: the owner revokes the key at Mistral (criterion 3).
<!-- SECTION:NOTES:END -->
