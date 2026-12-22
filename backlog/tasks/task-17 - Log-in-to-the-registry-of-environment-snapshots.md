---
id: TASK-17
title: Log in to the registry of environment snapshots
status: Done
assignee:
  - '@claude'
created_date: '2026-12-20T19:51:00Z'
updated_date: '2026-12-22T10:28:50Z'
field_updated_at:
  status: '2026-12-22T10:28:50.613Z'
  assignee: '2026-12-22T09:04:08.811Z'
  content: '2026-12-22T10:28:50.614Z'
labels:
  - sandbox
  - kubernetes
dependencies:
  - TASK-12.6
references:
  - internal/environment/registry.go
  - deploy/helm/tada/values.yaml
modified_files:
  - cmd/orchestrator-worker/provider.go
  - deploy/helm/README.md
  - deploy/helm/tada-sandboxes/templates/admission.yaml
  - deploy/helm/tada/templates/orchestrator-worker.yaml
  - deploy/helm/tada/values.yaml
  - deploy/helm/values-prod.yaml
  - deploy/helm/values-staging.yaml
  - dev/affected/rules.go
  - dev/e2e/snapshots_test.go
  - dev/kind/app.sh
  - dev/kind/e2e.sh
  - dev/kind/lib.sh
  - dev/kind/policies-test.sh
  - dev/kind/snapshots-registry.conf
  - dev/kind/snapshots-registry.sh
  - dev/kind/up.sh
  - >-
    docs/adr/0028-a-job-in-the-cluster-publishes-snapshots-and-alone-may-write-them.md
  - docs/architecture/deployment.md
  - docs/architecture/services.md
  - docs/dev-parity.md
  - docs/dev-setup.md
  - docs/environments.md
  - docs/threat-model.md
  - internal/environment/README.md
  - internal/environment/registry.go
  - internal/environment/registry_test.go
  - internal/sandbox/README.md
  - internal/sandbox/kubernetes/env.go
  - internal/sandbox/kubernetes/kubernetes.go
  - internal/sandbox/kubernetes/kubernetes_test.go
  - internal/sandbox/kubernetes/pod.go
  - internal/sandbox/kubernetes/unit_test.go
priority: medium
type: feature
ordinal: 65000
workflow_history:
  - at: '2026-12-22T09:04:08Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T10:28:50Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A snapshot has the dependencies of a repository in it, and later those of private ones, so its registry must not be open to everybody. orchestrator-worker reads manifests without a login (internal/environment/registry.go), and the pods of sandboxes name no credentials for the pull. Today that works only with the open registry of kind. A sandbox must never be able to see the login.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 orchestrator-worker reads snapshots from a registry that refuses anonymous requests
- [x] #2 The nodes pull the snapshot of a sandbox from the same registry
- [x] #3 The login can only read, is in a Secret, and can be changed without a new image
- [x] #4 A test shows that a sandbox can neither read the login nor reach the registry
- [x] #5 A wrong or expired login gives an error that names the cause, and not "there is no snapshot"
- [x] #6 docs/threat-model.md and docs/environments.md name the new credential
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/environment: Registry reads its login from a Docker configuration file (Secret of type kubernetes.io/dockerconfigjson) for every request, so a change needs no restart; errors say whether the login is missing, refused (wrong or expired) or may not read
2. internal/sandbox/kubernetes: PullSecret on each pod, so that the kubelet pulls with it and no container gets it; an error of the pull names the login
3. Chart tada: snapshots.loginSecret, mounted by orchestrator-worker, and its name for the pods. Chart tada-sandboxes: the API refuses pods that would put a Secret in a variable
4. kind: the front of the registry refuses anonymous reads; accounts snapshot-reader (GET and HEAD) and env-builder (writes, ADR-0028); app.sh makes the Secret in both namespaces
5. Tests: unit tests, kind-policies for the registry, dev/e2e for pull, refused login and a sandbox that looks for the login
6. docs: environments, threat model, architecture, README files, dev-parity
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
TestSnapshotLogin and kind-policies pass in kind: the registry answers 401 without a login, the reader gets 200 for GET and 401 for POST and DELETE; the node pulls after the image was removed from it; with a wrong or missing Secret the sandbox fails with the cause; a changed Secret works at once; neither the password nor its base64 form is in the sandbox, and the registry does not answer there.
The test registry of kind is shared: a branch without this change cannot read from it once make kind-app of this branch ran. Merging main there solves it.

make check on 21efbac, before the merge of main: dev-e2e, kind-e2e, kind-sandbox-test, kind-gvisor-test and bugfix-test passed. The user then asked to skip the rest: gates-test was stopped before its end; pilot-test and environment-test did not run. After the merge (18e413d) only the unit tests, the build and the secret scan ran.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The registry of snapshots asks everybody for a login. orchestrator-worker reads manifests and the nodes pull with one read-only login, from a Secret of type kubernetes.io/dockerconfigjson in each of the two namespaces; the worker reads it at every request, so a change needs no new image and no restart. Errors say whether the login is missing, wrong or expired, or may not read. No container of a sandbox gets the login, and the API refuses sandbox pods that take variables from a Secret. Only the publishing job can write (ADR-0028). Only basic auth is supported, not registries that hand out tokens.
<!-- SECTION:FINAL_SUMMARY:END -->
