---
id: TASK-63.4
title: 'Providers: toolchains put together from parts, with system libraries'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:22Z'
updated_date: '2026-12-31T09:20:58Z'
field_updated_at:
  status: '2026-12-31T09:20:58.620Z'
  assignee: '2026-12-30T20:48:08.640Z'
  content: '2026-12-31T09:20:58.620Z'
labels:
  - languages
  - environment
dependencies:
  - TASK-63.3
references:
  - docs/research/language-providers.md
  - docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md
  - images/README.md
modified_files:
  - cmd/env-builder/main.go
  - definitions/README.md
  - definitions/environments/go-postgres-ledger.yaml
  - definitions/environments/go-stockroom.yaml
  - definitions/environments/market-radar.yaml
  - definitions/environments/node-invoicing.yaml
  - definitions/environments/tada-rehearsal.yaml
  - definitions/environments/tada.yaml
  - deploy/Dockerfile.dockerignore
  - deploy/helm/tada/values.yaml
  - deploy/pilot-images.txt
  - dev/agentrun/environment_test.go
  - dev/kind/app.sh
  - dev/kind/snapshots.sh
  - dev/supplychain/images.go
  - dev/supplychain/images_test.go
  - dev/supplychain/updates.go
  - docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md
  - >-
    docs/adr/0053-a-core-that-names-no-language-and-a-provider-for-each-ecosystem.md
  - docs/architecture/package.svg
  - docs/languages.md
  - docs/readiness/go-postgres-ledger.md
  - docs/readiness/go-stockroom.md
  - docs/readiness/market-radar.md
  - docs/readiness/node-invoicing.md
  - docs/readiness/tada-rehearsal.md
  - docs/readiness/tada.md
  - docs/supply-chain.md
  - images/README.md
  - images/embed.go
  - images/go.Dockerfile
  - images/python-node.Dockerfile
  - images/toolchains/base.Dockerfile
  - images/toolchains/dotnet-10.0.Dockerfile
  - images/toolchains/go-1.27.Dockerfile
  - images/toolchains/node-22.Dockerfile
  - images/toolchains/node-26.Dockerfile
  - images/toolchains/python-3.14.Dockerfile
  - internal/environment/README.md
  - internal/environment/environment_test.go
  - internal/environment/image.go
  - internal/environment/publish.go
  - internal/environment/publish_test.go
  - internal/environment/snapshot.go
  - internal/environment/specification.go
  - internal/environment/specification_test.go
  - internal/environment/toolchain.go
  - internal/environment/toolchain_test.go
parent_task_id: TASK-63
priority: high
type: feature
ordinal: 169000
workflow_history:
  - at: '2026-12-29T19:46:24Z'
    status: To Do
  - at: '2026-12-30T20:48:08Z'
    from: To Do
    status: In Progress
  - at: '2026-12-31T08:48:07Z'
    checked: {ac: [1, 2, 3, 4, 5, 6]}
  - at: '2026-12-31T09:20:58Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
images/ has one fixed Dockerfile for each combination: go, and python-node with Node 22. Sharpquill needs .NET 10 with Node 26, and tada itself Go with Node. One file for each combination and version does not go on for long. There is also no place for a system library that only one repository needs, such as those of SkiaSharp in sharpquill, because images/README.md keeps dependencies of a repository out.

