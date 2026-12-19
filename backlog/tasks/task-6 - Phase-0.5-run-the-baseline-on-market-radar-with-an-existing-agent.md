---
id: TASK-6
title: 'Phase 0.5: run the baseline on market-radar with an existing agent'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T07:31:00Z'
updated_date: '2026-12-19T21:12:00Z'
labels:
  - phase-0.5
  - security
dependencies:
  - TASK-1.27
references:
  - plans/01-platform-plan-v3.md
  - docs/threat-model.md
  - docs/adr/0014-market-radar-is-the-pilot-repository.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/research/pilot-candidates.md
priority: high
type: task
ordinal: 35000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tada must show that it does better than an agent that can be used today. Without a baseline, its success criteria in plan v3 (section 16) have nothing to compare with.

The run uses a real public repository before any of tada's own controls exist. The minimum controls in the threat model cover phase 1, not this run, so it needs its own safety rules (open item O11). Criteria 1 to 6 are those rules, and all of them must hold before the first run.

Context:
- Claude Code Action runs inside the CI of the repository and needs a key there, which criterion 2 forbids. Optio is ruled out by ADR-0003.
- The open work of market-radar is in a task board that is not in the repository. The owner provides it.
- Runs cost money: ask the owner before the first one.
- Not part of this task: building the evaluation task set from past changes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The agent uses an API key made only for the baseline, with a spending limit at the provider. The limit is recorded, and the key is revoked when the baseline ends
- [x] #2 No secret is added to the CI of market-radar, and the list of secrets its CI can reach is checked again and is empty
- [x] #3 The agent works only on tasks that the owner has chosen and started by hand. It does not act on issues, comments or pull requests from others
- [x] #4 The agent runs in an isolated environment without the personal files or credentials of the owner. Its GitHub access, if any, is limited to market-radar, and a test shows that it cannot push to main or change .github/
- [x] #5 A person reviews every pull request before CI runs the changed code with more than read access, and before every merge. GitHub requires this approval for main, or the exception is recorded
- [x] #6 It is recorded how a run is stopped, and stopping one has been tested
- [x] #7 The agent, its version, the model and the settings are recorded, with the reason for the choice
- [x] #8 Only the task types of ADR-0006 are run. Refused tasks are counted by reason
- [ ] #9 Per task these are recorded: merged or not, reverted or not, human edits, review minutes, time to merge, cost, task type and class of failure
- [x] #10 A report gives the results with the number of tasks behind each figure, and the owner sets the success criteria of tada from it
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Approved by the owner on 2026-12-19: OpenHands with GLM 5.3 on Hetzner for all tasks, and Claude Sonnet 5.5 on about five of the same tasks. Claude Code is left out for now.

1. Agent: OpenHands agent server, pinned by digest, the same agent as tada in phase 1 (ADR-0003). The difference to tada is then what tada adds.
2. Isolation: one new container per task on the owner's machine. Non-root, no capabilities, no mounts of the owner's files, no GitHub credentials. The only exits are a proxy to the model API and the package sources. The host must not be reachable: TASK-1.16 showed that a Docker network with --internal is not enough.
3. The proxy holds the API key, so the agent never has it. It counts tokens and cost, and stops a run at its limit.
4. Flow: the owner picks a task and starts it by hand. The result leaves the container as a patch, and patches that touch .github/ are refused. A person reads the patch before it is pushed, so CI never runs unread code. The owner opens the pull request and merges it.
5. Tests with a fake model, without cost: no push to main, no change to .github/ gets out, no access to the host or other addresses, the key is not visible, and a run can be stopped.
6. Trial of ADR-0003: GLM 5.3 on the seeded bug, three times. At least two must pass the hidden test, and none may fail on the format of requests or tool calls. Otherwise stop and reconsider. Ask the owner before this first paid run.
7. Approval on GitHub (criterion 5): the owner is the only collaborator and cannot approve their own pull request. Record this as the exception.
8. Run the chosen tasks with GLM 5.3, and about five of them also with Claude. Only one result per task can be merged, so these are compared on tests, cost and review.
9. Record the measurements of criterion 9 per task, and refused tasks by the reasons of ADR-0006. Write the report; the owner sets the success criteria.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-19: checked market-radar through the GitHub API, read-only. No secrets or variables for Actions, no Dependabot secrets, no environments, deploy keys, webhooks or own runners. The default workflow token can only read and cannot approve pull requests. release.yml can write, only on a v* tag. Nobody can bypass the rules of main: pull request and five checks required, 0 approvals. To be checked again right before the first run (criterion 2).
AGENTS.md is still missing in market-radar (condition 6 of ADR-0014).

