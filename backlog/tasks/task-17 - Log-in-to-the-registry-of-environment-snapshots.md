---
id: TASK-17
title: Log in to the registry of environment snapshots
status: To Do
assignee: []
created_date: '2026-12-20T19:51:00Z'
labels:
  - sandbox
  - kubernetes
dependencies:
  - TASK-12.6
references:
  - internal/environment/registry.go
  - deploy/helm/tada/values.yaml
priority: medium
type: feature
ordinal: 65000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A snapshot has the dependencies of a repository in it, and later those of private ones, so its registry must not be open to everybody. orchestrator-worker reads manifests without a login (internal/environment/registry.go), and the pods of sandboxes name no credentials for the pull. Today that works only with the open registry of kind. A sandbox must never be able to see the login.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 orchestrator-worker reads snapshots from a registry that refuses anonymous requests
- [ ] #2 The nodes pull the snapshot of a sandbox from the same registry
- [ ] #3 The login can only read, is in a Secret, and can be changed without a new image
- [ ] #4 A test shows that a sandbox can neither read the login nor reach the registry
- [ ] #5 A wrong or expired login gives an error that names the cause, and not "there is no snapshot"
- [ ] #6 docs/threat-model.md and docs/environments.md name the new credential
<!-- AC:END -->
