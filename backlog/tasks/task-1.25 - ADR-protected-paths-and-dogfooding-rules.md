---
id: TASK-1.25
title: 'ADR: protected paths and dogfooding rules'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T08:12:00Z'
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Read Forgejo 15.0.14's source and GitHub's documentation, and try the rules on throwaway Forgejos (not the shared stack).
2. Machine-readable list: definitions/protected-paths/common.txt (every repository) and tada.txt (additions for tada itself).
3. Extend dev/seed: user tada-agent with its own token on staging; on staging one rule for all branches (only tada's services push and merge) and one rule per run branch (only the agent, protected files refused); protected files also on main of the product. Turn off git's rename detection in both Forgejos (compose and chart), because it hides a moved protected file.
4. dev/seed/protected-paths-test.sh (make dev-protected-paths), also run by dev-e2e and kind-e2e: one probe per pattern, move, delete, other branches, tags, API, with allowed pushes as control.
5. ADR-0016 as Proposed with the list, enforcement per host, differences, dogfooding rules; index, threat model, architecture diagrams, dev-setup, dev-parity.
6. Run all checks on the committed state, with compose and kind isolated from the shared stacks where possible. Ask the owner for the decision.
<!-- SECTION:PLAN:END -->
