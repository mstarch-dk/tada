---
id: TASK-41
title: New versions of packages wait some days before an agent's change can add them
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T11:02:28Z'
updated_date: '2026-12-27T16:49:09Z'
field_updated_at:
  status: '2026-12-27T16:49:09.482Z'
  assignee: '2026-12-27T08:41:22.659Z'
  content: '2026-12-27T16:49:09.482Z'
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
  - at: '2026-12-27T08:41:22Z'
    from: To Do
    status: In Progress
  - at: '2026-12-27T15:17:07Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-27T16:49:09Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threat T15. A malicious version of a package is often found within days. The gate on new packages of TASK-21.12 [Dependency and licence gate] already has the date of each version and shows it to the approver, but lets a version of today pass. The threat model wants a waiting time with an exception for approved security fixes, and names how little a package is used as another sign, which is not shown.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The gate stops a version that is younger than a number of days set for the repository, and says when it will pass
- [x] #2 A version that fixes a known vulnerability of the version on main can pass earlier, and the approver sees why
- [x] #3 It is decided and written down whether the approver also sees how much a package is used
- [x] #4 Tests cover both sides of the limit, a missing date and the exception
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A list definitions/package-age: common.yaml with the default number of days, and a file named after an environment to change it for one repository. 0 switches the wait off.
2. The gate dependencies compares the exact time of publication with the clock of tada. Too young or without a date: it fails, and names the time from which the version passes.
3. Exception: the version replaces one on main that has a known vulnerability, does not have it itself, and no version that is old enough is free of it. For this the mirror also passes on the list of versions of a package from deps.dev.
4. The approver sees the reason on the page, in tada review and in the pull request.
5. Tests: both sides of the limit, a missing date, the exception and its abuse, the setting per repository, the new address of the mirror.
6. ADR-0044, threat model, internal/gates, definitions, guide, admin pages, limits, diagrams.
7. Ask the owner for the default and for criterion 3 in one go; make check once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Draft pull request 177. make check passed on f13e12b with web-test, dev-e2e, promotion-test, mirror-test and gates-test. Recommended and not run: kind-e2e, pilot-test, environment-test; the change of the mirror is one more address, which mirror-test covers. Evidence: TestAge has a version old enough to the second and one a second too young, one without a date, the repair and its abuse; TestDaysFor the number per repository; TestPullRequestText, TestAge in the gates and the tests of the page and of tada review what the approver sees. The status becomes Done after the merge.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A change of an agent can only bring a version of a package that is at least 7 days old, or as old as definitions/package-age says for the repository. The gate dependencies says from when a version passes, and one without a date does not pass. A version that repairs a known vulnerability of the version on main need not wait if no version that is old enough has the repair, and the approver sees why. The package mirror passes on the list of versions for this. The owner decided on 7 days, and against showing how much a package is used (ADR-0044). Pull request 177; make check passed on f13e12b. Not run: kind-e2e, pilot-test, environment-test. On the pilot, update the mirror and the worker together. Known limits: the author of a Go module can choose its date, and other new parts that a repair needs are not excused.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-27T08:49:49Z by @claude

> What happens when a version has no date?

Answered 2026-12-27T08:49:56Z by @claude

> It does not pass, and the agent is told to take another version. On 2026-12-27 only very old versions on PyPI and ones without a file had no date, among the popular packages that were looked at.

### Q2

Asked 2026-12-27T08:49:51Z by @claude

> When is a version excused because it repairs something?

Answered 2026-12-27T08:49:57Z by @claude

> It replaces the version of main that has the vulnerability, does not have it itself, and no version that is old enough is free of it. Otherwise a version of today could come in wherever main has an old vulnerability.

### Q3

Asked 2026-12-27T08:49:52Z by @claude

> Where is the number of days set?

Answered 2026-12-27T08:49:59Z by @claude

> In definitions/package-age: common.yaml, and a file named after an environment for one repository, like the licences. 0 switches it off.

### Q4

Asked 2026-12-27T08:49:54Z by @claude

> Is a new part that a repair needs excused too?

Answered 2026-12-27T08:50:00Z by @claude

> No, only the package with the vulnerability. A person takes over or waits. Otherwise any new package could come in beside a repair.

### Q5

Asked 2026-12-27T13:37:47Z by @claude

> What is the default number of days?

Answered 2026-12-27T13:37:49Z by @claude

> The owner on 2026-12-27: 7 days, as in make updates and web/.npmrc.

### Q6

Asked 2026-12-27T13:37:51Z by @claude

> Does the approver also see how much a package is used?

Answered 2026-12-27T13:37:52Z by @claude

> The owner on 2026-12-27: no, not now. deps.dev has the number only in a test version of its interface, not for the Go module that was tried, and per version. Written down in ADR-0044.
<!-- SECTION:QUESTIONS:END -->
