---
id: TASK-59
title: >-
  The page of a change blames the agent for a missing note that it could not
  write
status: To Do
assignee: []
created_date: '2026-12-29T07:54:54Z'
labels:
  - pilot
milestone: m-2
dependencies: []
references:
  - cmd/tada/change.go
  - definitions/prompts/implementer.yaml
priority: low
type: bug
ordinal: 157000
workflow_history:
  - at: '2026-12-29T07:54:54Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in the first real run, 12.21 [First real bug fix by tada]. The approver reads 'THERE IS NONE. The agent did not write down what it decided and what it did not check'. On the pilot no tool is approved, so the agent had no backlog_note, and its prompt asks for a note only if it has that tool. The approver takes it for a fault of the agent. Look at the page of the run too, not only at tada review.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Where the agent of the run had no tool for the note, tada review and the page of the run say that, and do not blame the agent
- [ ] #2 Where it had the tool and wrote nothing, the text of today stays
<!-- AC:END -->
