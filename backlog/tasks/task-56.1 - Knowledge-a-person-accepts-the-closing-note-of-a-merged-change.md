---
id: TASK-56.1
title: 'Knowledge: a person accepts the closing note of a merged change'
status: To Do
assignee: []
created_date: '2026-12-28T16:20:54Z'
updated_date: '2026-12-28T16:21:05Z'
field_updated_at:
  content: '2026-12-28T16:21:05.710Z'
labels:
  - backlog
  - security
dependencies: []
references:
  - docs/research/agent-orchestration.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - internal/backlog/note.go
  - docs/admin/unattended.md
parent_task_id: TASK-56
priority: medium
type: feature
ordinal: 148000
workflow_history:
  - at: '2026-12-28T16:20:55Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
In a repository that works without an approval, a closing note never reaches another agent: only the approval in tada shows it (ApproveNote in internal/backlog/note.go), and there is none. So the way of working that is meant for the night collects no knowledge. An unaccepted note is also deleted with its run, after 180 days without use.

The merge on GitHub alone must not count. Whoever merges has perhaps not read the note, and a hostile note reaches every later run (threats T25 and T31). So accepting is a decision of its own about exactly the text that the person saw, as with an approval. This task has the rule, the API and the command line; the page is the next one.

It changes ADR-0038, point 3 of "What tada's agents get", so the owner accepts the new text before the code.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has accepted the changed text of ADR-0038
- [ ] #2 An approver can list the notes of merged changes that nobody has accepted, and accept or refuse each one with a command that shows its full text first
- [ ] #3 Only the accepted text reaches later agents, at the start of a run and through the tools; a merge alone shows nothing
- [ ] #4 A revert of the change hides the note again, as a rejection and a closed pull request do today
- [ ] #5 An assistant and a run are refused, and the audit log has who accepted or refused which note
- [ ] #6 In a public repository, a note of an item that is not marked as public stays hidden from agents
- [ ] #7 Threats T25 and T31, docs/admin/unattended.md and the guide say how it works now, and make backlog-test covers the points above
<!-- AC:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-28T16:21:04Z by @claude

> May a person accept a note without having looked at the change itself? Recommended: yes, for merged changes, with the note shown in full. Otherwise the notes of unattended work stay unused.

### Q2

Asked 2026-12-28T16:21:05Z by @claude

> Is the role approver needed to accept a note, or is operator enough? Recommended: approver, as for an approval today, because the text reaches every later run.
<!-- SECTION:QUESTIONS:END -->
