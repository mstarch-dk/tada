---
id: TASK-21.9
title: Reproducer agent and frozen reproduction test
status: To Do
assignee: []
created_date: '2026-12-22T07:39:33Z'
updated_date: '2026-12-23T20:38:53Z'
field_updated_at:
  content: '2026-12-23T20:38:53.948Z'
labels:
  - phase-2
  - gates
dependencies:
  - TASK-21.5
  - TASK-21.6
  - TASK-21.7
  - TASK-21.26
  - TASK-21.28
references:
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: low
type: feature
ordinal: 67090
workflow_history:
  - at: '2026-12-22T07:39:34Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
In phase 1 the same agent writes the failing test and the fix, so it can write a test that proves nothing for its own fix. Plan v3 wants a separate reproducer, from another model family where possible, whose test is frozen before the fix starts. The gate reproduction of ADR-0023 then checks the frozen test: it fails on the old code and passes on the new.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A reproducer step writes a failing test as a reproduction-test artifact before the implementer starts
- [ ] #2 The reproducer uses another model family than the implementer where the repository's data level allows it
- [ ] #3 A commit of the implementer that changes the frozen test is refused by tada and counts as a try
- [ ] #4 The gate requires that the frozen test fails on main and passes with the fix, shown on compose with the fake model
- [ ] #5 ADR-0023 has a note on the change
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22, ADR-0039: optional. The failing test stays required for a bug fix, a separate agent for it does not. Decide after 21.28 [Comparison].

2026-12-23: left phase 2 by decision of the owner. Decide after 21.28 [Comparison] whether it is built at all.
<!-- SECTION:NOTES:END -->