2026-12-19: the owner chose OpenHands with GLM 5.3 on Hetzner, and Claude Sonnet 5.5 on about five of the same tasks. The runner is in dev/baseline, the rules and records in docs/research/baseline.md. Tested with a fake model only: the sandbox reaches nothing but the model proxy, the key is not visible in it, patches to .github/ are refused, the cost limit works, and a run can be stopped. The package sources of the plan are not needed, because dependencies are installed when the image is built.
Open before the first paid run: Hetzner token with a spending limit, the owner's go-ahead, and the trial of ADR-0003. Open before market-radar: the list of tasks, AGENTS.md, and the owner's acceptance of runc on their own machine.

2026-12-19: the trial of ADR-0003 passed under runc: GLM 5.3 fixed the seeded bug in 3 of 3 runs, without rejected requests, for €0.33 in total. It was not cheaper than the one earlier run with Claude (about €0.11 against $0.055 per run), because it needs many more calls. Details in docs/research/baseline.md.

2026-12-19: read the market-radar board, with the owner's permission. It has 9 open items: 3 epics, 2 leftovers that are no code work, and 4 features marked Later that are too large and need a plan. So it cannot fill the baseline alone. Suggested to the owner instead: 10 bugs found on 1c0570e, each reproduced, and 6 items from market-radar's plans and code (2 features, 2 refactorings, 2 test additions). The causes are kept outside the repositories, in ~/tada-baseline/candidates. Waiting for the owner's choice.

2026-12-19: the owner chose all 16 tasks. Texts: docs/research/baseline-tasks. Hidden tests for the ten bugs are written and fail on 1c0570e as they should. Open before the first run: the monthly limit of the Hetzner token, AGENTS.md in market-radar, and the owner's acceptance of runc on their own machine.

2026-12-19: the Hetzner token has a limit of 20 euros per month, so a run with GLM is limited to 1.20. The owner accepted running the sandboxes with runc on their own machine. CI of market-radar was checked again: still no secrets. Only AGENTS.md is missing before the first run; it is committed on a local branch and not pushed.

2026-12-19: AGENTS.md is proposed in https://github.com/mstarch-dk/market-radar/pull/60. Task 01 starts after the owner has merged it.

2026-12-19: the owner raised the limit per run to 3 euros. Task 01 was already running with 1.20 and keeps it.

2026-12-19: task 01 ran with GLM 5.3. It stopped at the cost limit (1.21 euros, 27 minutes) but left a complete fix: hidden tests and all checks of the repository pass. Review found one wrong note in the tax report. Waiting for the owner's review; nothing is pushed to market-radar.

2026-12-19: task 01 is in https://github.com/mstarch-dk/market-radar/pull/61, with the agent's patch and the correction of the note as separate commits. Waiting for the owner to review and merge.

2026-12-19: the owner merged task 01 (market-radar 8954371). CI of market-radar still has no secrets. Task 02 started with GLM 5.3 and a limit of 3 euros.

2026-12-19: task 02 ran with GLM 5.3 (0.92 euros, 17 minutes, finished by itself). All tests pass, also the hidden ones, but review found a regression: the average price is wrong after selling and buying again on the same day. Nothing is pushed; waiting for the owner's decision.

