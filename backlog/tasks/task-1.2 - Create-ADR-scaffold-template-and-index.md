---
id: TASK-1.2
title: Create ADR scaffold, template and index
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T07:57:00Z'
labels:
  - adr
  - docs
milestone: m-0
dependencies:
  - TASK-1.1
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: docs
ordinal: 3000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 0 produces about ten decisions that later phases depend on. They must be recorded in one consistent, discoverable format, or they will live only in chat history.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/adr/0000-template.md has sections: status, date, deciders, context, decision, consequences, alternatives considered, revisit trigger
- [x] #2 docs/adr/README.md is an index with the status values Proposed, Accepted, Superseded and Rejected
- [x] #3 make adr NEW="title" creates the next numbered ADR file from the template
- [x] #4 README states the rule: an accepted ADR that changes the plan must be reflected in a new plan version or a dated note in the plan
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. docs/adr/0000-template.md: status, date, deciders, context, decision, consequences, alternatives considered, revisit trigger.
2. scripts-free make adr NEW="title": a small shell script dev/new-adr.sh called by the Makefile. Next number = highest existing + 1, slugged filename, title and date filled in, status Proposed, index row appended. Refuses an empty title and never overwrites.
3. docs/adr/README.md: index table, status values, how to add and supersede, and the plan-sync rule. List the phase 0 decisions still to be written with their tasks, without reserving numbers.
4. Align the top-level README, which says plans are not updated, with the plan-sync rule.
5. Test the target in a temporary copy (numbering, awkward titles, empty title), then finalize and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
make adr tested in a temporary copy: first number 0001, next after a gap 0008 -> 0009, titles with quotes, pipes, ampersands and backslashes, empty and symbol-only titles rejected with exit 2, index rows inserted. ADRs live in docs/adr, not in backlog decision records. Go 1.27.5 is now installed in ~/.local/go at the user's request, so the local-Go gap noted in TASK-1.1 is closed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added docs/adr/0000-template.md with all required sections, an index README with status values and rules (including the plan-sync rule), and make adr NEW="title" backed by dev/new-adr.sh, which numbers the file, fills in title and date, and adds the index row. Corrected the top-level README, which contradicted the plan-sync rule. Tested in a temporary copy; no real ADRs created yet. Index status must be updated by hand when an ADR's status changes.
<!-- SECTION:FINAL_SUMMARY:END -->
