---
id: TASK-21.1
title: Eval harness and the replay set in a private repository
status: Done
assignee: []
created_date: '2026-12-22T07:39:01Z'
updated_date: '2026-12-23T18:51:50Z'
field_updated_at:
  status: '2026-12-23T18:51:50.375Z'
  content: '2026-12-22T12:19:24.569Z'
labels:
  - phase-2
  - eval
milestone: m-2
dependencies: []
references:
  - docs/research/success-criteria.md
  - docs/research/baseline.md
  - evals/README.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67010
workflow_history:
  - at: '2026-12-22T07:39:02Z'
    status: To Do
  - at: '2026-12-22T09:05:06Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T10:22:05Z'
    checked: {ac: [1, 2, 3, 4, 5, 6]}
  - at: '2026-12-23T18:51:50Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Criterion 1 of the success criteria decides phase 2, and it is measured on the replay set: 17 patches of the baseline that passed all tests of their time, 5 with wrong results (D2, D4, D7, D9, D10), 4 with minor defects and 8 right. Nothing in tada can run them yet, and the reviewer of 21.10 [Independent reviewer] and the comparison of 21.2 [Simpler competitor] need it first. The answers are public in this repository and in the history of market-radar, so reviews must run without internet and on the old version. New cases and hidden checks must not be public while they are used: the owner decided on 2026-12-22 that they live in a private repository, and this repository holds only the harness and a public fixture suite. Agents and gates may never read eval cases (threat T17).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 An ADR says where eval cases live, who can read them, and how a new fault is added without making it public
- [x] #2 Tables eval_suites, eval_cases, eval_runs and eval_repeats exist; a case has a frozen commit, task text, environment snapshot, guard checks, the patch and the majority verdict
- [x] #3 The 17 cases of the replay set are in the private repository
- [x] #4 tada eval run runs a reviewer or pipeline on a suite in sandboxes without internet, with k repeats, and reports patches stopped and passed against the targets of criterion 1, with intervals
- [x] #5 A test shows that no sandbox, gate or agent credential can reach the private repository
- [x] #6 A public fixture suite on go-stockroom runs in make test (T0 for the scoring) and on compose (T1) with the fake model
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. ADR-0031: eval cases live in a private repository; only the owner reads them, on their own machine; tada has no address or credential of it
2. Migration 00015: eval_suites, eval_cases, eval_runs, eval_repeats, without rights for tada_service
3. internal/evals: suites as files, majority of k, exact 95 % intervals, targets of criterion 1 in code
4. tada eval check|run: one review by a model from a sandbox that reaches only model-gateway, or the gates of phase 1
5. evals/stockroom: public fixture suite, in make test and in make dev-e2e with the fake model
6. Test that no credential of a run, a gate or a service reaches a private repository on the GitHub stand-in, and that a reviewer never gets a verdict or a guard check
7. The 17 replay cases, first in a local directory; the private repository only after the owner confirmed name and owner
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
The ADR has the number 0031 and not 0030, because the branch of 21.3 [Definition language] uses 0030.

All six criteria have evidence. The 17 cases are in the private repository mstarch-dk/tada-evals, whose name and owner the user approved on 2026-12-22. tada eval check proves all 17: each patch applies, the guard checks give the known verdict, and for the 5 wrong ones they pass on a correct version. eval_cases.verdict is the known verdict; the majority of the k repeats is in eval_runs.report. Not checked, because it needs the owner's login in the browser: that tada's GitHub App has no access to tada-evals. If migration 00015 reaches a database before 00014 of TASK-18 [Delete run branches], goose refuses the missing 00014 there.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada eval run measures how many patches with known faults a reviewer or the gates of phase 1 stop: k repeats, majority, exact 95 % intervals and the targets of criterion 1. tada eval check proves the verdicts with hidden tests. The cases are in the private repository mstarch-dk/tada-evals (ADR-0031), and the public suite evals/stockroom tests the harness. Verified with make check on 6edd726: dev-e2e, promotion-test, gates-test, environment-test and migrations-test. Not tried: a review by a real model (21.2 [Simpler competitor]). Not checked: that tada's GitHub App has no access to tada-evals.
<!-- SECTION:FINAL_SUMMARY:END -->
