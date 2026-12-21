---
id: TASK-15
title: Show that sandboxes as pods work under gVisor
status: Done
assignee:
  - '@claude'
created_date: '2026-12-20T19:51:00Z'
updated_date: '2026-12-21T22:18:23Z'
field_updated_at:
  content: '2026-12-21T22:18:23.329Z'
  status: '2026-12-21T22:18:23.329Z'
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
workflow_history:
  - at: '2026-12-21T22:18:23Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
No sandbox has run as a pod under gVisor. kind uses runc, so a green `make kind-sandbox-test` says nothing about the isolation that protects the node from hostile code (threat T06), nor whether sandbox-launcher reads the kernel, the mounts and the limits of gVisor correctly. If it does not, it refuses every pod, which is safe, but nothing starts. docs/dev-parity.md, section gVisor, lists what is open. This must be done before the first sandbox on a real cluster; the pilot uses Docker and does not wait for it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The contract test of internal/sandbox/sandboxtest passes on a cluster with the handler runsc and without SANDBOX_ALLOW_WITHOUT_GVISOR
- [x] #2 A pod on a node without gVisor is refused before any code of a run starts
- [x] #3 The limits on processes, memory and directories hold under gVisor, and the way each of them ends a sandbox is documented
- [x] #4 The network policies block the same destinations as in kind
- [x] #5 OpenHands finishes a run with the fake model in such a pod
- [x] #6 docs/dev-parity.md says what is proven now and what is still open
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A second kind cluster tada-gvisor (dev/kind/gvisor-cluster.yaml, dev/kind/gvisor.sh, make kind-gvisor-test), next to the shared cluster tada, which stays untouched. runsc 20261214.0 from the host's /opt/gvisor is copied into the sandbox node and registered in its containerd; no host change. A third node is tainted and has a handler runsc that is really runc, to show a node without gVisor.
2. Cilium in that cluster with socketLB.hostNamespaceOnly=true: gVisor has its own network stack, so Cilium's socket load balancing never sees its connections to Services (found in the first trial: DNS and every ClusterIP failed).
3. dev/kind/sandbox-test.sh takes KIND_CLUSTER and HANDLER; the Go test sets RequireGVisor under runsc, so SANDBOX_ALLOW_WITHOUT_GVISOR is not used.
4. Run the whole package internal/sandbox/kubernetes (contract, admission, by address, Postgres, node disk) under runsc; fix what differs under gVisor.
5. New test: a pod on the node without gVisor is refused by sandbox-launcher before the command starts.
6. New test: OpenHands in a gVisor pod finishes a run against the real model-gateway in mode fake, with a real Postgres in the test namespace.
7. Document how each limit ends a sandbox under gVisor (internal/sandbox/README.md), and update docs/dev-parity.md, docs/dev-setup.md and the diagram.
8. Rules in dev/affected/rules.go for the new files and the slow test; delete the cluster; make check; PR.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-21, by hand on a first tada-gvisor cluster: the whole package internal/sandbox/kubernetes passed under runsc after four fixes. (1) Cilium: gVisor's own network stack bypasses Cilium's socket load balancing, so no Service answered; socketLB.hostNamespaceOnly=true fixes it. (2) sandbox-launcher refused every pod because gVisor mounts its own tmpfs at /tmp; it now accepts exactly that mount under -gvisor (half the pod's memory, so bounded). (3) Only the pod cgroup limits a gVisor sandbox, and the prepare init container's 1 CPU raised the pod's CPU; it now asks for min(1, CPU of its container). (4) On a node with swap the pod cgroup allows swap, so memory limits swapped instead of failing; gvisor.sh turns swap off for the node's pods, and a real node must have none. TestWithoutGVisor, TestGVisorTmp and TestOpenHands are new; OpenHands fixed go-stockroom with 4 fake calls through the real model-gateway, and the hidden test passed.

2026-12-21: make check on 049a052 passed, with kind-gvisor-test on a fresh cluster in 10m16s (TestContract, TestWithoutGVisor, TestGVisorTmp and TestOpenHands all ran under runsc), kind-sandbox-test, kind-e2e, dev-e2e, sandbox-test and scan. By hand, as the rule of sandbox-test asks: SANDBOX_RUNTIME=runsc and SANDBOX_PROXY=1 make sandbox-test passed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Sandboxes as pods now run under gVisor in a test: make kind-gvisor-test makes the kind cluster tada-gvisor next to the shared one, copies runsc 20261214.0 from /opt/gvisor into its sandbox node (no host change), runs the whole test package of the Kubernetes provider with the handler runsc and RequireGVisor, and deletes the cluster. All six criteria are shown by tests: the contract (#1); TestWithoutGVisor on a node whose runsc is runc, where sandbox-launcher refuses the pod before the command starts (#2); the limits on processes, memory, CPU, directories, gVisor's /tmp and one file, with how each ends a sandbox in internal/sandbox/README.md (#3); the same blocked destinations as with runc (#4); TestOpenHands, where OpenHands fixes go-stockroom with 4 calls through the real model-gateway in mode fake and passes the hidden test (#5); docs/dev-parity.md, section gVisor (#6). Changes that gVisor needed: sandbox-launcher -gvisor accepts the /tmp that gVisor makes itself; the init container asks for no more CPU than its container, because only the pod cgroup limits a gVisor sandbox; Cilium needs socketLB.hostNamespaceOnly=true; a sandbox node must have no swap. Open: the same test on a real node and kernel (T3), and the Cilium values of a real cluster, which do not exist yet and must have socketLB.hostNamespaceOnly.
<!-- SECTION:FINAL_SUMMARY:END -->
