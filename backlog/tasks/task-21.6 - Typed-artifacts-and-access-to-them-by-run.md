---
id: TASK-21.6
title: Typed artifacts, and access to them by run
status: To Do
assignee: []
created_date: '2026-12-22T07:39:31Z'
labels:
  - phase-2
  - definitions
  - security
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67060
workflow_history:
  - at: '2026-12-22T07:39:32Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Steps of phase 2 hand work to each other: a plan, a reproduction test, a diff, review findings, gate results, questions. Plan v3 section 8.2 wants typed, schema-versioned, immutable artifacts as the only handoff, and steps that read only their declared inputs. The table artifacts exists, but no run can read one yet, which is why criterion 1 of TASK-10 is still open for artifacts. Output of one agent is untrusted input to the next, so the taint must travel with it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Artifact types plan, reproduction-test, diff, review-findings, gate-results and questions have JSON Schemas with a version, and a write that does not match is refused
- [ ] #2 An artifact cannot be changed after it is written
- [ ] #3 A step reads only the artifacts that its definition declares as input
- [ ] #4 Each artifact says whether it comes from untrusted content, and a step that reads it inherits that
- [ ] #5 With the token of run A, an artifact of run B is refused; this closes criterion 1 of TASK-10
<!-- AC:END -->
