---
id: TASK-29.8
title: 'Backlog: closing notes and follow-ups from agents'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:42Z'
updated_date: '2026-12-23T13:21:36Z'
field_updated_at:
  status: '2026-12-23T13:21:36.473Z'
  assignee: '2026-12-23T12:48:00.061Z'
  content: '2026-12-23T13:21:36.473Z'
labels:
  - backlog
  - pipeline
dependencies:
  - TASK-29.7
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: medium
type: feature
ordinal: 81000
workflow_history:
  - at: '2026-12-22T20:42:42Z'
    status: To Do
  - at: '2026-12-23T12:48:00Z'
    from: To Do
    status: In Progress
  - at: '2026-12-23T13:21:36Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
What an agent learns is lost when its run ends, and work that it notices is at best a sentence in its last message. Later agents need the first, the product owner the second. A note is a kind of memory, so it can be poisoned (T25).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A run ends with a note: what was done, what was decided and why, and what was not checked
- [x] #2 The approver sees the note with the change, and other agents only after the approval
- [x] #3 A proposed follow-up is a draft with the relation discovered from; a run can make at most five
- [x] #4 Likely duplicates of a draft are shown
- [x] #5 An agent can change no other item
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration 00032 (only additions): the table run_notes with one closing note for each step of an agent, a function that hashes the three texts, triggers that end an approval when the change leaves staging and that delete notes nobody approved with their run, and agent_items with the approved notes in the result of an item. The view compares the hash, so a note that changed after the approval is hidden again.
2. internal/backlog: NoteAsAgent (only while the step works; the last one counts), ApproveNote for internal/promotion, ProposeAsAgent on top of Create (the five, the relation and the same proposal twice stay in Create, so the planner of 29.10 can use it), and Similar, which finds likely duplicates with the text search of Postgres.
3. internal/backlogtools: the tools note and propose. The step comes from the header X-Tada-Step. Catalog, agent and prompt of the implementer name them. An administrator approves both.
4. Deliver puts the note of the agent that made the change into the evidence, which is stored by its hash. The approval counts for that text. Without a note the page and tada review say so; the change can still be approved.
5. Pages, command line and export: the note with the change, approved notes and likely duplicates on the page of an item.
6. Tests: backlog-test for the rules, mcp-test and bugfix-test with a hostile agent, promotion-test for the approval, web-test for the pages.
7. Docs: README files, ADR-0038 note, T25, T30 and T31, user stories 8 and 9, architecture diagrams.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decided:
- The note is written with the tool backlog/note, so each of the three parts must be there. An incomplete one is refused while the agent can repair it.
- A run without a note does not fail, and its change can be approved. The approver sees that there is none; later agents get nothing. One note for each step; the one that counts is that of the agent whose change is delivered.
- The approval stores the hash of the text that the approver saw, and the database compares it at each reading. A rejection, an approval taken back and a closed pull request hide the note again.
- Notes are in a table of their own, not in the summary of the item, which belongs to people.
- The same title proposed again for the same item, also by a later run, gives the draft that exists and does not count.
- Duplicates are found by the text search of Postgres: the same words, not the same meaning.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
An agent leaves a closing note with the tool note. The approver sees it with the change, and later agents only while the approval of exactly this text holds. With the tool propose, a run makes at most five drafts with the relation discovered from. A draft shows likely duplicates. The planner (29.10) can use ProposeAsAgent.

Checked: make check on d04ee39 and 5d25684 (web, mcp, backlog, migrations, dev-e2e, promotion, bugfix). The hostile agent goes through the real agentgateway (TestBacklogWrites) and a real sandbox (TestMaliciousBacklog).

Not checked: kind-e2e and kill-test, which were only recommended. No paid model has written a note yet. The pages were tested by web-test, not looked at in a browser.

To use it, an administrator approves backlog/propose and backlog/note in each environment. The pilot does not have the tools for agents yet.
<!-- SECTION:FINAL_SUMMARY:END -->
