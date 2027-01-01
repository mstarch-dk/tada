---
id: TASK-56.2
title: 'Knowledge: notes that wait are on the page Waiting for me'
status: To Do
assignee: []
created_date: '2026-12-28T16:20:55Z'
updated_date: '2027-01-01T15:38:28Z'
field_updated_at:
  content: '2027-01-01T15:38:28.795Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-56.1
references:
  - docs/research/agent-orchestration.md
  - docs/guide/runs.md
  - web/src/waiting.tsx
parent_task_id: TASK-56
priority: medium
type: feature
ordinal: 149000
workflow_history:
  - at: '2026-12-28T16:20:57Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
After a night, up to ten merged changes can each have a note. If a person has to look for them with a command, nobody will, and the notes stay unused. They belong where a person already looks for what waits. Accepting several at once saves time, but must not turn into a click without reading: that would be the careless approval of threat T26.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The page Waiting for me lists the notes that wait, each with its full text, its item and a link to the merged pull request
- [ ] #2 A person chooses the notes one by one and accepts the chosen ones together; there is no choice for all
- [ ] #3 A note that changed or was hidden meanwhile is refused, and the others are still accepted
- [ ] #4 The text is marked as written by an agent and shown as plain text, with hidden characters visible
- [ ] #5 Notes that wait do not hold back anything and are listed after decisions that do
- [ ] #6 The guide describes it, and tests of the page cover it
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2027-01-01: archived, declined by the owner. It was written for notes that wait for the yes of a person. Since 56.1 [The merge passes notes on] the merge passes a note on, so none waits. To look at notes and hide them, there are tada note list, hide and unhide.
<!-- SECTION:NOTES:END -->
