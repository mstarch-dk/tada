---
id: TASK-12.18
title: 'Pilot: ten tasks through tada, and the decision to go on'
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-23T20:45:06Z'
field_updated_at:
  content: '2026-12-23T20:45:06.896Z'
labels:
  - phase-1
  - pilot
milestone: m-1
dependencies:
  - TASK-12.17
  - TASK-12.13
  - TASK-11
references:
  - docs/adr/0014-market-radar-is-the-pilot-repository.md
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-12
priority: high
type: task
ordinal: 59000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Plan v3 makes everything after phase 1 depend on this result. The owner accepted the rule on 2026-12-19, in the success criteria that belong to TASK-6: go on if at least 9 of 10 patches are usable, at most 3 give wrong results, and the cost stays within the limit. Phase 1 has no reviewer yet, so it can only be as good as the baseline. The tasks need real bugs that were not used before. Runs cost money: ask the owner before the first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The first bug fix by tada is merged in market-radar
- [ ] #2 Ten new tasks, chosen by the owner, ran through tada, each with result, cost, duration, time of the owner, corrections and class of failure
- [ ] #3 Each patch was examined as deeply as in the baseline by somebody outside tada, and wrong results are counted
- [ ] #4 The report compares the result with the baseline and names the number of tasks behind each figure
- [ ] #5 New faults that tests missed are added to the replay set
- [ ] #6 The owner has recorded the decision to go on, change course or stop, with the reason
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: cancelled by the owner: "it doesn't make sense to do this test". See the note in docs/research/success-criteria.md: wrong patches no longer decide about tada, and results are counted per model in 21.25 [Scoreboard of models].
<!-- SECTION:NOTES:END -->
