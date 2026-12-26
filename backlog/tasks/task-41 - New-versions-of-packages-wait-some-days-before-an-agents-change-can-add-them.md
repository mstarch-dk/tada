---
id: TASK-41
title: New versions of packages wait some days before an agent's change can add them
status: To Do
assignee: []
created_date: '2026-12-26T11:02:28Z'
labels:
  - security
  - supply-chain
dependencies: []
references:
  - docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md
  - docs/threat-model.md
priority: medium
type: feature
ordinal: 127000
workflow_history:
  - at: '2026-12-26T11:02:28Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threat T15. A malicious version of a package is often found within days. The gate on new packages of TASK-21.12 [Dependency and licence gate] already has the date of each version and shows it to the approver, but lets a version of today pass. The threat model wants a waiting time with an exception for approved security fixes, and names how little a package is used as another sign, which is not shown.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The gate stops a version that is younger than a number of days set for the repository, and says when it will pass
- [ ] #2 A version that fixes a known vulnerability of the version on main can pass earlier, and the approver sees why
- [ ] #3 It is decided and written down whether the approver also sees how much a package is used
- [ ] #4 Tests cover both sides of the limit, a missing date and the exception
<!-- AC:END -->
