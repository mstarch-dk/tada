---
id: TASK-31.7
title: 'Backlog pages: an agent proposes acceptance criteria'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T11:40:35Z'
updated_date: '2026-12-28T11:46:26Z'
field_updated_at:
  status: '2026-12-28T11:07:28.903Z'
  assignee: '2026-12-28T08:50:56.162Z'
  content: '2026-12-28T11:46:26.132Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-29.9
references:
  - web/README.md
  - docs/user-stories.md
parent_task_id: TASK-31
priority: low
type: enhancement
ordinal: 100000
workflow_history:
  - at: '2026-12-23T11:40:36Z'
    status: To Do
  - at: '2026-12-28T08:50:56Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T11:07:28Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Good criteria are the hardest part of an item, and tada checks its work against them. From a title and a description, an agent should propose criteria that the person takes over, changes or drops. Asked for by the owner on 2026-12-23.

It is smaller than 29.10 [Backlog planner], which cuts a specification into items: this helps with one item, while the person writes it. Decide first whether they share a prompt and an agent. An assistant with MCP can already do it outside the pages.

To decide before the work begins: whether the agent also reads the code of the repository, or only the texts and the parent (better proposals, against more time, cost and a sandbox); which budget pays, because there is no run yet; and which service asks the model, because api has no way to model-gateway today. A new connection needs the architecture diagrams and the threat model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 While creating or editing an item, a person asks for proposals, and gets them from the title, the description and the parent
- [x] #2 Nothing is saved by the agent: the person takes over, changes or drops each proposal, and existing criteria are never replaced
- [x] #3 Each proposal says how somebody sees that it is met, and the agent asks a question if the description is too vague for that
- [x] #4 The cost is within a budget and is shown, and nothing is asked of a model without a click
- [x] #5 Hostile text in an item can at most lead to a bad proposal, which is shown only as text
- [x] #6 It runs with the fake model on compose
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Revised on 2026-12-28 after the answers of the owner. It replaces the plan with a sandbox and a made-up run for each question.

Design
- A standing way to the models. orchestrator-worker calls model-gateway directly, over a connection that is always open. Nothing is set up for a question: no run, no step, no sandbox, no environment. The worker signs run tokens already, so no key moves and api gets nothing new. A token for planning is good only for model-gateway and names a piece of planning work instead of a run and a step.
- A bucket for planning. The table planning_work has one row for each piece of work: the repository, the item (the attribute that ties the cost to the task), its kind (criteria is the first) and its limit. model_calls belongs either to a step or to such a row. The new limit planning-cost, 1 euro in 24 hours to begin with, is for all planning together and lies within day-cost, so planning can never use up the money of the runs. model-gateway enforces it, and also the limit of the work, the data level and the pauses. orchestrator-worker limits changes it, tada status shows it, and the item shows what its planning cost.
- A later central planner uses the same: a row in planning_work for each item, and internal/planning. It is not built here.
- A new item has no number while somebody asks. The cost is tied to it when the form is saved, and stays only in the bucket if it never is.
- Texts only: title, description, parent, and the criteria that exist, so that nothing is proposed twice.
- Not shared with 29.10 [Backlog planner], which is an agent with the code and tools that writes drafts.

Steps
1. Migration 00055 with rights, queries, limit and status.
2. runtoken and model-gateway: the planning token, the checks and the record.
3. internal/planning: the client for a question, the prompt, reading the answer, the worker that takes questions, and PlanningService in api (what it may cost or why it is off, ask, read, tie to the item).
4. web: proposals in the form of a new item and at the criteria of an item. Not the list page.
5. Script for the fake model, end-to-end test on compose.
6. ADR, diagrams, threat model, limits, guide, admin pages; the connection in the chart, on compose and in the files of the pilot (its servers are not touched).

Tests by criterion: 1 and 2 on the server with a database and on the page; 3 prompt and reading of the answer; 4 budget, pause, no model set, nothing without a click; 5 hostile item and hostile answer; 6 dev-e2e.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 21.14 has no analyst agent any more, so proposing criteria for one item is only here.

2026-12-28, what shows each criterion:
- 1: web/src/proposals.test.tsx (form of a new item, page of an item), TestPropose with a database, TestQuestion (title, description, parent).
- 2: proposals.test.tsx (only what the person takes over is added; a refused save keeps the proposal), TestPropose.
- 3: TestQuestion and TestRead (each proposal has its check, or there is a question).
- 4: TestCost and TestPostgresPlanning (limit of the question, of planning and of the day), proposals.test.tsx (nothing asked before the click).
- 5: TestHostile, and the hostile answer in proposals.test.tsx.
- 6: TestProposedCriteria on compose and on kind.

