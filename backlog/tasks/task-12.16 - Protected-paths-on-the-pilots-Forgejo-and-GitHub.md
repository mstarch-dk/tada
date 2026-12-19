---
id: TASK-12.16
title: Protected paths on the pilot's Forgejo and GitHub
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
labels:
  - phase-1
  - security
milestone: m-1
dependencies:
  - TASK-12.15
  - TASK-12.12
references:
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - docs/adr/0014-market-radar-is-the-pilot-repository.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 57000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0016 is built for the local Forgejos only. GitHub does not yet require an approval for main of market-radar, which is condition 5 of ADR-0014. Rules also drift: someone lifts one for a moment and forgets it. Changing the rules of market-radar needs the owner.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 make dev-protected-paths, or the same test, passes against the Forgejo of the pilot
- [ ] #2 The ruleset of ADR-0016 is active on main of market-radar, with CODEOWNERS made from the list
- [ ] #3 With the credential of tada, a merge without approval and a change to .github/workflows are refused by GitHub
- [ ] #4 A regular check compares both hosts with the list and tells the owner about a difference, shown by changing a rule on purpose
<!-- AC:END -->