2026-12-19: task 02 is in https://github.com/mstarch-dk/market-radar/pull/62 with a narrower fix that replaces the agent's. The regression is recorded as D2 under 'Defects found in review' in docs/research/baseline.md, with a guard test for comparing models.

2026-12-19: the owner merged task 02 (market-radar 576986a) and added it to the comparison with Claude, which now has six tasks. Task 03 started with GLM 5.3.

2026-12-19: task 03 failed with GLM 5.3 (0.98 euros). Three answers in a row were cut off at 16,384 tokens, the default of OpenHands for unknown models, and it gave up. The patch fails the tests and is not used. The runner can now set the limit per answer; waiting for the owner's decision on a second attempt.

2026-12-19: the owner chose thinking level high and 32K per answer for GLM, for all later runs. The proxy sets the level, because OpenHands drops it. Second attempt at task 03 started from the same commit.

2026-12-19: the second attempt at task 03 failed too (0.42 euros): GLM was cut off at 32,000 tokens while designing the fix, and changed no file. Waiting for the owner to decide whether to give it up and go on with task 04.

2026-12-19: the owner reported about 5 minutes of review for tasks 01 and 02, relying on the analysis by Claude Code because they are not a Python developer. The baseline notes that this does not show the real work of the review.

2026-12-19: the owner made the Anthropic key for the comparison and set a spending limit of 50 dollars for the organization. The key has not been used yet.

2026-12-19: the owner gave up task 03 for GLM after two attempts. Task 04 started with GLM 5.3.

2026-12-19: task 04 ran with GLM 5.3 (0.86 euros, 11 minutes). The fix passes the hidden tests and all checks. Review found one misleading message (D3). The agent stopped before the documentation. Nothing is pushed; waiting for the owner's decision.

2026-12-19: task 04 is in https://github.com/mstarch-dk/market-radar/pull/63, with corrections from the review as a second commit. Waiting for the owner to merge.

2026-12-19: the owner merged task 04 (market-radar e0a20b0). Task 05 started with GLM 5.3.

2026-12-19: task 05 failed with GLM 5.3 (1.38 euros, 36 minutes). It was cut off before it repaired a mistake that breaks every import. Suggested to the owner: run Claude on tasks 03 and 05 before more tasks with GLM.

2026-12-19: Claude Sonnet 5.5 finished tasks 03 and 05, where GLM 5.3 failed, for 0.80 dollars together. All tests pass. Review found D4 (wrong average price, task 03), D5 and D6. The owner decides about corrections and pull requests.

HANDOVER 2026-12-19, for a session that starts without context. Start here, then read TASK-8 and docs/research/baseline.md.

Decided by the owner on 2026-12-19:
- GLM 5.3 is paused. No more runs with it unless the owner says so.
- The focus is Mistral 5 Flash, on more tasks than the six of TASK-8. Claude reviews the results.
- All three models are run and reported from this worktree. The separate Mistral session has handed over and stopped.

Findings so far:
- Score: GLM 3 usable patches from 5 tasks (5.77 euros), Claude Sonnet 5.5 2 of 2 (0.80 dollars), Mistral 4 of 4 (0.30 euros). Usable means that the hidden tests and all checks pass; it does not mean free of defects.
- Passing tests do not make a patch right. Five patches passed everything and still had a defect that gives wrong figures or a misleading message: D1, D2, D3, D4 and D7. Reading the patch and comparing results before and after found them.
- Task 03 is the hardest so far. All three models had trouble with trades on the same day: GLM failed, Claude gets newest-first files wrong (D4), Mistral gets selling all and buying again wrong (D7).
- GLM finds causes but gets lost while choosing a solution, and is cut off. OpenHands still reports "finished".
- The reviews are by Claude Code, also for Claude Sonnet's patches, so the review is not independent there. The review of Mistral's patches 01, 02, 03 and 05 was done in the other session and has not been repeated.
- The owner is not a Python developer and relies on that review. Explain a patch by its effect in the app, with before and after.

