---
id: TASK-16
title: Publish environment snapshots to a registry for a cluster
status: Done
assignee:
  - '@claude'
created_date: '2026-12-20T19:51:00Z'
updated_date: '2026-12-21T22:38:38Z'
field_updated_at:
  content: '2026-12-21T22:38:38.683Z'
  status: '2026-12-21T22:38:38.683Z'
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
workflow_history:
  - at: '2026-12-21T22:38:01Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-21T22:38:38Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
In a cluster, orchestrator-worker finds the environment of a repository by its tag in an image registry. Only `make kind-snapshots` fills one, by hand and for fixtures. On a real cluster nothing puts snapshots there, so every run would end with a message for a person. env-builder only leaves its result in the Docker daemon of its own machine. A snapshot is built from code of others and every later run uses it, so who may write to the registry matters (threat T23).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A job builds the snapshot of a repository from its default branch and publishes it, and a run in a cluster uses it without another manual step
- [x] #2 Only this job can write to the repository of snapshots; orchestrator-worker and the nodes can only read
- [x] #3 A failed or interrupted build leaves the previous snapshot in use
- [x] #4 It is documented how to withdraw a snapshot, and how long old ones stay
- [x] #5 The real addresses replace the placeholders in values-staging.yaml and values-prod.yaml, or it is written down why not yet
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

Evidence, 2026-12-21: in kind the CronJob's job built and published go-stockroom from the stand-in's default branch in 36 s (localhost:5002/tada-environment@sha256:db5559f8…, tags go-stockroom and go-stockroom-20261221T211132Z-32b9dc943283); the next run skipped it as current, and TestFlow in make kind-e2e passed on that snapshot (AC1). kind-policies: only orchestrator-worker and env-builder reach the registry of snapshots, a sandbox reaches nothing; anonymous POST and DELETE and a wrong password get 401, the login of the Secret 202; no pod but env-builder's mounts snapshot-writer (AC2). TestPublisherKeepsTheOneBefore: a failed upload, a failed manifest and a stopped context leave the tag on the snapshot before (AC3). Withdrawal and retention: internal/environment/README.md#in-a-cluster, ADR-0028, TestPublisher covers withdraw (AC4). Staging and prod: no registry yet; values files and docs/environments.md#to-decide-before-staging say so (AC5).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A CronJob in the cluster runs env-builder publish. For each repository it clones the default branch, installs in a sandbox of its own namespace (tada-builds, a second release of tada-sandboxes that opens only the package mirror), puts the image together without Docker from the toolchain, the agent layer and one layer with dependencies.tar, and pushes it with a tag of its own before the tag with the name moves. It skips a repository whose newest snapshot already has the tip, specification, toolchain and agent. Only the job has the login that may write; in kind a front with nginx refuses writes without it. env-builder withdraw deletes a snapshot; old ones stay until then. Staging and prod have no registry yet, which the values files and docs/environments.md say. ADR-0028. Verified: unit tests against a fake registry, a real publish in kind, kind-policies, and TestFlow in make kind-e2e on the published snapshot. make check passed before the merge of main except a pilot-test that hit another rehearsal's lock and passed when run again; the run after the merge was skipped at the user's request. Follow-ups: TASK-17 (registry login for reading), a retention rule with the first real registry, and who pushes toolchains with a release.
<!-- SECTION:FINAL_SUMMARY:END -->
