---
id: TASK-21.14
title: 'Check before the release: ready, refused, cost'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:36Z'
updated_date: '2026-12-23T20:39:13Z'
field_updated_at:
  content: '2026-12-23T20:39:13.353Z'
labels:
  - phase-2
  - intake
milestone: m-2
dependencies:
  - TASK-29.6
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/threat-model.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - internal/backlog/release.go
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67140
workflow_history:
  - at: '2026-12-22T07:39:37Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A person releases items on a page (29.6), and alone judges whether a text is clear and what it will cost. Work of a refused type is only stopped by the gate on the changed files, after an agent was paid for it. This task adds what fixed rules can say before the release.

The rest of the intake of plan v3, section 3.1, exists or has its place, so there is no requirements-analyst here: 29.10 [Planner] splits, 31.7 [Agent proposes criteria] proposes criteria, 29.8 [Follow-ups] finds likely duplicates, and the release itself is the confirmation by a person.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The preview of a release names what is missing: a description, a type, and criteria for a small feature; without these the item cannot be released
- [ ] #2 Work of a refused type of ADR-0006 is recognised by fixed rules before an agent costs money, and shown with its fixed message; a person can say that the rule is wrong
- [ ] #3 The preview shows an estimate of the cost for all chosen items, from earlier runs of that type and model, against the limits; without data it says so
- [ ] #4 Likely duplicates, which drafts show already, are also in the preview
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: made smaller, because TASK-29 built the drafts, the duplicates, the split and the release by a person. The analyst agent and the state draft for each new item are dropped.
<!-- SECTION:NOTES:END -->
