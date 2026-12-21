---
id: TASK-16
title: Publish environment snapshots to a registry for a cluster
status: To Do
assignee: []
created_date: '2026-12-20T19:51:00Z'
labels:
  - sandbox
  - kubernetes
dependencies:
  - TASK-12.6
references:
  - internal/environment/README.md
  - dev/kind/snapshots.sh
  - docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md
priority: medium
type: feature
ordinal: 64000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
In a cluster, orchestrator-worker finds the environment of a repository by its tag in an image registry. Only `make kind-snapshots` fills one, by hand and for fixtures. On a real cluster nothing puts snapshots there, so every run would end with a message for a person. env-builder only leaves its result in the Docker daemon of its own machine. A snapshot is built from code of others and every later run uses it, so who may write to the registry matters (threat T23).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A job builds the snapshot of a repository from its default branch and publishes it, and a run in a cluster uses it without another manual step
- [ ] #2 Only this job can write to the repository of snapshots; orchestrator-worker and the nodes can only read
- [ ] #3 A failed or interrupted build leaves the previous snapshot in use
- [ ] #4 It is documented how to withdraw a snapshot, and how long old ones stay
- [ ] #5 The real addresses replace the placeholders in values-staging.yaml and values-prod.yaml, or it is written down why not yet
<!-- AC:END -->
