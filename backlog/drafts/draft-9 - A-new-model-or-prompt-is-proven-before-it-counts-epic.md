---
id: DRAFT-9
title: A new model or prompt is proven before it counts (epic)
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
  - >-
    docs/adr/0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md
  - docs/user-stories.md
priority: medium
type: feature
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A new model, prompt or definition takes effect without a test on known cases. The scoreboard cannot replace that, because models get different items there. User story 15 has this gap, and section 17 of plan v3 wants each change of a definition tested.

Start rule: TASK-21.28 [Comparison of the pipelines] is done, and about 20 real runs exist. The number is a starting value.

Features to refine into sub-tasks:
- A real run becomes an eval case with little work. Cases stay in the private repository of ADR-0031, which tada cannot read.
- The old and the new version work on the same cases, several times, and the result lists each case that got worse.
- Seeded defects show over time whether the reviewer still finds faults.

The owner decides first: the money for each comparison, and whether a worse result only warns or also stops the change. Recommended: warn, because few cases show only large differences.

Beside it: D1 in DRAFT-4 [Review] measures the reviewer once, and comes first. This epic makes such measurements repeatable.

Not in this epic: experiments on live work, such as shadow runs or a share of the items for a new version. There are too few items for them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A real run became an eval case, and the steps for it are described
- [ ] #2 Two versions of a prompt or model were compared on the same cases, with the cases that got worse and the number of repeats
- [ ] #3 A reviewer that was made weaker on purpose is noticed
<!-- AC:END -->
