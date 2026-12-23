---
id: TASK-33
title: Limits that fit together and tell when they are reached (epic)
status: To Do
assignee: []
created_date: '2026-12-23T18:39:16Z'
updated_date: '2026-12-23T18:39:48Z'
field_updated_at:
  content: '2026-12-23T18:39:48.584Z'
labels:
  - limits
  - epic
dependencies: []
references:
  - docs/limits/README.md
  - docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md
priority: medium
type: feature
ordinal: 102000
workflow_history:
  - at: '2026-12-23T18:39:16Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The map of limits (TASK-32 [Map of limits], docs/limits/README.md) lists 189 limits. Many are fine alone but do not fit together: a run is paid for and its result then refused, one limit gives up while the one before it still works, or something is cut and nobody learns it. The owner decided on 2026-12-23 to collect the work on limits here, beginning with the four candidates that can cost money, lose work or mislead an agent.

Principles for each change, proposed by the assistant after the owner objected to arbitrary limits:
- A limit protects money, safety, access or stability. A judgement about quality is a remark to a person and not a refusal.
- No limit without a reason that is written down.

The map comes from reading code and documents, and no limit was triggered. So each task first shows the problem with a test or a measurement, and says so if it does not exist.

The other candidates stay in the section Candidates to revise of the map, until somebody decides to make a task of them. One is decided already and not built: a run that costs 1 euro pauses its repository, although it may cost 2 (ADR-0040).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each sub-task is done, or declined with a reason
- [ ] #2 The map of limits shows the new values and paths, and its test passes
- [ ] #3 Each other candidate of the map has a decision: a task, or left as it is with a reason
<!-- AC:END -->
