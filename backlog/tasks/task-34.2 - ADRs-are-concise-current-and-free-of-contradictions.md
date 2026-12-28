---
id: TASK-34.2
title: ADRs are concise, current and free of contradictions
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-28T09:07:39Z'
labels:
  - architecture
  - adr
dependencies: []
references:
  - docs/adr/README.md
parent_task_id: TASK-34
priority: medium
type: docs
ordinal: 147000
workflow_history:
  - at: '2026-12-28T09:07:39Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner reviewed the state of the ADRs on 2026-12-28. Changes had gone in as 132 dated notes below decisions that were never rewritten, so main text and notes often say the opposite, ADR-0022 is missing from the index, and built decisions have the status Proposed. The owner decided: ADRs are rewritten in place, are concise and show the state of the system, every change to one needs the owner's acceptance first, and overlapping ones are merged.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The rules say that ADRs are concise, current, and changed only after the owner accepted it
- [ ] #2 Overlapping ADRs are merged, and a table says where each retired number went
- [ ] #3 No ADR has a dated note or contradicts another ADR or the code
- [ ] #4 A test compares the index with the files and finds dated notes and unknown ADR numbers
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Accepted by the owner on 2026-12-28.
1. Pull request 1: rules, template, index, the first part of the test
2. Pull request 2: merges (0001, 0002, 0011, 0014, 0017, 0023, 0028, 0041, 0042 are retired), two new ADRs out of 0038, rewrites, references, the rest of the test
3. Pull request 3: statuses that the owner confirmed, see TASK-34.1
<!-- SECTION:PLAN:END -->