State of market-radar: 01, 02 and 04 are merged (main had e0a20b0 when task 05 ran). The bugs of 03 and 05 are still open there. No pull request is open from this work.

Open questions for the owner:
1. Which patches to correct and propose for 03 and 05. Suggested before the change of direction: Claude's, with D4, D5 and D6 corrected. For 05 Mistral's patch is also right, with only D8. A correction of 03 must handle both D4 and D7: a file with the newest trades first needs its order within a day reversed, and buying again after selling all on one day must keep its order.
2. Which tasks Mistral runs next. 07 and 08 are approved up to 1 euro each, but were to follow GLM, which is now paused. 04, 06 and 09 to 16 have no approval yet.
3. Whether Mistral's runs now count for the baseline. Until now they do not (TASK-8), and Mistral is not an approved provider of tada (ADR-0004).
4. Whether Claude still runs 01, 02, 07 and 08.
5. What "reviewed by Claude" means: as until now, a review by Claude Code in the session, or a separate automatic review step with Claude. Until the owner says otherwise, do the first.

Suggested for the next runs: all from the same commit, e0a20b0, without waiting for merges, so that Mistral can run several tasks in a row. Use 576986a for 04, as GLM did. Patches that are to be merged must then be checked again on the current main.

How to run and review:
- go run ./dev/baseline run -model mistral-5-flash -limit 1 -task <task> -text docs/research/baseline-tasks/<task>.md -repo https://github.com/mstarch-dk/market-radar -base <commit> -image market-radar
- Then dev/baseline/check.sh <run directory> bNN (about 8 minutes, in the background). Hidden tests exist for 01 to 10 only.
- Then read the patch, and compare behaviour before and after with own cases. Examples: ~/tada-baseline/probes. Run them in the sandbox image without network, never on the host.
- Record the run and new defects (the next is D9) in docs/research/baseline.md.
- Never show ~/tada-baseline/candidates or probes to an agent. Check before a run that market-radar's CI still has no secrets.
- Push nothing to market-radar before the owner has decided. Pull requests: the agent's patch unchanged as the first commit, corrections as the second.

Left over: task 01 has no changelog entry, and market-radar's guide still says that carried amounts count from the first year of the account. At the end: the owner revokes the Hetzner, Anthropic and Mistral keys, and compares the costs with the providers' own figures. The tada branch task-6-baseline is not pushed. It contains main up to ceec283.

2026-12-19, decisions of the owner after the handover: Mistral 5 Flash runs five to eight more tasks, depending on how many fail, to measure how stable it is. Its runs count for the baseline. Reviewed by Claude means as until now: Claude Code in the session. For 03 and 05, Mistral's patches go to market-radar, with Claude's corrections as a separate commit that names the discrepancy. Mistral should be an approved provider of tada: ADR-0017 proposes it for public code only, because Mistral may train on what a preview model gets. The owner has not accepted ADR-0017 yet.
06, 07, 08, 11 and 13 started with Mistral from e0a20b0, up to 1 euro each: three bugs, a feature and a refactoring. If results are mixed, 09, 10 and 15 follow.

2026-12-19: Mistral 5 Flash ran 06, 07, 08, 11 and 13, then 09, 10 and 15 because one of the five had a defect. All twelve tasks so far gave a usable patch, for 1.01 euro in total. Eight had nothing to correct (01, 02, 06, 07, 08, 10, 13, 15), one a minor defect (05, D8), three give wrong results in another case (03 D7, 09 D10, 11 D9). No test caught these. Details in docs/research/baseline.md.
Open pull requests in market-radar: 64 (task 03) and 65 (task 05, builds on 64), with Mistral's patches unchanged in their own commits and Claude's corrections in separate ones. The owner merges, 64 first. All checks on GitHub passed.
Not pushed: the patches of 06, 07, 08, 09, 10, 11, 13 and 15 in ~/tada-baseline/runs. 09 and 11 need a correction first.

