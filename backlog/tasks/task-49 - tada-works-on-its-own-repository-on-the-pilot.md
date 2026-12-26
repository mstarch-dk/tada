---
id: TASK-49
title: tada works on its own repository, on the pilot
status: To Do
assignee: []
created_date: '2026-12-26T15:34:19Z'
updated_date: '2026-12-26T15:34:41Z'
field_updated_at:
  content: '2026-12-26T15:34:41.034Z'
labels:
  - pilot
  - security
dependencies:
  - TASK-21
priority: medium
ordinal: 135000
workflow_history:
  - at: '2026-12-26T15:34:21Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner wants the pilot to work on tada itself, and decided on 2026-12-26 to wait with it until TASK-21 [Phase 2] is finished. Until then the pilot could only fix bugs there, and the open work on tada is mostly features, which need the general pipeline and its review (21.24 [Review of the general pipeline]).

Looked at on 2026-12-26, only by reading:
- ADR-0016, rules for tada on its own repository, rule 1: market-radar must have delivered a merged pull request first. The owner has to decide whether the merged change on tada-rehearsal (12.22 [Rehearsal on the pilot]) counts in its place.
- The approval, the review of code owners and signed commits are off on GitHub since 2026-12-19. They must be on before the app gets access. Then each pull request of the owner needs the exception, which skips all rules.
- Rule 6: dev/fixtures has seeded defects and cheating changes with their answers, in the repository that an agent would read. They belong in tada-evals.
- The approval of the first real run (12.17 [Security review]) covers only market-radar.
- About a third of the lines of Go are protected paths, which agents may not change.

sharpquill was looked at as the alternative: tada has no toolchain for .NET, no mirror for NuGet, and no check of test integrity for C#.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner decided on the change of ADR-0016, and gave a yes of their own to runs on tada
- [ ] #2 GitHub enforces the full ruleset on tada, and an attempt with the token of the app was refused
- [ ] #3 No answers to seeded defects or eval cases are in the repository
- [ ] #4 tada has an environment whose tests pass under gVisor, and a readiness report
- [ ] #5 One change by tada on its own repository is merged by a person, and tada recorded it
<!-- AC:END -->
