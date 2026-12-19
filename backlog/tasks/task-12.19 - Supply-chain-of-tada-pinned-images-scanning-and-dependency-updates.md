---
id: TASK-12.19
title: 'Supply chain of tada: pinned images, scanning and dependency updates'
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
labels:
  - phase-1
  - security
milestone: m-1
dependencies: []
references:
  - docs/threat-model.md
parent_task_id: TASK-12
priority: medium
type: chore
ordinal: 60000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
From phase 1 on, tada's own services run next to provider keys and an administrator token for Forgejo. A compromised image or module would reach them without any agent being involved (threat T16). Actions and tools are pinned already; images in compose and the charts still use tags. The check belongs in the local checks, since CI is kept small on purpose.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every image in compose, the charts and the Dockerfiles is pinned by digest, and a check fails on one that is not
- [ ] #2 A scan of modules and images finds a seeded vulnerable dependency, and it is recorded when the scan runs and who acts on a result
- [ ] #3 Updates of dependencies, including Dex and OpenHands, are proposed regularly and are tested before they are merged
- [ ] #4 An SBOM exists for each image that runs on the pilot
- [ ] #5 It is recorded whether signed images are needed for the pilot or wait for Kubernetes
<!-- AC:END -->
