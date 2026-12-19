---
id: TASK-2
title: 'Package mirror for sandboxes: allowed sources and approval of new dependencies'
status: To Do
assignee: []
created_date: '2026-12-18T13:21:00Z'
updated_date: '2026-12-19T20:42:00Z'
labels:
  - security
milestone: m-1
dependencies:
  - TASK-1.15
references:
  - docs/threat-model.md
  - plans/01-platform-plan-v3.md
priority: high
type: feature
ordinal: 31000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Sandboxes need packages, but a mirror that fetches whatever is asked is a way out for private data (a Go proxy contacts the domain in the module path) and a way in for malicious packages. Needed in phase 1, before the first run on a real repository. Open item O2 of the threat model; threats T10, T15 and T23.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 It is recorded which registries the mirror serves for each supported ecosystem, and how an agent can get a dependency that is not in a lockfile on main
- [ ] #2 A request for a Go module on an unknown host is refused, and a test shows that the host is not contacted, not even through DNS
- [ ] #3 A run can install the locked dependencies of every fixture repository through the mirror
- [ ] #4 A run cannot change what the mirror or cache serves to a later run, shown by a test
<!-- AC:END -->
