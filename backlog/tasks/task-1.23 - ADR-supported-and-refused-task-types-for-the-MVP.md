---
id: TASK-1.23
title: 'ADR: supported and refused task types for the MVP'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T19:48:00Z'
labels:
  - adr
  - scope
milestone: m-0
dependencies:
  - TASK-1.2
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 24000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Some work (database migrations, infrastructure apply, multi-repo changes, UI needing visual checks, security-sensitive code) needs gates that do not exist at MVP. Explicit refusal beats silent poor results.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A table lists supported types (bug fix, small feature, test addition, behaviour-preserving refactor, dependency upgrade) and refused types, with a reason for each refusal
- [x] #2 Refusal message text for the requester is drafted for each refused type
- [x] #3 Criteria for adding a type later are defined (required gates, eval coverage)
- [x] #4 Status is Accepted with the owner as decider
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Take the scope from plan v3 section 3.3 and the reviews; check it against the threat model and ADR-0004/0005.
2. Write ADR-0006: supported types with conditions and phase, refused types with reason and path signals, message text per refused type, enforcement, criteria for adding a type.
3. Present it to the owner. On acceptance: set the status, update the index and add a dated note to plan v3 section 3.3 in the same commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
ADR-0006 is written with status Proposed. Open: the owner's acceptance (AC 4), then the note in plan v3 section 3.3. To look at: three limits stricter than the plan (R1, R2, R5), and the starting values 400 changed lines, 20 cases and 3 runs, which are proposals and not measured.

2026-12-18: the owner accepted ADR-0006 as written. Plan v3 section 3.3 has the note.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0006 (Accepted) lists five supported task types with a checkable condition each, and refuses everything else, with a reason and a fixed message per refused type. It is checked on the request and on the changed files. It also defines what a new type needs. Plan v3 section 3.3 notes the three stricter limits. The size limit and the evaluation numbers are starting values, to be set again after the baseline of phase 0.5. The gate on changed paths is phase 2 work.
<!-- SECTION:FINAL_SUMMARY:END -->
