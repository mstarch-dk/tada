---
id: DRAFT-4
title: Review that finds more and costs people less (epic)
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
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
priority: medium
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The second look should see something else than the first, and people should spend their time where it counts. Epic D of docs/research/agent-orchestration.md, which has the evidence and how sure it is.

Today nobody has measured the reviewer with a real model. The second review for a high risk tier comes from the same reviewer, so both can miss the same fault. Nothing measures the time that people spend: the column owner_minutes exists, and nothing fills it.

Features to refine into sub-tasks:
- D1 (S, first): measure the reviewer with a real model on the 17 stored patches: 5 wrong, 4 with small defects, 8 right. Partly in TASK-21.28 [Comparison of the pipelines].
- D2 (S to M, after D1): a different second review for the high tier: without the plan, with instructions for security, or by a third model family.
- D3 (M): in the modes plan and manual, a review of the plan before the person says go. First see how often people change a plan.
- D4 (S): show the time to a decision and the changes that wait, the riskiest first. Next to TASK-33.5 [Limits on what may wait]. Decide first how to measure time without watching people.

The owner decides first: the money for D1, and for D2 a change of ADR-0039, which says "the same reviewer". A third family needs a provider that the data level allows.

Not in this epic: a security check in code, which is candidate 3 of docs/research/product-owner-review.md and a gate of its own.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each feature is a sub-task that is done, or declined with a reason
- [ ] #2 The owner's decision is recorded, and the ADR says what holds
- [ ] #3 It is known how many wrong and right patches the reviewer stops with a real model, and what a review costs
<!-- AC:END -->
