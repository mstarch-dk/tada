---
id: TASK-14
title: Run only the affected end-to-end tests before a push
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-20T13:38:00Z'
updated_date: '2026-12-20T13:58:00Z'
labels: []
milestone: m-1
dependencies:
  - TASK-13
priority: medium
type: chore
ordinal: 62000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
On 2026-12-20 a session needed about 13 minutes of checks before a push and repeated most of them after each merge of main. Most of the time in the two end-to-end suites is waiting: for clean-up intervals of the worker and for timeouts of blocked connections. Nothing says when the slow throwaway suites must run, so sessions run them to be safe. The owner decided on 2026-12-20: kind is skipped unless the change is relevant for it; the full run is started only by the owner, with a daily reminder; no skill and no MCP server, because one make target is enough.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 No check is removed from dev-e2e and kind-e2e, and their times are measured before and after on a warm stack
- [ ] #2 A clean-up interval can only be shortened by configuration; a longer or invalid value stops the worker, and staging and prod keep the default
- [ ] #3 `make check` runs the quick checks and the slow ones that the own changes of the branch affect, and `make check-plan` shows them with the file that is the reason
- [ ] #4 A file that no rule knows selects both full suites
- [ ] #5 A check that passed runs again only when both the branch and what came after that run affect it
- [ ] #6 Unit tests fail when a tracked file, an end-to-end test or a slow make target is missing in the rules
- [ ] #7 `make e2e-full` records the full run, and `make check` reminds of it after a day with changes on main, without failing
- [ ] #8 CLAUDE.md, the README and docs/dev-setup.md describe the new way of working
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Part 1, a pull request of its own: shorter clean-up intervals for development, parallel tests, blocked connections tried at the same time. Measure, and show that the tests still fail when they should.
2. Part 2: dev/affected selects from the git diff, go list and a table of paths; records passed commits in the shared git directory. make check, check-plan and e2e-full.
3. Try the selection on pull requests 33 to 39, and break one thing in each of three areas.
4. Documents, then one full run on the final commit of each part.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Part 1, 2026-12-20, on 3447764. The Go tests of dev-e2e went from 112 s to 23 s and those of kind-e2e from 51 s to 8 s; the policies on kind from about 60 s to 20 s with setup. Whole suites, warm: dev-e2e 61 s, kind-e2e 56 s. No check was removed. Shown to fail: a permitted service in the list of blocked ones, the clean-up of credentials switched off, a connection that the policies do not match, and a port that does not answer.
<!-- SECTION:NOTES:END -->
