---
id: TASK-12.21
title: First real bug fix by tada, merged in market-radar
status: To Do
assignee: []
created_date: '2026-12-23T20:49:03Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
No real change has gone through tada yet: the way to GitHub was tested with a stand-in and in a test repository. One real bug in market-radar shows that the whole way works on the pilot, from the item to the merged pull request.

It replaces the only part of 12.18 [Pilot: ten tasks] that is still wanted; the owner cancelled that test on 2026-12-23. This is no test of a model and decides nothing about going on. If the agent does not find a usable fix, another try, bug or model is fine.

It uses the bug-fix flow and the command line that exist, with the approval in tada, and waits for no task of phase 2. The run costs money: ask the owner before it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner chose a real, open bug of market-radar, and said yes to the run and its model
- [ ] #2 tada fixed it on the pilot, with the gates passed and the approval of a person, and integrations opened the pull request on GitHub
- [ ] #3 A person merged it, and tada recorded the merge by itself
- [ ] #4 Model, cost, duration and each time that a person had to act are written down
- [ ] #5 Each fault of tada that showed on the way has a task
<!-- AC:END -->
