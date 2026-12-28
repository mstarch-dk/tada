---
id: TASK-31.7
title: 'Backlog pages: an agent proposes acceptance criteria'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T11:40:35Z'
updated_date: '2026-12-28T08:50:59Z'
field_updated_at:
  status: '2026-12-28T08:50:56.162Z'
  assignee: '2026-12-28T08:50:56.162Z'
  content: '2026-12-28T08:50:59.662Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Good criteria are the hardest part of an item, and tada checks its work against them. From a title and a description, an agent should propose criteria that the person takes over, changes or drops. Asked for by the owner on 2026-12-23.

It is smaller than 29.10 [Backlog planner], which cuts a specification into items: this helps with one item, while the person writes it. Decide first whether they share a prompt and an agent. An assistant with MCP can already do it outside the pages.

To decide before the work begins: whether the agent also reads the code of the repository, or only the texts and the parent (better proposals, against more time, cost and a sandbox); which budget pays, because there is no run yet; and which service asks the model, because api has no way to model-gateway today. A new connection needs the architecture diagrams and the threat model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 While creating or editing an item, a person asks for proposals, and gets them from the title, the description and the parent
- [ ] #2 Nothing is saved by the agent: the person takes over, changes or drops each proposal, and existing criteria are never replaced
- [ ] #3 Each proposal says how somebody sees that it is met, and the agent asks a question if the description is too vague for that
- [ ] #4 The cost is within a budget and is shown, and nothing is asked of a model without a click
- [ ] #5 Hostile text in an item can at most lead to a bad proposal, which is shown only as text
- [ ] #6 It runs with the fake model on compose
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
State: phase 1. No code before the owner has answered the three questions below. The plan follows the recommendations and changes with the answers.

What exists (read on 2026-12-28 at 8fde8319)
- api still has no way to model-gateway. The table of allowed connections in docs/architecture/services.md has none, and only orchestrator-worker signs run tokens.
- tada already asks a model without an agent: internal/failures. The worker takes a row from Postgres, makes a small run for the question in a repository that is only in the database, and sends it with internal/askmodel from a sandbox that reaches only model-gateway. The run gives it a cost limit, a data level, a record in model_calls and the pause of everything.
- That sandbox needs a snapshot of the environment of the repository. Without one there is no question.

Not shared with 29.10 [Backlog planner]: the planner is an agent with the code and tools, in a run of up to 45 minutes and 2 euros, and it writes drafts. This is one question without tools, and its answer is stored nowhere in the backlog. They get separate prompts. What is shared is the way of 21.22 [Failure classification]: askmodel, the run for a question and the marks around texts of others.

Steps
1. Migration: a table for the requests for proposals (repository, person, item if there is one, the texts as they were sent, state, answer, problem, run with the cost), and the rights of api and the worker. Old rows are deleted.
2. The parts of internal/failures that make and end the run of a question move to a place that both use, without a change in what they do.
3. A package for the question: the prompt, reading the answer into known fields (criterion, how somebody sees that it is met, or a question to the person), limits for number and length. Hidden characters are shown and known secrets removed.
4. The worker takes a request within a second or two. A new role for the model, set with tada models set. No model set, a pause, a spent budget, a data level that forbids the model or no snapshot: the page says which.
5. api: ask for proposals, and read what came of it. Only for who may change the backlog, only their own requests, and one open request for each person. The texts come from the form, so it also works before the item exists; api reads the parent itself.
6. web: a part of its own, used by the form for a new item and by the criteria on the page of an item. A button that names the highest cost, then each proposal with take over, change and drop, the questions, and the cost. Taking over only adds to the criteria. Shown with Text. The list page is not touched (31.6 [Change several items at once]).
7. A script for the fake model, and a test on compose. No paid calls.
8. Docs: docs/guide/backlog.md, docs/admin/models.md, docs/limits, docs/user-stories.md, web/README.md, the architecture (services, and the diagrams if a connection changes) and the threat model (a new reader of untrusted text without tools).

Tests by criterion
1: api and web tests with title, description and parent, for a new and an existing item. 2: the database has the same criteria before and after a request; web tests for take over, change and drop next to existing criteria. 3: tests of the prompt and of reading the answer; an answer with a question. 4: limit, spent budget, pause, and no request without a click. 5: a hostile item and a hostile answer, on the server and on the page. 6: make dev-e2e.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 21.14 has no analyst agent any more, so proposing criteria for one item is only here.
<!-- SECTION:NOTES:END -->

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

### Q2

Asked 2026-12-28T08:50:58Z by @claude

> Which budget pays, since there is no run yet?
>
> A. Each click is a small run of its own, with at most 0.20 euros, within the limit for 24 hours of the whole installation (recommended). It is how tada already pays for the question why a run failed. The page shows the highest cost before the click and the real cost after it. Consequence: many clicks take money from the runs of the same day; when the limit is reached, the button says so. No new setting for money.
> B. As A, and also a daily budget only for proposals, such as 1 euro. Consequence: clicks can never use up the money for the runs at night, but there is one more limit to set, show and explain.
> C. The cost counts for the item. Consequence: the item shows all that it cost, but a new item does not exist yet, so the cost has nowhere to go if the person never saves it.
>
> In each case an administrator first sets a model for this role with tada models set. Without one the button is off and nothing can cost money.

### Q3

Asked 2026-12-28T08:50:59Z by @claude

> Which service asks the model? api still has no way to model-gateway (checked on 2026-12-28).
>
> A. orchestrator-worker, from a small sandbox, as for the question why a run failed (recommended). api writes the request into Postgres, the worker takes it, and the page waits for the answer. Consequence: no new connection between services and no new key. It takes some seconds longer, because a sandbox has to start (not measured), and the repository needs an environment.
> B. api asks model-gateway itself. The fastest, and it works without an environment. Consequence: a new connection, and api, which the browser reaches, needs a way to sign run tokens. Today only the worker can do that, so a break-in at api could then spend money at the providers.
> C. orchestrator-worker asks model-gateway directly, without a sandbox. No key moves and no environment is needed. Consequence: a new connection, and the worker, which holds the most credentials, talks to the gateway itself, which it does nowhere today.
<!-- SECTION:QUESTIONS:END -->
