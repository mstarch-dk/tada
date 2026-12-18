---
id: TASK-1.12
title: Helm baseline and backing services in kind (values-kind)
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T11:20:00Z'
labels:
  - env
  - kind
  - helm
milestone: m-0
dependencies:
  - TASK-1.10
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: medium
type: feature
ordinal: 13000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Production uses the same Helm charts as kind with different values files, which is what makes the kind tier meaningful. The structure and the backing services are set up now so service charts in phase 1 only add to it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 deploy/helm has a documented layout with values-kind.yaml and placeholders for values-staging.yaml and values-prod.yaml
- [x] #2 make kind-deps deploys Postgres with pgvector (simple chart or StatefulSet, no operator yet), Temporal, Forgejo and MinIO into kind with database and bucket names matching the compose stack
- [x] #3 All pods become Ready and a verification script checks connectivity to each backing service
- [x] #4 helm lint passes for every chart
- [x] #5 A short doc lists the configuration keys that differ between compose, kind, staging and prod
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. One umbrella chart, deploy/helm/tada-deps, with a small own subchart each for postgres, temporal, forgejo (used twice: staging and github-standin) and minio. One values file per environment in deploy/helm/; the service chart of phase 1 reads the same files. Resource names equal the compose service names, so addresses are the same.
2. Init scripts for the Temporal schema, Temporal namespace and MinIO buckets move from dev/compose/init into the charts, and compose mounts them from there, so there is one copy. Postgres databases come from values through an idempotent Job, because compose only creates them on an empty volume.
3. Charts only reference Secrets by name. The umbrella chart can create them from values, used by values-kind only; staging and prod bring their own.
4. make kind-deps installs and waits; make kind-deps-check connects to every service from a pod and compares databases and buckets with what compose creates.
5. make helm-lint lints every chart, and the umbrella chart with every values file, and checks that image versions equal compose. Run it in the lint job of CI.
6. docs/environments.md lists the configuration keys that differ; update dev-setup.md and the READMEs.
7. Verify from an empty namespace, after a repeated install and after a pod restart; verify that compose still starts.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Found and fixed while testing:
- A replaced Temporal pod tried to join its dead predecessor, whose address is in the cluster_membership table, and exited once after the 30 s join limit. The server now advertises 127.0.0.1, which is correct while all its services are in one pod. Three pod replacements in a row: no restart.
- Charts without replicas do not undo a manual scale-down on the next install, so replicas is set explicitly.

Verified on 2026-12-18: fresh install (49 s with image download, 26 s without), repeated install (1 s), all pods deleted and recreated, database added by an upgrade, db migration over a port-forward, a workflow started and terminated. deps-check fails when MinIO is stopped or an extra database exists. The staging and prod renderings pass a server-side dry run in kind; they were not installed. make dev-up and dev-seed-check pass with the moved init scripts. The CI step has not run on GitHub yet.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
deploy/helm/tada-deps is an umbrella chart with own small subcharts for Postgres with pgvector, Temporal, Forgejo (staging and github-standin) and MinIO, with one values file per environment. make kind-deps installs it, make kind-deps-check uses every service from a pod and compares databases and buckets with compose, and make helm-lint lints all charts with all values files and checks that image versions equal compose; it also runs in the CI lint job. Temporal and MinIO init scripts now live in the charts and compose mounts them from there. docs/environments.md lists the keys that differ.

Open for staging: values-staging and values-prod are placeholders, and the role tada is a superuser because migration 00001 creates the vector extension.
<!-- SECTION:FINAL_SUMMARY:END -->
