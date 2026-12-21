---
id: TASK-19
title: 'Overview posters: platform, security and package'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-21T19:51:00Z'
labels:
  - docs
dependencies: []
references:
  - docs/architecture/README.md
priority: medium
type: docs
ordinal: 67000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The Mermaid diagrams in docs/architecture each answer one narrow question, mostly about flows. A reviewer who wants to know what tada consists of, where it runs, which technologies it uses and what keeps it safe has to combine six files, the threat model and the compose files. The owner asked for a richer overview as SVG. Decided on 2026-12-21: three posters, the pilot as it is with planned parts dashed, and official logos where their terms clearly allow it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/architecture has three SVG posters: platform (components, technologies, protocols, servers), security (guardrails, trust zones, who holds which credential) and package (repository, build, artifacts, environments)
- [ ] #2 Planned parts are dashed, and parts that exist but are not on the pilot are marked
- [ ] #3 Every logo has its source and licence in THIRD_PARTY_NOTICES.md; one without clear terms is replaced by a neutral icon
- [ ] #4 make test fails when a poster names an unknown service, shows the wrong state, misses a service of services.md, or draws a connection that is not allowed
- [ ] #5 The posters are readable at the width of a GitHub page, in light and dark mode
- [ ] #6 README.md, docs/architecture/README.md and CLAUDE.md say where the posters are and when to update them
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Check the facts against origin/main. The rule "no sandbox before the proof" is not merged yet, so the TASK-12.15 branch adds it.
2. Read the terms of the logos and collect them.
3. Draw platform.svg by hand and show it to the owner before the other two.
4. Draw security.svg and package.svg, and write overview.md.
5. Add TestPosters to architecture_test.go: data-service, data-from and data-to in the SVG are compared with the tables in services.md.
6. Render with the Chromium of the pinned mermaid-cli image, compare with compose, firewalls and threat model, break the test on purpose, run make check, open a pull request.
<!-- SECTION:PLAN:END -->
