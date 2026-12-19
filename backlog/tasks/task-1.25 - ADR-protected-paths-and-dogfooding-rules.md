---
id: TASK-1.25
title: 'ADR: protected paths and dogfooding rules'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T09:38:00Z'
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
- [x] #1 The protected-path list is defined: gate definitions, platform-config and definitions, eval cases, CI configuration, CODEOWNERS and the protected-path list itself
- [x] #2 Enforcement is specified for both Forgejo and GitHub (branch protection, CODEOWNERS with required reviews, signed commits)
- [x] #3 On the seeded fixture setup, a push by the agent service token that touches a protected path is shown to be rejected
- [x] #4 Rules for using tada on its own repo are stated
- [x] #5 Status is Accepted with the owner as decider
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
ADR-0016 is written, status Proposed; criterion 5 waits for the owner.

Evidence, 2026-12-19, commit of this note's parent state:
- AC 1: definitions/protected-paths/common.txt and tada.txt, explained in the ADR.
- AC 2: ADR sections Enforcement in Forgejo, Enforcement on GitHub, Signed commits, Where the hosts differ. Forgejo facts from the source of 15.0.14 and from trying; GitHub facts from its documentation and from read-only API calls (mstarch-dk/tada answers 403 for rules: private on the Free plan). Nothing was tested against GitHub.
- AC 3: make dev-protected-paths: 199 refused pushes, API calls and merges, 3 accepted controls. Without diff.renames=false the test fails on the moved CI file, so it can fail.
- AC 4: ADR section Rules for tada on its own repository.

Checks passed: make test generate-check lint helm-lint diagrams-check secrets. make dev-e2e passed in a separate compose project on other ports, with go run instead of air, and make kind-deps kind-e2e passed in a separate namespace of the running cluster. The shared stacks were not changed. Reason: the machine's limit of 128 inotify instances is used up, so neither air nor a second kind cluster starts next to them.

On acceptance: set status and date in the ADR and index, remove 'proposed' in threat-model.md (T17, O6, O7) and architecture/promotion.md, and add a note to plan v3 sections 3.6 and 5.

The owner accepted ADR-0016 on 2026-12-19, including GitHub Pro for mstarch-dk/tada. The steps listed under 'On acceptance' are done.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0016 (accepted) defines the protected paths, how Forgejo and GitHub enforce them, where the hosts differ, and the rules for using tada on its own repository. The list is machine-readable in definitions/protected-paths/.

The seed now enforces it on the local Forgejos: an own user for agents, one rule for all branches, one rule per run branch, and diff.renames=false in compose and the chart, because a moved protected file passed Forgejo's check. make dev-protected-paths proves it with the agent's token, and runs in dev-e2e and kind-e2e.

Open: nothing is tested against GitHub or changed there. The owner activates GitHub Pro; the rulesets and CODEOWNERS on tada and market-radar follow. TASK-1.24 must provide one Forgejo user per concurrent run and a separate administrator credential. Phase 1 decides how staging is reset without a force push, and adds a check for drift between the hosts and the list. Existing local stacks need make dev-up and make dev-seed (kind: make kind-deps).
<!-- SECTION:FINAL_SUMMARY:END -->
