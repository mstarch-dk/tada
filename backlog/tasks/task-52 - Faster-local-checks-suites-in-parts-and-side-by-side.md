---
id: TASK-52
title: 'Faster local checks: suites in parts and side by side'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-27T19:19:33Z'
labels: []
dependencies: []
priority: high
type: chore
ordinal: 144000
workflow_history:
  - at: '2026-12-27T19:19:33Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A broad make check takes 31 to 58 minutes. The recorded times (22 to 27 December 2026) show why: bugfix-test and gates-test run one test at a time and grow with every feature, make check runs suites one after another that do not share anything, quick checks wait behind slow suites, and killed suites leave networks behind until Docker has no addresses left.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A suite that starts removes the throwaway stacks of killed suites, and never a live stack, the local stack or tada-pilot-test
- [ ] #2 A check that needs only Postgres does not wait for a place behind the slow suites
- [ ] #3 dev-e2e and kind-e2e remove blocked Forgejo users of runs that ended more than a day ago
- [ ] #4 bugfix-test and gates-test run in parts on stacks of their own, and fail if a test did not run
- [ ] #5 make check runs the suites on the shared stacks beside those on throwaway containers, and still runs and records every suite
- [ ] #6 The times before and after are measured and in the documentation
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Clean-up after killed suites, a quick lane in dev/lock.sh, removal of old run users: first pull request. 2. dev/parts for bugfix-test and gates-test, and two lanes in dev/affected: second pull request, with measured times.
<!-- SECTION:PLAN:END -->
