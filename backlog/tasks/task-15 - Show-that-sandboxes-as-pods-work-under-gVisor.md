---
id: TASK-15
title: Show that sandboxes as pods work under gVisor
status: To Do
assignee: []
created_date: '2026-12-20T19:51:00Z'
labels:
  - sandbox
  - kubernetes
dependencies:
  - TASK-12.6
references:
  - docs/dev-parity.md
  - internal/sandbox/README.md
  - dev/kind/sandbox-test.sh
priority: medium
type: task
ordinal: 63000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
No sandbox has run as a pod under gVisor. kind uses runc, so a green `make kind-sandbox-test` says nothing about the isolation that protects the node from hostile code (threat T06), nor whether sandbox-launcher reads the kernel, the mounts and the limits of gVisor correctly. If it does not, it refuses every pod, which is safe, but nothing starts. docs/dev-parity.md, section gVisor, lists what is open. This must be done before the first sandbox on a real cluster; the pilot uses Docker and does not wait for it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The contract test of internal/sandbox/sandboxtest passes on a cluster with the handler runsc and without SANDBOX_ALLOW_WITHOUT_GVISOR
- [ ] #2 A pod on a node without gVisor is refused before any code of a run starts
- [ ] #3 The limits on processes, memory and directories hold under gVisor, and the way each of them ends a sandbox is documented
- [ ] #4 The network policies block the same destinations as in kind
- [ ] #5 OpenHands finishes a run with the fake model in such a pod
- [ ] #6 docs/dev-parity.md says what is proven now and what is still open
<!-- AC:END -->
