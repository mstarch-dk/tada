---
id: TASK-61
title: tada outcomes prints the reason of a signal on one line
status: To Do
assignee: []
created_date: '2026-12-29T08:04:54Z'
updated_date: '2026-12-29T08:05:35Z'
field_updated_at:
  content: '2026-12-29T08:05:35.092Z'
labels: []
dependencies: []
references:
  - cmd/tada/outcome.go
  - cmd/tada/output.go
priority: low
type: enhancement
ordinal: 159000
workflow_history:
  - at: '2026-12-29T08:04:56Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found by reading the code during TASK-49 [tada works on its own repository]. printOutcomes shows the reason of each signal with revealed, which keeps line breaks, although oneLine exists for a reason in a list (cmd/tada/output.go). A reason with a line break would look like another signal.

This cannot happen today: the reasons are texts of tada (internal/promotion/links.go). From outside they hold only numbers of pull requests, commit hashes and run ids, which strict patterns check (internal/promotion/outcome.go). It is a safeguard for the day when a reason gets other text, and makes the command do what its own rule says.

It is small, only Go, outside the protected and refused paths, and can be tested without a build tag. So it is a candidate for the first change of tada on its own repository, step 12 of TASK-49.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A reason with a line break stays on the line of its signal in tada outcomes, and the break is shown as <U+000A>
- [ ] #2 A test without a build tag fails on the old code and passes on the new
<!-- AC:END -->
