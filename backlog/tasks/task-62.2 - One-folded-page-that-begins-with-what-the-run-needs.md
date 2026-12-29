---
id: TASK-62.2
title: One folded page that begins with what the run needs
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T18:17:20Z'
updated_date: '2026-12-29T19:30:02Z'
field_updated_at:
  content: '2026-12-29T18:42:54.924Z'
  status: '2026-12-29T19:30:02.399Z'
labels: []
milestone: m-2
dependencies:
  - TASK-62.1
parent_task_id: TASK-62
priority: medium
type: enhancement
ordinal: 164000
workflow_history:
  - at: '2026-12-29T18:17:23Z'
    status: To Do
  - at: '2026-12-29T18:42:54Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-29T19:30:02Z'
    from: To Do
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The decision is the last of about 20 sections, the status says succeeded while a change waits for a person, a failed gate is there up to three times, and each file of the difference is open.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The first screen says what the run needs from a person, with the decision, the risk tier and the number of things to look at
- [x] #2 What needs attention is one list that is never folded, and each fold says its result while it is closed
- [x] #3 An approval that was given without opening the difference is told so before it is sent
- [x] #4 No fact is on the page twice, except in the summary and the form of the approval
- [x] #5 docs/guide/decide.md describes the new order
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
attention() in web/src/change.tsx makes the one list of what a person must look at; Fold and Jump in ui.tsx; Decision moves into the first card; parts of files that were not opened are counted for the form.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured with made-up data of a change of 423 lines, in a window of 1442 x 1023: the page went from 13451 to 2626 pixels, and Approve from 13416 to 277. Seen in dark and light, at 390 pixels, for a run that waits for a decision, runs, waits for its plan, and failed. Not yet seen with a real run. A gate with any outcome but passed is in the list, also one that the page does not know.
<!-- SECTION:NOTES:END -->
