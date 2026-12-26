---
id: TASK-45
title: tada warns a person who writes a secret into an item or an answer
status: To Do
assignee: []
created_date: '2026-12-26T11:02:30Z'
labels:
  - security
  - backlog
dependencies: []
references:
  - docs/threat-model.md
priority: low
type: feature
ordinal: 131000
workflow_history:
  - at: '2026-12-26T11:02:30Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threats T13 and T30. tada removes secrets with a known form from what agents write and from transcripts, but not from what a person types: an item, a comment or the answer to a question of an agent. That text goes to the agent and the provider of the model as it is, and stays in the database.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Text of a person with a secret of a known form is not stored until the person confirms it or takes it out
- [ ] #2 This holds for the pages, the command line and the assistant of a person, and an assistant cannot confirm
- [ ] #3 The secret itself is in no log and no error message
<!-- AC:END -->
