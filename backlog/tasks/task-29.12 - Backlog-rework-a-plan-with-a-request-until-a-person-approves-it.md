---
id: TASK-29.12
title: 'Backlog: rework a plan with a request until a person approves it'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T15:21:03Z'
updated_date: '2026-12-23T17:27:03Z'
field_updated_at:
  status: '2026-12-23T17:27:03.545Z'
  assignee: '2026-12-23T16:17:25.324Z'
  content: '2026-12-23T17:27:03.545Z'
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
  - at: '2026-12-23T17:27:03Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]}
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
- [x] #1 A person starts a rework of an unapproved plan with a request, as text or a file, and can repeat it any number of times; an assistant or an agent cannot start one
- [x] #2 The agent sees the specification, the plan with its faults, the request and the earlier rounds
- [x] #3 The agent can add, change, remove and reorder items, and the changes apply to the drafts of the plan
- [x] #4 A removed item is declined with a reason, so nothing disappears
- [x] #5 Every round is in the history, and a person sees what it changed
- [x] #6 Code finds the faults again after each round, and they stand first as in 29.10
- [x] #7 A person approves the plan, never an assistant or an agent; after that no agent can change it
- [x] #8 The agent of a rework can change only drafts of that one plan: no released, started or finished item, and nothing else in the backlog; a test with a hostile agent and a hostile request proves it
- [x] #9 A changed specification can be the reason for a rework, and the faults count for its new text
- [x] #10 ADR-0038 and the threat model describe the exception to criterion 5 of 29.8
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decided while building:
- Plans from before migration 00034 are not converted. tada reads them from their texts at their first use.
- When a round ends midway, its finished steps stay, and the page says that it did not end normally.
- A first plan can grow beyond one call with the same steps.
- Approving is only possible on the pages, and only for the versions that the person saw.
- An item whose text an agent changed is hidden from other agents until a person decides about it after that.
- A draft that a person adds belongs to the plan. A step that would close a circle is refused as a whole.
- The specification keeps its mark that it needs a person after a run or an approval.
- On the wish of the owner, the arguments of one tool call can have 256 KiB instead of 64 KiB, and MAX_ARGUMENT_BYTES of mcp-gateway sets another number. agentgateway itself reads at most 2 MiB of a request.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A person sends an agent to change an unapproved plan with tada rework, as often as they want, and approves the plan on its page. The agent changes only the drafts of that plan, in small steps, and loses its rights at the approval. Pull request: https://github.com/mstarch-dk/tada/pull/109

Checks: make check on 30792ab failed in backlog-test, promotion-test and bugfix-test. The cause of the first two was mostly a fault in migration 00034: agents no longer saw approved closing notes. c22de6e corrects it, and also two tests. After it, backlog-test, migrations-test, mcp-test, promotion-test, bugfix-test, lint and the unit tests passed. dev-e2e and kind-e2e passed on 30792ab and were not run again. kill-test was not run.

Risks: only tried with scripted models. An administrator has to approve five new tools in each installation before a rework works.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-23T16:17:50Z by @claude

> Are the three assumptions in the description right?

Answered 2026-12-23T16:17:50Z by owner

> The owner on 2026-12-23: agreed. (1) Approving a plan makes its drafts ready, and releasing stays a decision of its own. (2) The agent may change items that a person has edited, and the overview of the round marks them. (3) The refusal to plan the same specification twice points to the rework.
<!-- SECTION:QUESTIONS:END -->
