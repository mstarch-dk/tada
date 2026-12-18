---
id: TASK-1.14
title: Write dev-setup and dev-parity docs
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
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
- [ ] #1 docs/dev-setup.md covers prerequisites, recommended WSL2 settings, first run and troubleshooting
- [ ] #2 docs/dev-parity.md has a table per tier (T0 to T3) of what is and is not proven, including gVisor, Hetzner storage and load balancers, GitHub rate limits, real model behaviour and Docker-in-Docker
- [ ] #3 Someone following only these docs on a clean machine reaches a green hello-path test; deviations found while doing so are fixed in the docs
<!-- AC:END -->
