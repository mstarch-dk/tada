---
id: TASK-13
title: >-
  Faster end-to-end tests: parallel pushes, one run per pull request, a lock and
  shared tools
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-20T10:36:00Z'
updated_date: '2026-12-20T10:36:00Z'
labels: []
milestone: m-1
dependencies: []
priority: medium
type: chore
ordinal: 61000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
On 2026-12-20 the two end-to-end suites took 2 min 46 s together on a warm stack, of which 93 s was one loop of 186 pushes to protected paths that ran twice. Sessions in parallel worktrees also repeated the suites after each merge of main, waited about 15 minutes in a morning for messages that the shared stack was free, and built all pinned tools again in every new worktree (38 s). The owner chose four changes on 2026-12-20 that remove this without removing a check. A fresh database for every run and skipping kind-e2e were offered and not chosen.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Both suites still try every protected pattern with a push of its own, and fail when one is accepted, is refused for another reason, or is not tried
- [ ] #2 The time of both suites is measured before and after, on a warm stack
- [ ] #3 A target that changes the compose stack or the kind cluster waits while another worktree uses it, says who uses it, and continues by itself
- [ ] #4 A new worktree uses the pinned tools that are installed already, and a clean checkout still installs its own
- [ ] #5 CLAUDE.md and the README say that the suites run once, on the final commit with main merged in, and when to repeat them
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. dev/seed/protected-paths-test.sh: 8 clones push the patterns at the same time; the script counts that every path was tried.
2. dev/lock.sh: a flock per stack for this machine. The make targets that change the compose stack or the kind cluster run under it, and wait.
3. tools.mk: worktrees use the .tools/ of the main checkout.
4. CLAUDE.md, README and docs/dev-setup.md: run the suites once, on the final commit with main merged in.
5. Show that each part fails when it should, then one run of both suites on the final commit.
<!-- SECTION:PLAN:END -->
