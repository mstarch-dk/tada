---
id: TASK-56.1
title: 'Knowledge: the merge passes the closing note of a change on'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-28T16:20:54Z'
updated_date: '2027-01-01T14:23:36Z'
field_updated_at:
  status: '2027-01-01T14:23:36.568Z'
  assignee: '2026-12-31T13:42:17.575Z'
  content: '2027-01-01T13:27:33.208Z'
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
  - at: '2026-12-31T13:42:17Z'
    from: To Do
    status: In Progress
  - at: '2026-12-31T13:42:19Z'
    checked: {ac: [1]}
  - at: '2027-01-01T13:27:33Z'
    checked: {ac: [2, 3, 4, 5, 6, 7, 8]}
  - at: '2027-01-01T14:23:36Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
In a repository that works without an approval, a closing note never reaches another agent: only the approval in tada shows it (ApproveNote in internal/backlog/note.go), and there is none. So the way of working that is meant for the night collects no knowledge.

The owner decided on 2026-12-31 that nobody accepts notes one by one, because they would mostly stay unused. The pull request shows the closing note in full, and the merge passes exactly that text on. Later agents get it as an unchecked claim. An approver can hide a note, and a revert hides it (threats T25 and T31).

As with the backlog of tada itself, a later agent can trace earlier notes through the links of its item: it gets the linked items at its start and reads them with its tools.

It changes ADR-0038, points 2 and 3 of "What tada's agents get".
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has accepted the changed text of ADR-0038
- [x] #2 The pull request shows the closing note in full, marked as unchecked text of an agent. A note that cannot be shown in full, or that looks like it has a secret, is not passed on, and the pull request says so
- [x] #3 After the merge, later agents get exactly the text that was shown, at the start of a run and through the tools, marked as an unchecked claim. Before the merge they get nothing, unless a person approved the change in tada
- [x] #4 A revert of the change hides the note, as a rejection and a closed pull request do today. This also holds for approved notes
- [x] #5 An approver can list the notes that were passed on, and hide one or show it again with a command. An assistant and a run are refused, and the audit log has who did it
- [x] #6 In a public repository, a note of an item that is not marked as public stays hidden from agents and off the pull request
- [x] #7 At its start, a run gets the numbers and titles of the items that its item is linked to, with a word on which have a note, and the prompts tell its agents to read those that matter
- [x] #8 Threats T25 and T31, docs/admin/unattended.md and the guide say how it works now, and make backlog-test and make promotion-test cover the points above
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration: run_notes gets the text that the pull request showed, when it was passed on, whether its change was reverted, and who hid it. One view, passed_notes, decides which notes agents get. agent_items uses it. A trigger copies a revert.
2. internal/promotion: the worker cleans and scans the closing note with the other texts for the pull request. pullRequest and the comment of a follow-up show it at the end, or say why not. The keeper records what was shown, and the merge passes on the notes of all runs of the pull request.
3. internal/backlog, API and command line: tada note list, hide and show, for an approver.
4. ForStart lists the linked items, and the prompts name them.
5. Threats, docs, guide, diagrams and tests.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The pull request shows the closing note of the agent in full, and the merge passes exactly that text on to later agents as an unchecked claim. An approval in tada still does so before the merge. The view passed_notes (migration 00064) decides which notes agents get. A revert hides a note, an approver hides or shows one with tada note list, hide and unhide, and in a public repository a note of an item without the mark public stays hidden. At its start, a run gets a list of the items that its own is linked to, and the prompts tell agents to read those that matter.

Evidence: make check passed on abedaf2a. TestClosingInThePull (2), TestNotePassedOn and TestWithoutApproval (3, 6), TestOutcomes (4, 6), TestNoteCommands and TestClosingNote (5), TestLinkedItems (7).

Left over: who merges without reading a note can pass a hostile one on (T31). Not tried with a real model. kind-e2e and kill-test were skipped for the consolidated test. 56.2 (notes on the page Waiting for me) has lost its first purpose, because no note waits any more, so the owner decides about it.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-28T16:21:04Z by @claude

> May a person accept a note without having looked at the change itself? Recommended: yes, for merged changes, with the note shown in full. Otherwise the notes of unattended work stay unused.

Answered 2026-12-31T13:20:32Z by @mstarch

> Yes. The owner decided on 2026-12-31 to go further: the merge itself passes the note on, if the pull request showed it in full and marked as unchecked text of an agent. No separate step by a person. This replaces the rule in the description that a merge alone must not count.

### Q2

Asked 2026-12-28T16:21:05Z by @claude

> Is the role approver needed to accept a note, or is operator enough? Recommended: approver, as for an approval today, because the text reaches every later run.

Answered 2026-12-31T13:20:34Z by @mstarch

> Nobody has to accept a note, so no role is needed for that. An approver can hide a note at any time, and the audit log says who did.
<!-- SECTION:QUESTIONS:END -->
