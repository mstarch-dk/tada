---
id: TASK-21.29
title: Plan that an agent leaves with its change
status: To Do
assignee: []
created_date: '2026-12-23T20:38:46Z'
labels:
  - phase-2
  - definitions
milestone: m-2
dependencies:
  - TASK-21.26
references:
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0041-steps-hand-over-typed-artifacts-and-budgets-only-lower-limits.md
  - internal/bugfix/pipeline.go
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 109000
workflow_history:
  - at: '2026-12-23T20:38:47Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0039 lets the agent choose how it works and say so in a plan, which it leaves together with the change. Four tasks rely on that plan: 21.8 [Test integrity], 21.16 [Acceptance traceability], 21.27 [Checks by type] and 21.23 [General pipeline]. Nothing makes it yet: supportedAgent in internal/bugfix/pipeline.go takes only a diff from an agent, and the schema plan.v1 has only steps and risks.

This is the plan of one change. The plan of 29.10 [Planner], which cuts a specification into items, is something else.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 An agent step can leave a plan and a diff together, and both are stored as artifacts before the step ends
- [ ] #2 Version 2 of the artifact plan has the types of work, how each criterion is shown (by which test, or not shown), the assumptions, each existing test that changes with its criterion, and what was not done
- [ ] #3 A run can also end with a question, with a proposal to split (drafts, with the tool of 29.8), or with nothing to do and the reason; the item then goes to the state that ADR-0039 names
- [ ] #4 A missing or malformed plan never takes a check away, shown with a hostile plan
- [ ] #5 Each version of the plan and each assumption is kept with its time, so that TASK-30.5 can show them later
- [ ] #6 It runs with the fake model on compose
<!-- AC:END -->
