---
id: DRAFT-3
title: Tiers of models and effort (epic)
status: Draft
assignee: []
created_date: '2026-12-28T16:09:00Z'
updated_date: '2026-12-28T16:09:22Z'
labels:
  - epic
  - research
dependencies: []
references:
  - docs/research/agent-orchestration.md
  - >-
    docs/adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md
priority: medium
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Pay for strong models where they change the result. Epic C of docs/research/agent-orchestration.md, which has the evidence and how sure it is.

Today all tries of a run use one model, fixed at the start, and model-gateway sets high effort for every model unless the agent names another. The best supported pattern is a cheap first try and a stronger one after a failure. The gates and the reviewer are the signal for it.

Features to refine into sub-tasks:
- C1 (S): effort for each role, set and stored like the model.
- C2 (M, after D1): the owner names a second model or effort for the implementer, and the last try uses it after a gate or the reviewer sent the change back. Both models are checked at the start, also for the rule about families. The limits of ADR-0026 have to fit.
- C3 (S): measure a strong planner with a cheap implementer. Needs no code. Can share runs with TASK-21.28 [Comparison of the pipelines].
- C4 (S, needs enough real items): the scoreboard says when a model does better for one type of work, and changes nothing by itself.

The danger of C2: in the baseline, 3 of 12 patches were wrong while all tests passed. A cheap first try that passes wrongly never reaches the stronger one. So the reviewer is measured first (D1, in the epic about review).

The owner decides first: may a run change its model between tries (recommended: yes, once D1 has shown that the reviewer finds wrong patches)? This changes ADR-0043, which rejected it.

Not in this epic: an adviser during the work, and a router that guesses the difficulty before it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each feature is a sub-task that is done, or declined with a reason
- [ ] #2 The owner's decision is recorded, and the ADR says what holds
- [ ] #3 Cost and accepted work with and without a stronger last try are compared on the same items, with the number of items
<!-- AC:END -->
