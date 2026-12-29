---
id: TASK-12.21
title: First real bug fix by tada, merged in market-radar
status: Done
assignee:
  - '@mstarch-dk'
created_date: '2026-12-23T20:49:03Z'
updated_date: '2026-12-29T07:55:09Z'
field_updated_at:
  status: '2026-12-29T07:55:09.262Z'
  assignee: '2026-12-29T07:55:09.262Z'
  content: '2026-12-29T07:55:09.262Z'
labels:
  - phase-1
  - pilot
  - spend
milestone: m-1
dependencies:
  - TASK-12.17
  - TASK-12.20
references:
  - docs/adr/0014-market-radar-is-the-pilot-repository.md
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
  - docs/runbooks
parent_task_id: TASK-12
priority: high
type: task
ordinal: 112000
workflow_history:
  - at: '2026-12-23T20:49:03Z'
    status: To Do
  - at: '2026-12-29T07:55:09Z'
    from: To Do
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
No real change has gone through tada yet: the way to GitHub was tested with a stand-in and in a test repository. One real bug in market-radar shows that the whole way works on the pilot, from the item to the merged pull request.

It replaces the only part of 12.18 [Pilot: ten tasks] that is still wanted; the owner cancelled that test on 2026-12-23. This is no test of a model and decides nothing about going on. If the agent does not find a usable fix, another try, bug or model is fine.

It uses the bug-fix flow and the command line that exist, with the approval in tada, and waits for no task of phase 2. The run costs money: ask the owner before it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner chose a real, open bug of market-radar, and said yes to the run and its model
- [x] #2 tada fixed it on the pilot, with the gates passed and the approval of a person, and integrations opened the pull request on GitHub
- [x] #3 A person merged it, and tada recorded the merge by itself
- [x] #4 Model, cost, duration and each time that a person had to act are written down
- [x] #5 Each fault of tada that showed on the way has a task
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-28 and 29, on the pilot with version 302448a4 and version 1 of the definitions. Run 01a2be48-deea-77c1-bc19-0154b2474bfd, pipeline bugfix, mode manual.

**Before the run.** market-radar was connected (backup, repository with rules on Forgejo, data level none), its backlog of 49 tasks was imported, and three bugs that were confirmed by running them became items. The owner chose TASK-9 [The import reads 0,125 shares as 125], set the data level to eu and started the run with the model. The environment was built on another machine and brought with pilot ship.

| | |
| --- | --- |
| Model | mistral-5-flash, 46 calls, none failed |
| Cost | 0.113 EUR of at most 2: 0.042 for the plan, 0.071 for the change |
| Run | 48 minutes, 20:13 to 21:01 UTC: main without the change 7.5, plan 2.5, waiting for the yes 6.6, change 9.5, gates 22 |
| Result | All ten gates passed on the first try. Four files, 51 lines added and 8 removed. 1422 tests. Four of the new tests fail on the old code |
| Pull request | mstarch-dk/market-radar#81, opened within seconds of the approval at 21:07 UTC. Merged the next morning at 07:52 UTC as 8eec86e, with exactly the approved change |
| Recorded | tada recorded the merge by itself and set TASK-9 to done, and main on Forgejo is the same commit |

**A person had to act** 1. to choose the bug, open the code and start the run, 2. to say yes to the plan, 3. to approve the change, after a review with an assistant, 4. to merge. Not planned were: the pull request 82 in market-radar, because its check emails refused the address of tada's app; and starting two macOS checks again, for which GitHub had no machine.

**After 82 was merged,** tada tested the change on the new main (30 minutes) and brought pull request 81 up to date by itself. When main moved once more just before the merge, the check that had begun was stopped by itself.

**Not a fault of the agent:** there is no closing note, because no tool is approved on the pilot.

**Not checked:** the macOS smoke test had not ended at the merge, and the owner switched the macOS jobs off just before it.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The first real bug of market-radar went the whole way on the pilot, from the item to the merged pull request 81, for 0.11 EUR and 48 minutes of run. The change needed no second try. What held it up was a rule in the product's CI, not the change. Faults that showed: 12.24 [CI rule that refuses tada's app], 59 [Missing note blamed on the agent] and 60 [Run page without reload].
<!-- SECTION:FINAL_SUMMARY:END -->
