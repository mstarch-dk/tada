---
id: TASK-12.24
title: 'Connect a repository: find a CI rule that refuses commits by tada''s app'
status: To Do
assignee: []
created_date: '2026-12-29T07:54:53Z'
labels:
  - pilot
milestone: m-1
dependencies: []
references:
  - docs/admin/repositories.md
  - docs/runbooks/github-app.md
  - https://github.com/mstarch-dk/market-radar/pull/82
parent_task_id: TASK-12
priority: medium
type: docs
ordinal: 156000
workflow_history:
  - at: '2026-12-29T07:54:54Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in the first real run, 12.21 [First real bug fix by tada]. The CI of market-radar demands a noreply address for the author of each commit, and its rule did not allow the [bot] that GitHub puts into the address of an app. So the check emails failed on the first pull request by tada, after the run and the approval were done. The check reads the whole history: a merge with the tick to bypass the rules would have made it fail on main and on every later pull request. The product was corrected in pull request 82. The steps to connect a repository do not say to look at this, although the test of the app's rights in step 3 already opens a pull request by the app whose checks would have shown it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The steps to connect a repository say to look at the product's own checks on the pull request that tests the rights of the app, before the first run
- [ ] #2 They name the address of a commit by the app as an example of what a check can refuse, and say why the tick to bypass the rules is no way out
<!-- AC:END -->
