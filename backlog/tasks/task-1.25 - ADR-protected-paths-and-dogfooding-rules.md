---
id: TASK-1.25
title: 'ADR: protected paths and dogfooding rules'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - adr
  - security
milestone: m-0
dependencies:
  - TASK-1.2
  - TASK-1.15
  - TASK-1.8
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 26000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Agents must never modify what judges them (gates, definitions, eval cases, CI config), or the quality signal is meaningless. The rule must be enforced by the git hosts, not by convention, before tada works on its own repo or any other.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The protected-path list is defined: gate definitions, platform-config and definitions, eval cases, CI configuration, CODEOWNERS and the protected-path list itself
- [ ] #2 Enforcement is specified for both Forgejo and GitHub (branch protection, CODEOWNERS with required reviews, signed commits)
- [ ] #3 On the seeded fixture setup, a push by the agent service token that touches a protected path is shown to be rejected
- [ ] #4 Rules for using tada on its own repo are stated
- [ ] #5 Status is Accepted with the owner as decider
<!-- AC:END -->
