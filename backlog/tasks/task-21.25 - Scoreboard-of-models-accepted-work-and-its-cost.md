---
id: TASK-21.25
title: 'Scoreboard of models: accepted work and its cost'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:44Z'
updated_date: '2026-12-23T20:38:48Z'
field_updated_at:
  content: '2026-12-23T20:38:48.814Z'
  labels: '2026-12-23T20:38:48.814Z'
labels:
  - phase-2
  - eval
milestone: m-2
dependencies:
  - TASK-21.22
  - TASK-21.30
references:
  - docs/research/success-criteria.md
  - docs/user-stories.md
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67250
workflow_history:
  - at: '2026-12-22T07:39:44Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner on 2026-12-23: "Tada cannot solve an llm being bad, and tada won't contribute much apart from tooling, controls, gates and security. what is more important perhaps is to keep track of which models were used for which work, how much work ended up accepted, and thereby which models have scored the best (absolutely and in € terms). this way, the metrics can serve as a mechanism for steering model choice".

Most of the data exists: model_calls (cost, from model-gateway), run_manifests (model of each step), promotions and outcome_metrics (merged, reverted). tada outcomes shows only the revert rate. The columns code_edited and owner_minutes of outcome_metrics exist, and nothing fills them.

A limit that the page has to say: models get different items, so easy work flatters one of them. 21.28 [Comparison] gives the same items to each model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 For each model and role it shows the items that it worked on: merged unchanged, merged after a person changed the code, closed, not finished, and reverted later
- [ ] #2 It shows the cost and the time for each accepted item, with failed runs, further tries and reviews in the cost
- [ ] #3 An accepted change counts for the model of the implementer; a model that failed on an item before another one succeeded keeps its failure and its cost
- [ ] #4 What tada, a provider or the environment caused (21.22) stands apart and does not count against a model
- [ ] #5 The results are split by type of work, with the number of items and an interval behind each figure; too few items give no ranking
- [ ] #6 integrations records whether a person changed the code before the merge
- [ ] #7 Runs with a script or a recording instead of a model do not count
- [ ] #8 A command and a page show it; it informs the owner and never changes a model by itself
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: 21.23 is now the general pipeline of ADR-0039, so that is what this measures.

2026-12-23: rewritten on the decision of the owner. Before, this was the decision about phase 2: tada against one review by a second model on the replay set. That question is dropped, with 21.2.
<!-- SECTION:NOTES:END -->
