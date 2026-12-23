---
id: TASK-21.15
title: 'Clarification loop: await_input'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:37Z'
updated_date: '2026-12-23T20:38:51Z'
field_updated_at:
  content: '2026-12-23T20:38:51.320Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent that lacks information either guesses or fails. In the modes plan and manual the run waits for a person: after the plan, and in manual also at a question. In auto it never waits: the agent notes its assumption, or the run ends with its question (ADR-0040, 21.29 [Plan with the change]). This task builds the waiting itself; 30.4 [Modes] decides where it applies and has the page.

It is not the tool backlog/ask (29.6): that raises a request that a yes or a no answers, such as a new registry, and always ends the run. The answer here is text, and untrusted like the item. TASK-10 already gives a run new credentials after a wait for a person.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A run can wait after its plan, and at a question before or during the work; the item is then in needs_info. In auto a run never waits
- [ ] #2 While it waits, the run holds no sandbox, no credentials and no place among the runs, shown in a test
- [ ] #3 A person sees the plan and the questions on the command line, and can answer there
- [ ] #4 An answer resumes the run with new credentials, also after days; there is no time limit, and a plan is checked again if main moved
- [ ] #5 The threat model covers the answer as untrusted text
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22, ADR-0040: waits only in plan and manual, also after a plan. In auto the run ends with its question and the next item begins.

2026-12-23: the difference to backlog/ask and to 30.4 is written down. Priority high, because 30.4 needs it.
<!-- SECTION:NOTES:END -->
