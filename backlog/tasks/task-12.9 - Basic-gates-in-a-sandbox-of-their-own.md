---
id: TASK-12.9
title: Basic gates in a sandbox of their own
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
labels:
  - phase-1
  - gates
  - security
milestone: m-1
dependencies:
  - TASK-12.2
  - TASK-12.8
references:
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 50000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A result that comes from the agent's own sandbox proves nothing (threat T18). Which gates phase 1 runs is not decided yet (docs/architecture/pipeline.md). The full set and the independent reviewer are phase 2, so the approver must be able to see what was not checked: in the baseline, three of twelve patches were wrong although every test passed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 It is recorded which gates phase 1 runs and how many tries the agent gets
- [ ] #2 Build, tests, lint and secret scan run in a new sandbox, from the committed tree and the trusted environment
- [ ] #3 For a bug fix, a new test fails before the change and passes after it
- [ ] #4 Known failures of main are recorded before the run and are told apart from new ones; a test that is missing from the report is a failure
- [ ] #5 A patch that touches a protected path or a refused kind of file is stopped
- [ ] #6 Fixtures that skip a test, write a false report or delete a test fail their gate
- [ ] #7 Each result is stored with its evidence and tree hash, and lists what was not checked
<!-- AC:END -->
