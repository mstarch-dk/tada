---
id: DRAFT-2
title: A lead for each epic (epic)
status: Draft
assignee: []
created_date: '2026-12-28T16:09:00Z'
updated_date: '2026-12-28T16:09:21Z'
labels:
  - epic
  - research
dependencies: []
references:
  - docs/research/agent-orchestration.md
  - docs/adr/0051-a-planner-turns-a-specification-into-drafts.md
priority: low
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A larger goal should stay coherent while its items are built one by one. The lead plans and compares. It never writes code, releases nothing and talks to no worker. Epic B of docs/research/agent-orchestration.md, which has the evidence and how sure it is.

Today the planner cuts a specification into items once, and no agent may change the plan after the approval. So what one item teaches does not reach the next ones. Nothing shows that two items touch the same code or decide the same question, and an epic counts as reached when its items are done.

Features to refine into sub-tasks:
- B1 (S, useful alone): the planner names the places that each item will touch, and which item decides a question that several share. Code warns if two items without an order overlap.
- B2 (M, needs A1): after each finished item, the lead proposes changes to items that are not released. A person accepts them.
- B3 (L, can come without B2): test the parts together, and show each criterion of the epic as met, not met or not checked. User story 13, and candidate 1 of docs/research/product-owner-review.md.

The owner decides first: may an agent propose changes to an approved plan (recommended: not yet, decide after the first plans of a real model)? B2 changes ADR-0051 and perhaps ADR-0052.

Not in this epic: several workers in one run, messages between agents, and more than one level of leads. Conflicts belong to TASK-21.19 [PR follow-up].
The research suggests this epic as the last of the four.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each feature is a sub-task that is done, or declined with a reason
- [ ] #2 The owner's decision is recorded, and the ADR says what holds
- [ ] #3 For one real epic, each criterion is shown as met, not met or not checked, after its parts were tested together
<!-- AC:END -->
