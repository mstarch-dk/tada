---
id: TASK-12.19
title: 'Supply chain of tada: pinned images, scanning and dependency updates'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T08:13:00Z'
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A Go tool in dev/supplychain finds every image reference. Its unit test fails on one without tag and digest, so it runs in make test. All references get the digest of the version in use; the chart of tada refuses an image without a digest.
2. deploy/pilot-images.txt names the images of the pilot, with Dex and OpenHands, which no chart installs yet.
3. make sbom writes an SBOM per pilot image with syft. make scan runs govulncheck on the modules and grype on the SBOMs, with a list of accepted findings that expire. make scan-test proves it with a seeded vulnerable module and image.
4. make updates proposes newer versions of images, modules, tools and actions that are at least 7 days old, and can apply the small ones. make supply-chain-due fails when the last round is older than 14 days. No bot or external service.
5. docs/supply-chain.md says when the scan runs, who acts and how an update is tested. An ADR with status Proposed covers signed images.
6. dev/baseline is left alone (TASK-12.1); its unpinned images are reported.
<!-- SECTION:PLAN:END -->
