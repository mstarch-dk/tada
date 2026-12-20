---
id: TASK-13
title: >-
  Faster end-to-end tests: parallel pushes, one run per pull request, a lock and
  shared tools
status: Done
assignee:
  - '@claude'
created_date: '2026-12-20T10:36:00Z'
updated_date: '2026-12-20T11:08:00Z'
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
- [x] #1 Both suites still try every protected pattern with a push of its own, and fail when one is accepted, is refused for another reason, or is not tried
- [x] #2 The time of both suites is measured before and after, on a warm stack
- [x] #3 A target that changes the compose stack or the kind cluster waits while another worktree uses it, says who uses it, and continues by itself
- [x] #4 A new worktree uses the pinned tools that are installed already, and a clean checkout still installs its own
- [x] #5 CLAUDE.md and the README say that the suites run once, on the final commit with main merged in, and when to repeat them
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. dev/seed/protected-paths-test.sh: 8 clones push the patterns at the same time; the script counts that every path was tried.
2. dev/lock.sh: a flock per stack for this machine. The make targets that change the compose stack or the kind cluster run under it, and wait.
3. tools.mk: worktrees use the .tools/ of the main checkout.
4. CLAUDE.md, README and docs/dev-setup.md: run the suites once, on the final commit with main merged in.
5. Show that each part fails when it should, then one run of both suites on the final commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-20, evidence.
#1: on throwaway Forgejos all 186 paths were refused; with .npmrc left out of the rule the test failed, and with one clone that stopped early it failed with "163 of 186".
#2, warm stack last used by another worktree: protected paths 55 s to 18 s on compose and 59 s to 18 s on kind. kind-e2e 81 s to 29 s. dev-e2e 86 s to 77 s, but main gained a sandbox test of 32 s between the two measurements.
#3: make kind-deps waited for a lock held from another directory and went on by itself. A killed holder leaves no lock, and the exit status of the command is kept.
#4: make in a worktree resolves to the .tools of the main checkout, in a separate clone to its own.
Both suites ran on 9fa6f7e. The first kind-e2e failed with 401 from model-gateway, because each worktree has its own key for run tokens and a running pod sees a new key only after up to a minute. This exists on main too; it passed when repeated after the key had arrived.

2026-12-20, the owner also asked to fix the 401: make kind-app now gives model-gateway a new pod when its key or the fake scripts change. On ab0ee3f, kind-e2e passed right after a new key, after another worktree had deployed its own image and key, and after the first key came back. One of these runs waited for that other worktree on the lock and went on by itself.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The protected-path checks push from 8 clones at the same time, with a count that every path was tried. Targets that change the compose stack or the kind cluster take a lock and wait for other worktrees. Worktrees share the pinned tools of the main checkout. CLAUDE.md and the README ask for one run of the suites, on the final commit with main merged in. In kind, model-gateway gets a new pod when its key changes, so kind-e2e no longer fails with 401 after another worktree used the cluster. No check was removed.
<!-- SECTION:FINAL_SUMMARY:END -->
