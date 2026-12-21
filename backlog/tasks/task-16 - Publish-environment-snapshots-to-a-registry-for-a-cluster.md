---
id: TASK-16
title: Publish environment snapshots to a registry for a cluster
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-20T19:51:00Z'
updated_date: '2026-12-21T21:02:00Z'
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. env-builder gets a command publish that runs in the cluster without Docker: the install runs in a Kubernetes sandbox of its own namespace (a second release of tada-sandboxes, tada-builds), and a Publisher puts the image together from the toolchain, the agent layer and one new layer with dependencies.tar, and pushes it with the Distribution API. No new Go module.
2. Builder takes a store: Images (Docker, unchanged) or Publisher (registry). The toolchain and the agent come from the registry of tada's images, by the same tag that Images computes; deploy pushes them.
3. Each build gets a dated tag <name>-<commit12>-<time>; only at the end does the tag <name> move. A failed or interrupted build moves nothing. The job skips a repository whose newest snapshot already has the tip, the toolchain and the agent.
4. The label of a snapshot also names its toolchain and agent.
5. Helm: a CronJob env-builder in the chart tada, with its own ServiceAccount, the writer login from a Secret, network policies (Kubernetes API, both registries, the stand-in in kind, HTTPS outside). The worker and the nodes get no login.
6. kind: a registry for snapshots of its own (registry:3 on 127.0.0.1 only, behind nginx that lets GET and HEAD through and asks a login for everything else), created by deps.sh and up.sh, hosts.toml for the nodes, the login only in the Secret of the job. app.sh pushes toolchains and agent, and starts the job once; make kind-snapshots starts it and waits; kind-e2e uses it.
7. Fixtures in a cluster are cloned from the stand-in over HTTP, with a read token only for that address.
8. env-builder withdraw: move the tag to an earlier snapshot or delete one. Document withdrawal and retention; write down in values-staging and values-prod why the addresses are not real yet (no staging cluster, no registry chosen).
9. Tests: unit tests for Publisher against a fake registry (push, dated tag, tag moves last, failure keeps the old one, skip); policies-test shows that the worker cannot write and a sandbox cannot reach the registry; kind-e2e runs on a snapshot of the job.
10. ADR-0028, README, threat model T23, environments.md, architecture diagrams, dev/affected rules.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: env-builder publish and withdraw (cmd/env-builder/publish.go), environment.Publisher (internal/environment/publish.go) with unit tests against a fake registry, Builder.Store, fixtures over HTTP with a token (FetchWithToken), CronJob env-builder in the chart tada, network.registries in tada-deps, a second release tada-builds of tada-sandboxes, the kind registry tada-snapshots (nginx front with the login, registry:3 on its loopback), make kind-snapshots starts the job and waits, policies-test checks who may write. ADR-0028. Staging and prod: no registry yet, written in the values files and docs/environments.md.
<!-- SECTION:NOTES:END -->
