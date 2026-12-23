---
id: TASK-29.10
title: 'Backlog: planner that turns a specification into drafts'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:43Z'
updated_date: '2026-12-23T15:42:46Z'
field_updated_at:
  status: '2026-12-23T14:44:24.999Z'
  assignee: '2026-12-23T13:56:09.335Z'
  content: '2026-12-23T15:42:46.477Z'
labels:
  - backlog
  - intake
dependencies:
  - TASK-29.7
  - TASK-29.8
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: low
type: feature
ordinal: 83000
workflow_history:
  - at: '2026-12-22T20:42:43Z'
    status: To Do
  - at: '2026-12-23T13:56:09Z'
    from: To Do
    status: In Progress
  - at: '2026-12-23T14:44:24Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A larger solution has to be cut into items before tada can build it, and the plan names a planner without a task for it. With the backlog it only has to write drafts. Before it is started, check whether an assistant with 29.4 [MCP for assistants] already does this well enough.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 From a specification, the planner drafts an epic with items, criteria and dependencies, each within the size limit of ADR-0006
- [x] #2 Each part of the specification leads to an item or is listed as not covered
- [x] #3 Refused types of ADR-0006 are drafted as work for a person, at the right place in the order
- [x] #4 Nothing is released by the planner
- [x] #5 It runs with the fake model on compose
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A person starts it on an item whose text is the specification: tada plan [flags] <item> or tada plan [flags] <owner/name> <file>. It is a run with the pipeline planner, so budgets, stops, pauses and the audit log are those of every run.
2. tada splits the text into numbered parts by fixed rules. The agent reads the parts, the code and the backlog, and stores the plan with the new tool backlog/plan.
3. internal/backlog looks for the faults of the plan and stores it in one transaction, also with faults: an epic (draft, label plan, discovered from the specification) with its drafts. The faults stand first on the epic and at the item. The agent can send the plan again, and the last version counts. (Changed on 2026-12-23: the first version refused a plan with a mistake.)
4. The worker ends the run with success only if the plan is there. No patch is taken, no gates run.
5. Tests: rules and storage (backlog-test), hostile specification in a real sandbox (bugfix-test), OpenHands with the fake model on compose (dev-e2e).
6. ADR notes, architecture diagrams, threat model, user stories, README files.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Check before the start, on 2026-12-23: an assistant with the tools of 29.4 [MCP for assistants] cut a specification of six parts into drafts on a throwaway database.
Worked: epic, drafts, criteria, dependencies, items for a person.
Missing: two parts that were left out on purpose were noticed by nobody (#2); an item with 5000 lines and a migration was accepted as work for tada (#1, #3); a call that failed left half a plan, and the same item could be made twice; the assistant can only use the code that its person has at hand.
The planner adds: coverage, size and types checked by code, one transaction for each version, a sandbox with the code, and a budget. So it was built.

Changed by the owner on 2026-12-23, before the merge: "the plan (however incomplete) should be made by the planning agent in draft mode." The first version (6ce7526) refused a plan with a mistake and one with more than 20 items. Now:
- A plan is stored also with faults. They stand first on the epic and at the item, and the agent gets them back. It can replace its plan until its run ends or somebody else has changed something in it. What is left over is declined with a reason.
- More than 20 items are a fault. 100 are a hard stop.
- An unknown type of work is for a person, as a refused one. An item of a plan without criteria cannot be released or started.
- So criteria 1 and 2 mean: a missing criterion or a forgotten part is found by code and shown first, and no longer refused.
The second half, changing a plan with a request until a person approves it, is TASK-29.12 [Rework a plan].

Decided:
- A second run on the same specification is refused before it costs anything, as long as the epic of the first is open or has drafts in it. Decline them to plan again.
- 150 parts in a specification, a starting value. The five follow-ups of other runs stay as they are: only a run of the pipeline planner may call backlog/plan, and its agent has no backlog/propose.
- After the run the specification is needs_person: a person checks the drafts.
- Not done: a button on the pages. Runs are started with the command line today.

An agent that finishes had to leave a change or a file. Migration 00033 also allows a tool, so that a planner without a change does not count as failed. Found on compose.
make check passed on 6ce7526, with dev-e2e and kind-e2e. After the change of the owner, 698de37 passed the quick checks and the suites whose code changed: mcp-test, backlog-test, dev-e2e and bugfix-test. The others were not repeated. Evidence: TestParts, TestJudge, TestPlanIsStored and TestPlanWithFaults (criteria 1 to 4), TestMaliciousSpecification in a sandbox (4), TestPlan with OpenHands and the fake model on compose (5).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada plan turns a specification, an item or a file, into an epic with drafts. tada numbers the parts of the text, and the new tool backlog/plan stores the plan, also one with faults: a forgotten part, too many items, an item that is too large or has no criteria. They stand first, and the agent can correct them in the same run. Refused and unknown types of work are for a person, and an item without criteria cannot be released. Nothing is released by the planner, also with a hostile specification.
Risks: only tried with a scripted model; lines and type of work are the agent's own word. An administrator has to approve backlog/plan in each environment.
Not built: a button on the pages, and changing a plan with a request or after a changed specification (TASK-29.12 [Rework a plan]).
<!-- SECTION:FINAL_SUMMARY:END -->
