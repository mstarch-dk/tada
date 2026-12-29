---
id: TASK-63.4
title: 'Providers: toolchains put together from parts, with system libraries'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:22Z'
labels:
  - languages
  - environment
dependencies:
  - TASK-63.3
references:
  - docs/research/language-providers.md
  - docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md
  - images/README.md
parent_task_id: TASK-63
priority: high
type: feature
ordinal: 169000
workflow_history:
  - at: '2026-12-29T19:46:24Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
images/ has one fixed Dockerfile for each combination: go, and python-node with Node 22. Sharpquill needs .NET 10 with Node 26, and tada itself Go with Node. One file for each combination and version does not go on for long. There is also no place for a system library that only one repository needs, such as those of SkiaSharp in sharpquill, because images/README.md keeps dependencies of a repository out.

The tools of tada itself are in each image: git, bash, tini, gitleaks and the user 10001. An image is built from the binary without a context, and in a cluster from a registry. The versions stay pinned by digest, and make updates should know them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has accepted the change of ADR-0022
- [ ] #2 An environment names one or more toolchains with their versions, and only versions that tada has reviewed are possible
- [ ] #3 An environment can name system libraries, which are installed when the image is built and never in a run
- [ ] #4 All existing environments use it, and their tests give the same results as before
- [ ] #5 The hash of a snapshot still covers everything that is in it
- [ ] #6 Go with Node, and .NET with Node, build in one image each, and the agent starts in both
<!-- AC:END -->
