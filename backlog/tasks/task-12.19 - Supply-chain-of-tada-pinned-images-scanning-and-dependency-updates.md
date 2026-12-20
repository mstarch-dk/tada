---
id: TASK-12.19
title: 'Supply chain of tada: pinned images, scanning and dependency updates'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:34:00Z'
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
- [x] #1 Every image in compose, the charts and the Dockerfiles is pinned by digest, and a check fails on one that is not
- [x] #2 A scan of modules and images finds a seeded vulnerable dependency, and it is recorded when the scan runs and who acts on a result
- [ ] #3 Updates of dependencies, including Dex and OpenHands, are proposed regularly and are tested before they are merged
- [x] #4 An SBOM exists for each image that runs on the pilot
- [x] #5 It is recorded whether signed images are needed for the pilot or wait for Kubernetes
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verified 2026-12-20:
- #2: make scan-test finds GO-2024-3321 (golang.org/x/crypto v0.30.0) with govulncheck in a module and with grype in an image. make scan found six reachable flaws in golang.org/x/net v0.58.0, solved with v0.65.0. When it runs and who acts: docs/supply-chain.md.
- #4: make sbom wrote 11 SBOMs: the 10 images of deploy/pilot-images.txt and tada's own.
- #1, open: all images in deploy/ and the rest of dev/ are pinned, and make test fails on one that is not (tried with compose, a chart and a Dockerfile). Four images in dev/baseline/images are not pinned, because this task may not touch dev/baseline. They are excluded from the check.
- #3, open: make updates proposes them, also for Dex and OpenHands (tried with older versions on the list). The first round, with Grafana, testify and golang.org/x/net, was tested. A test that uses Dex or OpenHands comes only with TASK-9 and TASK-12.7.
- #5, open: ADR-0020 proposes to wait for Kubernetes. The owner has to accept it.

2026-12-20: the owner accepted ADR-0020, so #5 is done: the pilot runs without signed images. Plan v3 does not mention signed images and needs no note; no diagram changes.

2026-12-20: the owner asked to pin the images of dev/baseline here as well, after TASK-12.1 was merged. The exception in the check is gone, so #1 is done. Variants of one image, such as golang with and without alpine, may differ.

2026-12-20: after the merge of TASK-2, make scan found 22 findings in the nginx image of the package mirror, two of them known to be exploited (brotli, libxslt). Solved with nginx-unprivileged 1.31.7-alpine-slim, which has neither. The official nginx has newer versions, but would need an image of our own to run without root. make mirror-test passes; it now uses a curl image as client.
<!-- SECTION:NOTES:END -->
