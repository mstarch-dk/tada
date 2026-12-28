---
id: TASK-34.2
title: ADRs are concise, current and free of contradictions
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-28T09:07:39Z'
updated_date: '2026-12-28T10:54:28Z'
field_updated_at:
  content: '2026-12-28T10:54:28.697Z'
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
  - at: '2026-12-28T09:31:06Z'
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner reviewed the state of the ADRs on 2026-12-28. Changes had gone in as 132 dated notes below decisions that were never rewritten, so main text and notes often say the opposite, ADR-0022 is missing from the index, and built decisions have the status Proposed. The owner decided: ADRs are rewritten in place, are concise and show the state of the system, every change to one needs the owner's acceptance first, and overlapping ones are merged.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The rules say that ADRs are concise, current, and changed only after the owner accepted it
- [x] #2 Overlapping ADRs are merged, and a table says where each retired number went
- [x] #3 No ADR has a dated note or contradicts another ADR or the code
- [x] #4 A test compares the index with the files and finds dated notes and unknown ADR numbers
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Accepted by the owner on 2026-12-28.
1. Pull request 1: rules, template, index, the first part of the test
2. Pull request 2: merges (0001, 0002, 0011, 0014, 0017, 0023, 0028, 0041, 0042 are retired), two new ADRs out of 0038, rewrites, references, the rest of the test
3. Pull request 3: statuses that the owner confirmed, see TASK-34.1
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-28, pull request 193: 42 ADRs remain. Two independent readings compared them with the code and with the old text; what they found is corrected. Open for the owner: whether internal/promotion and internal/review go on the list of protected paths of tada itself (ADR-0016), and whether the idea of pull_package in ADR-0021 is dropped. Left: pull request 3 with the statuses.

2026-12-28: the owner accepted the 14 ADRs before pull request 193 was merged, so their statuses are in it and there is no third pull request.

2026-12-28: the owner dropped the idea of the tool pull_package. ADR-0021 has it as a rejected alternative.
<!-- SECTION:NOTES:END -->
