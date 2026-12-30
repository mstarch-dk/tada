---
id: TASK-64
title: tada start takes the number of an item, not only its long id
status: To Do
assignee: []
created_date: '2026-12-30T10:42:28Z'
labels:
  - pilot
milestone: m-2
dependencies: []
references:
  - cmd/tada/run.go
  - docs/guide/runs.md
  - docs/guide/getting-started.md
  - docs/guide/commands.md
priority: medium
type: enhancement
ordinal: 177000
workflow_history:
  - at: '2026-12-30T10:42:29Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner asked for it on 2026-12-30, before a run on market-radar: `tada start TASK-10` is easier to work with than `tada start 01a2be3c-6779-…`. Two long ids look alike, and one has to be looked up first with `tada item view`, so the wrong item is easy to start.

`tada start` is the last command that wants the long id of an item. `tada plan`, `tada rework` and all of `tada item` take the number already, also in small letters. startPlan in cmd/tada/run.go finds the id with GetItem and the flag `--repo`; startItem can do the same. A number is unique only in its repository, so without a repository the command cannot guess.

Not here: runs still have only a long id, in commands such as `tada show` and `tada approve`.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `tada start TASK-10` and `tada start task-10` start the item with that number, in the repository of `--repo`, of TADA_REPOSITORY or of the remote origin of the checkout, in this order, as in `tada plan`
- [ ] #2 The long id still works, without a repository
- [ ] #3 Before it follows the run, the command says the number, the title and the repository of the item
- [ ] #4 A number that does not exist, or a number without a repository, starts nothing, and the message says what to do
- [ ] #5 The help of the command and the guides show the number, and no longer send people to look up the long id
<!-- AC:END -->
