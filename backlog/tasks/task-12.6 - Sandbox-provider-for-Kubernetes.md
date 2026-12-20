---
id: TASK-12.6
title: Sandbox provider for Kubernetes
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T18:28:00Z'
labels:
  - phase-1
  - sandbox
milestone: m-1
dependencies:
  - TASK-12.5
  - TASK-12.10
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md
parent_task_id: TASK-12
priority: medium
type: feature
ordinal: 47000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pilot uses Docker, so this is not needed for the first pull request. It keeps the interface honest: with only one implementation, it would take on the habits of Docker, and the later move to a cluster would become expensive. Plan v3, section 15, wants at least two.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The same contract test passes for both providers
- [x] #2 In kind, Cilium blocks the same destinations as the Docker provider does
- [x] #3 A pod that is deleted during a run leads to a new attempt
- [x] #4 docs/dev-parity.md says what kind does not prove about gVisor
- [x] #5 The whole flow of TASK-12.10 [Fixed bug-fix flow] runs on kind with the fake model, from a work item to a change in staging whose gates passed
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. New package internal/sandbox/kubernetes: one pod per sandbox, with sidecars as containers of the same pod, through the REST API and a WebSocket for exec; no client-go, because the worker holds credentials (T16).
2. New program cmd/sandbox-launcher, copied into each pod by an init container: checks the kernel (gVisor or a user namespace) and the size limits, gives each writable directory to its user, refuses volumes of an image, and sets the limit on processes, which a pod spec cannot express.
3. New chart deploy/helm/tada-sandboxes: the namespace of the sandboxes, a RuntimeClass, a Role for the worker in that namespace only (pods and pods/exec), an admission policy, default-deny network policies with one per permitted service, and the way of the worker to the Kubernetes API.
4. SANDBOX_PROVIDER chooses the provider in orchestrator-worker; kind switches it on.
5. The contract test runs in kind in a throwaway namespace, with a token that has only the rights of the worker. The contract gets a case for a sandbox that disappears (criterion 3).
6. TestSandboxNetwork and TestSweep run in kind too. Update dev-parity, the diagrams, the threat model and dev/affected.
7. After the merge of 12.10: the full bug-fix flow on kind, also with a pod that is deleted during a run.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.5: run sandboxtest.Run (internal/sandbox/sandboxtest) against the Kubernetes provider; it names nothing of Docker. Then set SANDBOX_NETWORK or an equal setting in dev/kind/e2e.sh, where TestSandboxNetwork is skipped now.

The user decided on 2026-12-20 to move the whole flow on kind from TASK-12.10 [Fixed bug-fix flow] to TASK-12.6 [Sandbox provider for Kubernetes], because the cluster has no sandboxes before TASK-12.6. TestFlow in dev/e2e has the place: on kind it expects the message for a person today. The worker image needs git, which the production image does not have yet.

Progress, 2026-12-20, branch claude/task-12-6-k8s-sandbox-a18080 (not pushed): the provider, the launcher, the chart tada-sandboxes and the docs are done. The same contract passed with Docker (make sandbox-test) and in kind (make kind-sandbox-test), including a sandbox that disappears. make kind-e2e passed: TestSandboxNetwork and TestSweep run there with Cilium.

Open: the full flow of TASK-12.10 on kind, after its merge. It finds snapshots through the Docker daemon (environment.Images: Latest and Open); a cluster has none, so they must come from a registry. TestFlow expects no sandboxes in kind and must change. Conflicts to expect: Makefile, cmd/orchestrator-worker/main.go, dev/e2e/run.sh. Nothing has run under gVisor in a pod yet.

Progress, 2026-12-20, after the merge of TASK-12.10 [Fixed bug-fix flow]: make kind-e2e passes with the whole flow. TestFlow deletes the pod of the agent while it works; the first implement step fails, a second one succeeds, the gates pass and the change is in staging. In a cluster, environment.Registry finds snapshots by tag in an image registry; make kind-snapshots puts them in that of kind. The worker has an image of its own with git (stage worker of deploy/Dockerfile, value orchestratorWorker.image).

Open: the final make check after the merge of TASK-5 [Database roles and audit log]. Not built: a login to the registry, and a job that pushes snapshots for a real cluster.

Final checks, 2026-12-20, on d7e783a with TASK-5 [Database roles and audit log] merged: make check passed (dev-e2e, kind-e2e with protected paths, scan, sandbox-test, bugfix-test, gates-test, environment-test; kind-sandbox-test had passed on d6476fa and nothing for it changed). make sandbox-test also passed with SANDBOX_RUNTIME=runsc and SANDBOX_PROXY=1.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Sandboxes can run as pods: internal/sandbox/kubernetes passes the same contract as Docker, sandbox-launcher does what a pod spec cannot say, and the chart tada-sandboxes holds the namespace, the rights of the worker, the Cilium policies and an admission policy. In a cluster the worker finds snapshots in an image registry, and has an image of its own with git. make kind-e2e leads a work item to staging with OpenHands, the fake model and the gates in pods, also when the pod of the agent is deleted while it works. Docker stays the default and the pilot does not change. Not shown: a pod under gVisor (docs/dev-parity.md). Not built: a job that pushes snapshots for a real cluster, and a login to its registry.
<!-- SECTION:FINAL_SUMMARY:END -->
