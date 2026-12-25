---
id: TASK-21.15
title: 'Clarification loop: await_input'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:37Z'
updated_date: '2026-12-25T08:42:35Z'
field_updated_at:
  status: '2026-12-25T08:42:35.386Z'
  assignee: '2026-12-24T21:46:09.238Z'
  content: '2026-12-25T08:42:35.386Z'
labels:
  - phase-2
  - intake
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-21.6
  - TASK-21.29
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67150
workflow_history:
  - at: '2026-12-22T07:39:37Z'
    status: To Do
  - at: '2026-12-24T21:46:09Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T08:42:35Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent that lacks information either guesses or fails. In the modes plan and manual the run waits for a person: after the plan, and in manual also at a question. In auto it never waits: the agent notes its assumption, or the run ends with its question (ADR-0040, 21.29 [Plan with the change]). This task builds the waiting itself; 30.4 [Modes] decides where it applies and has the page.

It is not the tool backlog/ask (29.6): that raises a request that a yes or a no answers, such as a new registry, and always ends the run. The answer here is text, and untrusted like the item. TASK-10 already gives a run new credentials after a wait for a person.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A run can wait after its plan, and at a question before or during the work; the item is then in needs_info. In auto a run never waits
- [x] #2 While it waits, the run holds no sandbox, no credentials and no place among the runs, shown in a test
- [x] #3 A person sees the plan and the questions on the command line, and can answer there
- [x] #4 An answer resumes the run with new credentials, also after days; there is no time limit, and a plan is checked again if main moved
- [x] #5 The threat model covers the answer as untrusted text
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. The step await_input goes into bugfix.yaml after the agent; internal/interpreter has its order already. Where it is stays the same for every run. The column runs.waits (never, plan, questions; never by default) says whether the run really waits there. It is read at each waiting point, so 30.4 [Modes] only has to set it. StartRun and tada run take it as an option.
2. Waiting: one transaction sets the run to waiting, takes its place among the runs back (admitted_at), stores a row in run_waits, and moves the item to needs_info with the questions on it. The credentials end. The workflow sleeps on a signal, so nothing works and no time limit runs.
3. A run that has to plan first gets that instruction, and ends its step with the plan instead of a change.
4. RunService.AnswerRun: only a person, with the version of the item that they read. The answers are fixed for the agent, the run joins the queue, and the normal admission (pauses, limits, rights of now) lets it go on. The worker wakes the workflow, also after a stop.
5. Going on: a new time limit, the newest staging and snapshot, the branch brought up to date, a new baseline if something moved, and the agent is told to check its plan.
6. Answers on an item are also in the text of the next run, for the mode auto.
7. tada show, follow, status and a new command tada answer.
8. Tests: workflow with fakes and a recorded history, rules in Postgres, real worker with a restart in the wait and a moved main.
9. Docs, diagram, threat model, notes in ADR-0030, 0032, 0040.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22, ADR-0040: waits only in plan and manual, also after a plan. In auto the run ends with its question and the next item begins.

2026-12-23: the difference to backlog/ask and to 30.4 is written down. Priority high, because 30.4 needs it.

2026-12-25: go for a plan is on the command line until 30.4 [Modes] has the page (note in ADR-0040). A plain yes is no steering, any text is. In plan, a question during the work ends the run unless main moved. A run takes nine answers in one try. The end-to-end test found that an answered run was never woken: the Temporal client hides an existing workflow by default.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A run can wait for a person after its plan or at a question (tada start --wait plan|questions, tada answer); never by default. While it waits it has no sandbox, credentials, place or time limit, and its item is in needs_info. The answer lets a new agent go on with new credentials; if staging moved, the branch comes forward, the baseline runs again and the agent must check its plan. Answers are untrusted text (threat model T30, T22). Agents also read answered questions of their item now. runs.waits is one column that 30.4 [Modes] can set. Evidence: make check with kill-test passed on 83b5f25; after the merge of 21.8 the affected end-to-end tests passed on d98d80e. Waiting over days was not tried in real time: the workflow test skips 40 days, and no timer runs. Skipped: kind-e2e.
<!-- SECTION:FINAL_SUMMARY:END -->