Difference from the first idea: no run and no sandbox for a question, after the answers of the owner.

ADRs: the owner said on 2026-12-28 to describe the separate account and leave out amounts, because budgets belong to an installation. ADR-0050 is written that way and has the status Proposed until the owner accepts its text; ADR-0019 and ADR-0026 are adjusted.

Checks: make check on ec1868c5 passed except for backlog-test (an expected list without the new role, fixed in 542eaa03, suite passed) and TestSandboxNetwork in dev-e2e (Docker had no free address range; it passed when run again, as did the protected paths check). Skipped: kill-test. Not tried: a real model, so the quality of proposals is unknown, and the servers of the pilot.

2026-12-28: the owner accepted the text of ADR-0050; its status is Accepted.

2026-12-28, merge of main: the ADR on planning now has the number 0052, because main took 0050 and 0051. Its text did not change. No test ran again after this merge, as the owner asked.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
While creating or editing an item, a person asks a model for acceptance criteria with a click, and takes over, changes or drops each proposal; nothing else is saved. api stores the question, and orchestrator-worker asks model-gateway directly with a token that names planning work, without a run or a sandbox. Planning has an account and a limit of its own (planning-cost) within the limit of the day, and the page of an item shows what planning it cost. It is off until an administrator sets a model for the role criteria.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-28T08:50:57Z by @claude

> Does the agent read the code of the repository, or only the texts?
>
> A. Only the title, the description and the parent (recommended). One question to the model: seconds, and far below a cent to a few cents, depending on the model. Hostile text can only spoil the answer, because there are no tools and no code. Consequence: it cannot know names or behaviour that stand only in the code, and asks the person instead.
> B. Also the code. An agent in a sandbox reads the repository first. Proposals fit the software better. Consequence: minutes instead of seconds while somebody fills in a form, a budget near that of the planner (up to 2 euros), private code goes to the model at each click, and it only works for repositories with an environment and an agent.
> C. The texts now, and the code later as a second button if the proposals turn out too general. As A, with a follow-up task.
>
> Why A: the person who writes the item is there and can answer, and the acceptance criteria of this task name only the texts.

Answered 2026-12-28T09:00:46Z by @owner

> A. Only the title, the description and the parent.

### Q2

Asked 2026-12-28T08:50:58Z by @claude

> Which budget pays, since there is no run yet?
>
> A. Each click is a small run of its own, with at most 0.20 euros, within the limit for 24 hours of the whole installation (recommended). It is how tada already pays for the question why a run failed. The page shows the highest cost before the click and the real cost after it. Consequence: many clicks take money from the runs of the same day; when the limit is reached, the button says so. No new setting for money.
> B. As A, and also a daily budget only for proposals, such as 1 euro. Consequence: clicks can never use up the money for the runs at night, but there is one more limit to set, show and explain.
> C. The cost counts for the item. Consequence: the item shows all that it cost, but a new item does not exist yet, so the cost has nowhere to go if the person never saves it.
>
> In each case an administrator first sets a model for this role with tada models set. Without one the button is off and nothing can cost money.

Answered 2026-12-28T09:00:47Z by @owner

> None of the three as written. In the words of the owner on 2026-12-28: "keep a separate (global?) budget/accounting of planning time. it is likely that a setup will be adopted where a central planner is responsible for several overlapping tasks, all of which will consume ai spend, and is worth keeping track of. create a bucket within this across-task budget related to planning / task refinement. keep a metric attribute (or similar suitable thing) for tying to the task id being worked on"

### Q3

Asked 2026-12-28T08:50:59Z by @claude

> Which service asks the model? api still has no way to model-gateway (checked on 2026-12-28).
>
> A. orchestrator-worker, from a small sandbox, as for the question why a run failed (recommended). api writes the request into Postgres, the worker takes it, and the page waits for the answer. Consequence: no new connection between services and no new key. It takes some seconds longer, because a sandbox has to start (not measured), and the repository needs an environment.
> B. api asks model-gateway itself. The fastest, and it works without an environment. Consequence: a new connection, and api, which the browser reaches, needs a way to sign run tokens. Today only the worker can do that, so a break-in at api could then spend money at the providers.
> C. orchestrator-worker asks model-gateway directly, without a sandbox. No key moves and no environment is needed. Consequence: a new connection, and the worker, which holds the most credentials, talks to the gateway itself, which it does nowhere today.

Answered 2026-12-28T09:00:48Z by @owner

> Left to the plan, with a condition. In the words of the owner on 2026-12-28: "make a plan that makes sense, taking into account that there are going to be recurring model calls from the central planner to models, so the connection should not require per-run setup, but should be assumed recurringly active"
<!-- SECTION:QUESTIONS:END -->