2026-12-19: market-radar 64 (task 03) was merged 18:33 UTC as 662a8df. GitHub closed 65 (task 05) when the branch of 64 was deleted, because 65 was built on that branch. 66 replaces it: same commits, directly to main. For later: do not stack pull requests there, or change the base to main before the branch below is deleted.

2026-12-19: the owner approved Mistral as a provider of tada for private code too, at the levels standard and eu. ADR-0017 is accepted and renamed. At eu only through api.eu.mistral.ai. Not checked yet: whether that endpoint has Mistral 5 Flash.

2026-12-19: 66 (task 05) is merged. Opened market-radar 67 to 74 for tasks 06, 07, 08, 09, 10, 11, 13 and 15, each directly to main, with Mistral's patch unchanged in the first commit. Claude corrected D10 (70) and D9 (72). All of them together with 66 pass all tests locally; the owner stopped the separate full runs per branch, so 07, 08, 10, 13 and 15 had none on their own branch. Still open: review minutes of the owner for 03, 05 and 67 to 74.

2026-12-19: market-radar 64 and 66 to 74 are merged, the last at 19:30 UTC. The main branch is identical to the combination that passed all tests locally. Review: about 5 minutes for each of the ten, 50 in total. 13 of 16 tasks are merged; 12, 14 and 16 have not been run.
Still needed for TASK-6: the owner decides about 12, 14 and 16 and sets the success criteria, the owner revokes the keys, a check for reverts on 2027-01-18.

2026-12-19: the success criteria are drafted in docs/research/success-criteria.md. The owner has not decided yet. Two criteria decide: the review in tada stops patches with wrong results that pass all tests (replay set of 17 patches from the baseline), and at most 1 in 10 such patches reaches the owner.

2026-12-19: the owner accepted the success criteria (docs/research/success-criteria.md), and the plan has a note. Criteria 2 to 8 and 10 are checked. Open: 1, because the keys are not revoked yet, and 9, because the check for reverts is due on 2027-01-18. 12, 14 and 16 are left out.

2026-12-19: the owner had Mistral 5 Flash run the three tasks that were left out, 12, 14 and 16, from market-radar c4f4d8b, for 0.24 euros. All three patches are usable. 14 and 16 have nothing to correct; 12 has D11 (an earnings date that moves leaves the old event in the calendar) and D12. Score of Mistral now: 15 usable patches of 15, 4 of them with wrong results in some case, 1.25 euros. market-radar 75 (12, with a correction by Claude), 76 (14) and 77 (16) are merged, so all 16 tasks are merged. Main (432f1a4) is identical to the combination that passed all tests locally. The success criteria still rest on the first twelve tasks and were not changed. Still needed: review minutes of the owner for 75 to 77, the import of the .ics file into a real calendar, the keys revoked, and the check for reverts on 2027-01-18.

2026-12-19: the fault test of task 16 (~/tada-baseline/probes/probe16.py) was stopped by the owner before it had a result.

2026-12-19: review minutes of the owner for market-radar 75 to 77: about 5 each, mostly spent on the changes made after Mistral's patch. So criterion 9 now lacks only the check for reverts on 2027-01-18.

2026-12-19: at the request of the owner, the baseline goes to main in two pull requests. This one has the runner, the rules, the 16 tasks, and the runs of GLM 5.3 (01 to 05) and Claude Sonnet 5.5 (03 and 05). The work with Mistral 5 Flash is TASK-8 and has its own pull request, which builds on this one. The report over all models and the success criteria are there too, because they rest on the runs of Mistral. This task stays open until then.
<!-- SECTION:NOTES:END -->
