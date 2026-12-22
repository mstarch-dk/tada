---
id: TASK-21.15
title: 'Clarification loop: await_input'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:37Z'
labels:
  - phase-2
  - intake
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-21.6
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67150
workflow_history:
  - at: '2026-12-22T07:39:37Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent that lacks information either guesses or fails. Plan v3 section 3.2 lets it ask: the run moves to needs_info, releases its sandbox, the requester is told, and the run resumes on an answer or is declined after a timeout. TASK-10 already gives a run new credentials after a wait for a person. The answer is untrusted text like the issue.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 An agent can end a step with questions, before or during the work, and the run moves to needs_info
- [ ] #2 While it waits, the run holds no sandbox and no credentials, shown in a test
- [ ] #3 The requester sees the questions in the command line
- [ ] #4 An answer resumes the run with new credentials, and no answer before the timeout makes the item declined
<!-- AC:END -->
