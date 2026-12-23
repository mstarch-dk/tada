---
id: FIX-1.2
title: 'Everything: "quotes", æøå 漢字 🚀 & <b>'
status: To Do
assignee:
  - '@claude'
created_date: '2026-11-02T22:48:24Z'
updated_date: '2026-11-02T23:25:25Z'
field_updated_at:
  content: '2026-11-03T00:02:26Z'
due_date: '2027-02-28'
labels:
  - data
  - for-person
  - with space
milestone: m-0
dependencies:
  - FIX-1.1
references:
  - https://example.org/a?b=c
  - docs/a "b".md
documentation:
  - docs/guide.md
decisions:
  - decision-1
modified_files:
  - cmd/a b.go
  - x{y}.go
parent_task_id: FIX-1
priority: medium
type: spike
ordinal: 12.5
workflow_history:
  - at: '2026-11-03T00:39:27Z'
    status: To Do
  - at: '2026-11-03T01:16:28Z'
    checked: {ac: [1], dod: [2]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
# A heading

Text with `code`, a \ and a "quote".

```go
func main() {}
```

- [ ] not a criterion
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 First, with a comma
- [ ] #2 Second "quoted"
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [ ] #1 Documented
- [x] #2 Reviewed
<!-- DOD:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. First
2. Second
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
A note.

## With a heading
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: @sara
created: 2026-11-03T01:53:29Z

---

A remark

---

created: 2026-11-03T02:30:30Z

---

Without a name

---
<!-- COMMENTS:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-11-03T03:07:31Z by @claude

> Which columns?

Answered 2026-11-03T03:44:32Z by @bob

> Order ID.
>
> And total.

### Q2

Asked 2026-11-03T04:21:33Z by @claude

> Which format?

Answered 2026-11-03T04:58:34Z

> CSV

Decision: decision-2 <!-- promotion: 563cc183-4864-42bd-baf1-39ba566768c9 -->

### Q3

Asked 2026-11-03T05:35:35Z

> Still open?
<!-- SECTION:QUESTIONS:END -->
