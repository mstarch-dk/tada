---
id: DRAFT-7
title: 'Scheduled maintenance: upgrades and known vulnerabilities (epic)'
status: Draft
assignee: []
created_date: '2026-12-28T19:35:13Z'
updated_date: '2026-12-28T19:35:13Z'
labels:
  - epic
  - beyond-pilot
dependencies: []
references:
  - docs/research/beyond-the-pilot.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md
  - docs/research/product-owner-review.md
priority: medium
type: feature
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tada looks for vulnerabilities only when a change touches a package. One that becomes known later in a package of main is not found (ADR-0044). Dependency upgrades are a supported type in ADR-0006 that was never built. Both are regular work that nobody enjoys, and suit unattended runs.

Start rule: The pilot has ended, as docs/research/beyond-the-pilot.md defines it. It is useful with one repository, so it need not wait for DRAFT-5 [Connect a repository].

Features to refine into sub-tasks:
- The type dependency upgrade: only the version of a package that is already used changes, with the code that this needs. ADR-0039 says which checks a type gets.
- A regular look for known vulnerabilities in main of each repository.
- Findings and due upgrades become drafts with a source. No second draft for the same thing, and a limit on number and cost.

The owner decides first: may a schedule release work by itself? Recommended: no. ADR-0040 leaves the release to a person, and a person can release many drafts at once.

Not in this epic: other scheduled work, such as sweeps for technical debt, webhooks, and updates of tada's own packages, which docs/supply-chain.md describes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A vulnerable package in main of a test repository becomes one draft, and a second look makes no other one
- [ ] #2 An upgrade goes from the draft to a merged pull request in a real repository
- [ ] #3 A change of this type that does more than the upgrade needs is stopped
<!-- AC:END -->
