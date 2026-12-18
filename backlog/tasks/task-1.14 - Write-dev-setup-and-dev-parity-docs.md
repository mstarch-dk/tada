---
id: TASK-1.14
title: Write dev-setup and dev-parity docs
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T14:49:00Z'
labels:
  - docs
  - env
milestone: m-0
dependencies:
  - TASK-1.7
  - TASK-1.10
  - TASK-1.13
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 15000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
People (and agents) will make decisions based on what the local tiers do and do not prove. The parity limits must be written down, or a green local run will be mistaken for production safety.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/dev-setup.md covers prerequisites, recommended WSL2 settings, first run and troubleshooting
- [x] #2 docs/dev-parity.md has a table per tier (T0 to T3) of what is and is not proven, including gVisor, Hetzner storage and load balancers, GitHub rate limits, real model behaviour and Docker-in-Docker
- [x] #3 Someone following only these docs on a clean machine reaches a green hello-path test; deviations found while doing so are fixed in the docs
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Restructure docs/dev-setup.md: prerequisites with install commands, WSL2 settings, first run, then the existing reference sections, with all troubleshooting collected in one section. Keep the anchors that other files link to.
2. Write docs/dev-parity.md: one table per tier T0 to T3 with what is proven today, what is planned and what is not proven; explicit rows for gVisor, Hetzner storage and load balancers, GitHub rate limits, real model behaviour and Docker-in-Docker. Check every claim against the code and tests.
3. Link both from README.md and docs/environments.md.
4. Follow only dev-setup.md as a normal user in an empty Debian 13 container with its own Docker daemon, up to a green make dev-e2e; fix every deviation in the docs. Kind is not part of this: its clean run was deferred in TASK-1.13.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Clean-machine run, 2026-12-18: empty Debian 13 container with its own Docker daemon, normal user, prerequisites installed as documented, clone of main at cfe133f. make dev-up 1 min 14 s, make dev-e2e 2 min 27 s, passed. Also checked there: make tools, generate-check and test without a C compiler; recovery from bad tokens and after dev-reset.
Deviations fixed in the docs: the Forgejo link gave 404 without a login; Debian's Go package works, because it downloads the version in go.mod.
Not covered: the clone over SSH (a git bundle was used), logging out and in for the docker group, systemd, the .wslconfig steps, and kind on a clean machine (deferred in TASK-1.13). make doctor reported the WSL2 kernel of the host.

Commit ids changed on 2026-12-18, when the history was rewritten to the GitHub noreply address before the first push: cfe133f is now 5add1d2.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
docs/dev-setup.md now goes from an empty machine to a passing hello-path test: prerequisites, WSL2 settings, first run and one troubleshooting table; the reference sections stay. The new docs/dev-parity.md has a summary and one table per tier T0 to T3 of what is proven, planned and not proven, with gVisor, Hetzner storage and load balancers, GitHub rate limits, real models and Docker-in-Docker. README.md and docs/environments.md link to it. Verified by following the docs in an empty Debian 13 container up to a green make dev-e2e. Remaining: kind on a clean machine, deferred in TASK-1.13.
<!-- SECTION:FINAL_SUMMARY:END -->
