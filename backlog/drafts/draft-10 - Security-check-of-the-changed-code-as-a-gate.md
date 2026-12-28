---
id: DRAFT-10
title: Security check of the changed code, as a gate
status: Draft
assignee: []
created_date: '2026-12-28T19:35:13Z'
updated_date: '2026-12-28T19:35:14Z'
labels:
  - gates
  - security
  - beyond-pilot
dependencies: []
references:
  - docs/research/beyond-the-pilot.md
  - docs/research/product-owner-review.md
  - docs/adr/0046-what-a-person-can-approve.md
priority: medium
type: feature
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The gates look for secrets and vulnerable packages, and not for insecure code that an agent writes. In the mode auto nobody reads a change before it is on GitHub. Candidate 3 of docs/research/product-owner-review.md. DRAFT-4 [Review] leaves it out, because a check in code comes before another opinion of a model.

Start rule: TASK-12.21 [First real bug fix] is merged. It can come before the end of the pilot.

The owner decides first: which tool, and whether a finding blocks for good or can be accepted with a reason. It needs an ADR, or a change of ADR-0046. A finding that main has already must not count, as in ADR-0044.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A change with a seeded insecure pattern is stopped, for each language that tada supports
- [ ] #2 A finding that main has already stops nothing
- [ ] #3 False alarms and extra time are measured on changes of market-radar
<!-- AC:END -->
