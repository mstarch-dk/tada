---
id: TASK-60
title: The page of a run shows new steps without a reload
status: To Do
assignee: []
created_date: '2026-12-29T07:54:54Z'
labels:
  - pilot
milestone: m-2
dependencies: []
references:
  - web/src/api.ts
  - web/src/run.tsx
  - web/src/lists.tsx
priority: medium
type: enhancement
ordinal: 158000
workflow_history:
  - at: '2026-12-29T07:54:55Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in the first real run, 12.21 [First real bug fix by tada]. The pages load their data once. The owner followed a run of 48 minutes on its page and had to reload it to see that it waited for a yes to the plan, or that the change was ready. tada follow shows it at once, but needs a login on the command line, which docs/assistants.md advises against where an assistant works. What somebody is typing or deciding must not change under their eyes: useLoad in web/src/api.ts exists for that.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 While a run is active, its page shows a new step, a wait and the end within a minute, without a reload
- [ ] #2 Waiting for me shows a new entry in the same way
- [ ] #3 A text that a person is writing stays, and a change that is shown for approval is never exchanged without the person noticing
- [ ] #4 A page in a hidden tab asks the server for nothing
<!-- AC:END -->
