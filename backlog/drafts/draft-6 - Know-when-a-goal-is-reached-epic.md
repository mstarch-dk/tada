---
id: DRAFT-6
title: Know when a goal is reached (epic)
status: Draft
assignee: []
created_date: '2026-12-28T19:35:13Z'
updated_date: '2026-12-28T19:35:13Z'
labels:
  - epic
  - beyond-pilot
dependencies: []
references:
  - docs/research/beyond-the-pilot.md
  - docs/user-stories.md
  - docs/research/agent-orchestration.md
  - docs/research/product-owner-review.md
priority: high
type: feature
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An epic counts as done when its items are done. Nobody has checked whether the parts work together, or whether something is missing. User story 13 is the only one that is wholly missing. This was B3 in DRAFT-2 [A lead for each epic], and does not need the rest of that epic.

Start rule: one real epic with at least three items went through tada, so that there is something to check.

Features to refine into sub-tasks:
- Test the parts together on main, after the last item is merged.
- Show each criterion of the epic as met, not met or not checked, with the evidence.
- Draft items for what is missing. A person releases them.
- A short report: what was built, what it cost, and what is left for a person.

The owner decides first: may an agent write the tests of the epic, or does a criterion without a test stay not checked until a person looks?

Not in this epic: changes to a plan while its items are built, which is B2 in DRAFT-2. A result never closes or reopens an epic by itself.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 For one real epic, each criterion is shown as met, not met or not checked, after its parts were tested together
- [ ] #2 A part that is missing on purpose is found and becomes a draft
- [ ] #3 The report names the cost of the epic and what is left for a person
<!-- AC:END -->
