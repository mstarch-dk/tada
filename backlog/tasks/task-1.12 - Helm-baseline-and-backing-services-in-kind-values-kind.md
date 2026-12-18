---
id: TASK-1.12
title: Helm baseline and backing services in kind (values-kind)
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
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
- [ ] #1 deploy/helm has a documented layout with values-kind.yaml and placeholders for values-staging.yaml and values-prod.yaml
- [ ] #2 make kind-deps deploys Postgres with pgvector (simple chart or StatefulSet, no operator yet), Temporal, Forgejo and MinIO into kind with database and bucket names matching the compose stack
- [ ] #3 All pods become Ready and a verification script checks connectivity to each backing service
- [ ] #4 helm lint passes for every chart
- [ ] #5 A short doc lists the configuration keys that differ between compose, kind, staging and prod
<!-- AC:END -->
