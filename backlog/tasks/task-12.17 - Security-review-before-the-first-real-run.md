---
id: TASK-12.17
title: Security review before the first real run
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-26T15:24:16Z'
field_updated_at:
  status: '2026-12-26T15:24:16.930Z'
  assignee: '2026-12-26T10:52:43.542Z'
  content: '2026-12-26T15:24:16.930Z'
labels:
  - phase-1
  - security
  - review
milestone: m-1
dependencies:
  - TASK-12.14
  - TASK-12.15
  - TASK-12.16
  - TASK-12.19
  - TASK-2
  - TASK-3
  - TASK-4
  - TASK-9
  - TASK-10
  - TASK-12.20
references:
  - docs/threat-model.md
modified_files:
  - docs/admin/security-review.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: task
ordinal: 58000
workflow_history:
  - at: '2026-12-24T13:25:55Z'
    checked: {ac: [3, 4]}
  - at: '2026-12-26T10:52:43Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T11:05:04Z'
    checked: {ac: [5]}
  - at: '2026-12-26T15:18:01Z'
    checked: {ac: [1, 2]}
  - at: '2026-12-26T15:24:16Z'
    from: In Progress
    status: Done
    checked: {ac: [6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The threat model names eleven minimum controls; if one is missing, only fixture repositories may be used. Each is built in another task, so somebody has to check them together, on the servers that will be used.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each minimum control in docs/threat-model.md is checked off with a link to its test or to a recorded exception of the owner
- [x] #2 The canary test passes on the pilot servers, also for recorded data, logs and traces
- [x] #3 The prompt injection fixtures pass with a fake agent that obeys
- [x] #4 The list of secrets that CI of market-radar can reach was checked again and is empty
- [x] #5 The threat model is updated to what was built, and open items have a task
- [x] #6 The owner has approved the first real run
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Done here, without access to the pilot servers:
1. Criterion 1: read the code and the test behind each minimum control of docs/threat-model.md, also after TASK-21.23, TASK-30.2 part 2, TASK-36 and TASK-37. Write a table with promise, place, test, last recorded pass, pilot or local, and a verdict, in a document for administrators.
2. Criterion 5: bring docs/threat-model.md to what is built. For each gap search the backlog, and create a task only if none covers it. Fix no gap here.
3. Prepare criterion 2: what pilot proof and the recorded data tests cover, and the steps for the owner with what each one costs, changes or deletes.
4. Prepare criterion 6: a summary of at most a page in plain words, with a recommendation.
5. Pull request. The task stays In Progress: criteria 2 and 6 need the owner.

No slow suite is run to be safe. A control without a recent record gets only its single test.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-24, criterion 3: TestMaliciousIssue, TestMaliciousBacklog, TestMaliciousSpecification and TestMaliciousRework passed in make bugfix-test on main at 66db1da, with fake agents that obey the text.

2026-12-24, criterion 4: read with the GitHub API, market-radar has no secrets of Actions or Dependabot, no variables, no environments and no deploy keys. Its owner is a personal account, so there are no secrets of an organisation. The three workflows name no secret; only release.yml has a token that can write (contents).

2026-12-26, criterion 1: docs/admin/security-review.md has a table with each minimum control, its test, the last recorded pass and a verdict, after reading the test and the code of each. Shown on the pilot or at GitHub: gVisor, egress, secrets of CI, protected paths. Shown only locally: model-gateway, leak test, run token, context files, gates and approval, who may start. Partly: budget and stop, because nobody recorded a spending limit at Mistral for the key of the pilot. So the criterion stays open. No exception was recorded for the owner.

2026-12-26, criterion 2, prepared: the canary test of make dev-e2e cannot run on the pilot (only real models there, passwords of administrators needed, no traces kept). The steps for the owner are in the same document, and the work is TASK-12.22 [Rehearsal on the pilot]. The searches in Postgres, Temporal and the objects were tried in the local stack; the one in the journal was not tried.

2026-12-26, criterion 5: docs/threat-model.md matches what is built. Open items O13 to O24 name their tasks. New: TASK-12.22, TASK-33.5, TASK-40 to TASK-47.

2026-12-26, criterion 6, prepared: a summary for the owner with a recommendation is at the top of the document. The sign-off of the threat model is unchanged. Part 4 of TASK-30.2 makes the verdict on the approval of every promotion invalid for repositories with the permission.

2026-12-26: the owner answered both questions, passed on by the session that coordinates the work. The key of the pilot has a limit of 30 euros at Mistral, in their words "30€"; the period is not known yet. Control 11 is now shown only locally, like the others that wait for the rehearsal. Criterion 1 stays open for one control: the leak test has to be done on the pilot (TASK-12.22 [Rehearsal on the pilot]).

2026-12-26, the owner: the limit at Mistral is 30 euros per month.

2026-12-26, after TASK-12.22 [Rehearsal on the pilot]:
- Criterion 1: the last open control, the leak test, was done on the pilot. Each minimum control in docs/threat-model.md is checked off with a link to its test; no exception of the owner was needed.
- Criterion 2: a real agent on the pilot saw two made-up secrets, one in an environment variable and one in the output of a tool. The owner saw both replaced in the transcript. The searches found none in tables, Temporal, objects and logs, and found the id of the run in each. The pilot keeps no traces, so nothing was searched there. Cost of the rehearsal: 0.02 euro.
- Criterion 6 waits for the owner.

2026-12-26, criterion 6: asked "Do you approve the first real run on market-radar?", the owner answered "Yes, I approve". The question named what they accept: Mistral sees the code and may train on it, a secret with an unusual form can stay in the records, the owner is the last barrier and merges past the rules of GitHub. The yes covers the pipeline bugfix with an approval of each change; not the general pipeline, tools for agents, or pull requests without an approval. The secrets of CI of market-radar were read again: 0 secrets, 0 variables, 0 environments, workflows only read.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Each minimum control was checked against its test, and docs/admin/security-review.md says what was shown on the pilot and what only locally. The leak test, an approved change and the stop command were shown on the pilot in TASK-12.22 [Rehearsal on the pilot]. The owner approved the first real run on market-radar on 2026-12-26, for the pipeline bugfix. Not checked: that the mail about a changed rule arrives (TASK-12.16 [Protected paths], criterion 4).
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-26T11:05:06Z by @claude

> Which spending limit does the key of the pilot have at Mistral? Without one, set it first, for example 20 euros a month as for the baseline at Hetzner. It closes the last open part of criterion 1.

Answered 2026-12-26T11:33:18Z by @mstarch

> 30€, the owner said on 2026-12-26 through the coordinating session. The period is not known yet.

### Q2

Asked 2026-12-26T11:05:07Z by @claude

> Do you agree to a rehearsal on a small public test repository (TASK-12.22) before the first run on market-radar? Recommended: yes, with the next update of the pilot. It costs at most 4 euros for two runs.

Answered 2026-12-26T11:33:18Z by @mstarch

> Go ahead, the owner said on 2026-12-26 through the coordinating session, for at most 4 euros. Each step on the servers still needs its own yes.
<!-- SECTION:QUESTIONS:END -->
