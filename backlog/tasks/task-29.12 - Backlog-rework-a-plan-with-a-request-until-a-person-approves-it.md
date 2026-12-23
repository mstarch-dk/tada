---
id: TASK-29.12
title: 'Backlog: rework a plan with a request until a person approves it'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T15:21:03Z'
updated_date: '2026-12-23T16:17:51Z'
field_updated_at:
  status: '2026-12-23T16:17:25.324Z'
  assignee: '2026-12-23T16:17:25.324Z'
  content: '2026-12-23T16:17:51.164Z'
labels:
  - backlog
  - pipeline
dependencies:
  - TASK-29.10
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
  - docs/threat-model.md
parent_task_id: TASK-29
priority: high
type: feature
ordinal: 101000
workflow_history:
  - at: '2026-12-23T15:21:03Z'
    status: To Do
  - at: '2026-12-23T16:17:25Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner on 2026-12-23: "the plan (however incomplete) should be made by the planning agent in draft mode. if it is faulty, incomplete, too extensive, or something else, a subsequent agent should be allowed to be incrementally modified (tasks added, changed, removed, reordered) based on a followup specification/request. this can go on multiple times until the plan is approved."

TASK-29.10 [Planner] did the first half: a plan is stored with its faults, and nothing is released. This task is the second half. A person sends an agent to change an unapproved plan with a request, as text or a file. The same way serves a specification that has changed (last point of story 4).

The agent sees the specification, the plan with its faults, the request and the earlier rounds. Its changes apply to the drafts directly.

Exception, decided by the owner on 2026-12-23: criterion 5 of TASK-29.8 [Closing notes and follow-ups] says that an agent can change no other item. The agent of a rework may change the drafts of that one plan, and only until the plan is approved.

Known from 29.10: the faults are only text at the top of the epic and the items. To find them again after a round, tada has to store what each item covers, its type of work and its estimate of lines.

Assumptions, NOT words of the owner. Confirm them before building:
- Approving a plan makes its drafts ready. Releasing stays a decision of its own.
- The agent may change items that a person has edited, but the overview of the round marks them.
- The refusal to plan the same specification twice points to the rework.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A person starts a rework of an unapproved plan with a request, as text or a file, and can repeat it any number of times; an assistant or an agent cannot start one
- [ ] #2 The agent sees the specification, the plan with its faults, the request and the earlier rounds
- [ ] #3 The agent can add, change, remove and reorder items, and the changes apply to the drafts of the plan
- [ ] #4 A removed item is declined with a reason, so nothing disappears
- [ ] #5 Every round is in the history, and a person sees what it changed
- [ ] #6 Code finds the faults again after each round, and they stand first as in 29.10
- [ ] #7 A person approves the plan, never an assistant or an agent; after that no agent can change it
- [ ] #8 The agent of a rework can change only drafts of that one plan: no released, started or finished item, and nothing else in the backlog; a test with a hostile agent and a hostile request proves it
- [ ] #9 A changed specification can be the reason for a rework, and the faults count for its new text
- [ ] #10 ADR-0038 and the threat model describe the exception to criterion 5 of 29.8
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A round is a run on the specification with a pipeline of its own, rework. A person starts it with tada rework, a request (text or file) and perhaps a new text of the specification. The run is tied to its plan in the database, so no argument of the agent names a plan.
2. Migration 00034, only additions: what an item covers, its type of work, its estimate and its place in work_items.planned (so the history has it); the tables plans (text of the specification, what is not covered, faults, approval) and plan_rounds (request, who, how the run ended). A plan from before it, also one that an older worker stores after it, is read from its texts at its first round, so nothing has to be converted.
3. internal/backlog: small steps for the agent (show, add, change, remove, about), each in one transaction with the faults found again. Each step checks again that the plan is a draft that nobody approved, and that no person changed the item since the agent read it. Approving is for a person, on the versions that they saw.
4. The planner may use add and change for its own plan too, so that a first plan can be larger than one call.
5. A changed specification: parts with the same text keep their items, and new ones count as forgotten.
6. Pages: the plan with its faults, its items and what each round changed, and the button to approve. Text only as text.
7. Tests: rules and storage (backlog-test), real gateway (mcp-test), hostile agent and request with parallel calls in a sandbox (bugfix-test), OpenHands with the fake model on compose (dev-e2e), pages (web-test).
8. ADR-0038, threat model, user stories, diagrams, README files.
<!-- SECTION:PLAN:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-23T16:17:50Z by @claude

> Are the three assumptions in the description right?

Answered 2026-12-23T16:17:50Z by owner

> The owner on 2026-12-23: agreed. (1) Approving a plan makes its drafts ready, and releasing stays a decision of its own. (2) The agent may change items that a person has edited, and the overview of the round marks them. (3) The refusal to plan the same specification twice points to the rework.
<!-- SECTION:QUESTIONS:END -->
