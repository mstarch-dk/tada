---
id: TASK-21.5
title: PipelineInterpreter on Temporal
status: To Do
assignee: []
created_date: '2026-12-22T07:39:31Z'
labels:
  - phase-2
  - definitions
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - plans/01-platform-plan-v3.md
  - internal/bugfix/README.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67050
workflow_history:
  - at: '2026-12-22T07:39:31Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Definitions are worth nothing until something runs them. The interpreter replaces the fixed order in internal/bugfix/workflow.go with one that reads a pipeline definition, and must keep the rules of plan v3 section 12: references instead of payloads, a child workflow or one heartbeating activity per agent step, continue-as-new for long loops, versioned interpreter code and replay tests against recorded histories. Runs under way must not break. Until 21.4 [platform-config] exists, definitions come from embedded files.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The interpreter runs the steps agent, loop_until, gate and human_approval from a pipeline definition; await_input, promote and pr_followup have a place to plug in
- [ ] #2 Each agent step is a child workflow, and workflows carry only references
- [ ] #3 The recorded histories in internal/bugfix/testdata still replay, or a change is versioned with workflow.GetVersion
- [ ] #4 The bug-fix definition passes make bugfix-test and the e2e on compose and kind with the same results as the fixed flow
- [ ] #5 A loop longer than its limit continues as new, shown in a test with the Temporal test suite
<!-- AC:END -->