The tools of tada itself are in each image: git, bash, tini, gitleaks and the user 10001. An image is built from the binary without a context, and in a cluster from a registry. The versions stay pinned by digest, and make updates should know them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has accepted the change of ADR-0022
- [x] #2 An environment names one or more toolchains with their versions, and only versions that tada has reviewed are possible
- [x] #3 An environment can name system libraries, which are installed when the image is built and never in a run
- [x] #4 All existing environments use it, and their tests give the same results as before
- [x] #5 The hash of a snapshot still covers everything that is in it
- [x] #6 Go with Node, and .NET with Node, build in one image each, and the agent starts in both
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. The owner accepts the changed text of ADR-0022, and of the two places in ADR-0053 that it makes untrue. Nothing below starts before that.
2. images/toolchains/: a base (Debian pinned by digest, with git, bash, tini, make, gitleaks, libfaketime and the user 10001) and one file for each reviewed version of a part: go-1.27, node-22, node-26, python-3.14, dotnet-10.0. A part names the Debian packages it needs, and copies from the image of its publisher, pinned by digest.
3. internal/environment: the specification gets toolchains (name: version) and libraries (names of Debian packages) in place of toolchain. env-builder puts one Dockerfile together, always in the same order, and the tag has the hash of that text. Names of libraries are checked, so that no option of apt gets in. No language is named in the core.
4. Snapshots that exist can still be opened: only loading a specification asks for a reviewed version, not opening a snapshot.
5. dev/kind/app.sh asks env-builder for the tag and the Dockerfile, in place of computing them itself.
6. make updates: the versions of one image in images/toolchains may differ between parts (node 22 and 26), and each stays on its own line. pnpm and Python get an entry.
7. All six environments use it. Compare the reports of the fixtures, tada-rehearsal and tada before and after. The heavy tests of market-radar run once.
8. A test builds Go with Node and .NET with Node, and starts the agent in both.
9. Docs: images/README.md, internal/environment/README.md, languages.md, supply-chain.md, dev-setup.md, architecture. Then make check once, and the pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Trial of 2026-12-30, throwaway images: a Debian base with the parts copied from the images of their publishers works for Go with Node 26, .NET 10 with Node 26, and Python 3.14 with Node 22. 0.7 to 1.1 GB, and 30 to 45 seconds to build. The server of OpenHands answers in all three, with a read-only root, as user 10001 and without a network (runc, not gVisor).
- The pinned Debian image has the address of the archive of its own day in its sources. With it, apt installs the same versions every time, without a second pin. The versions of git, gcc and make are those of the image golang:1.27.5 in use today.
- Node 26 needs libatomic1, which plain Debian lacks and which came along only with gcc. So a part must name its packages itself.
- dev/supplychain allows only one version of node:<n>-trixie-slim in the repository; two parts with Node 22 and 26 need a change there.
- Opening a snapshot checks its specification against the toolchains of the binary. Without a change, the snapshots that exist would no longer open.

Built 2026-12-31. The owner accepted the text of ADR-0022 and ADR-0053 on 2026-12-30.

Evidence for the criteria:
- 2 and 3: TestRefusedSpecifications refuses versions that have no file, exact versions and names of packages that apt would read in another way. A run is not root and does not reach Debian.
- 4: reports with env-builder under gVisor, old against new image, at the same commits: go-stockroom, go-postgres-ledger, node-invoicing, tada-rehearsal and tada (1681 tests) have the same outcomes. market-radar ran once with the new image: 1428 tests, none failed. It has no run with the old image at that commit; the report before had one failure, from the setting of the fixed date in tada.
- 5: the image has it all, and the tag of the toolchain is a hash of the whole Dockerfile (TestDockerfile).
- 6: TestEnvironment, under runc and gVisor: the agent works in Go with Node 26 and .NET 10 with Node 26, and the server of OpenHands answers.

What the comparison found: the old image of Go had tools that came along with it. The tests of tada need ssh-keygen, now under libraries. Go also gets media-types and netbase, which its standard library reads. No longer there: python3, wget, ssh, mercurial and subversion.

Also corrected: make kind-snapshots failed when its job and the scheduled one ended at the same time, because the CronJob deleted it.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
An environment names reviewed toolchains with their versions and the system libraries it needs, and env-builder puts one image together from them. Merged on 2026-12-31 with mstarch-dk/tada#230, after make check had passed. The pilot keeps its snapshots until new ones are built, which needs a yes of the owner.
<!-- SECTION:FINAL_SUMMARY:END -->
