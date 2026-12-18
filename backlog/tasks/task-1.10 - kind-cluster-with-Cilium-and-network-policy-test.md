---
id: TASK-1.10
title: kind cluster with Cilium and network policy test
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T10:02:00Z'
labels:
  - env
  - kind
milestone: m-0
dependencies:
  - TASK-1.1
  - TASK-1.5
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: feature
ordinal: 11000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Kubernetes-specific behaviour (sandbox pods, RuntimeClass, egress policy, Helm packaging) cannot be validated in compose. kind ships a CNI that does not enforce NetworkPolicy, so Cilium is required for the egress rules, which are a core security control, to be testable locally.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 kind config defines 1 control-plane and 2 workers, with one worker labelled and tainted for sandboxes, a local image registry and ingress port mappings
- [x] #2 Cilium is installed as the CNI (default CNI disabled) and cilium status reports healthy
- [x] #3 make kind-up completes in under 6 minutes; make kind-down removes everything including the registry
- [x] #4 A committed test applies a default-deny egress NetworkPolicy and proves a pod cannot reach an external address while an explicitly allowed in-cluster destination still works
- [x] #5 Running gVisor in kind is documented as optional and off by default, with the WSL2 reason
- [x] #6 Everything works on this WSL2 machine
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Tools: pin kind, helm (go install) and kubectl (download, checksum pinned) in tools.mk, so that kind-up needs no system-wide installs. Kubernetes 1.36, the newest version Cilium 1.20 is tested with. make doctor no longer warns when the tools are not on the PATH, only when one that is there is too old.
2. dev/kind/cluster.yaml: 1 control-plane and 2 workers, one labelled and tainted for sandboxes, default CNI and kube-proxy off, ingress ports 8088 and 8443 from dev/doctor/ports.go. Cilium by Helm with its kube-proxy replacement, which hostPort (ingress) needs.
3. dev/kind/up.sh and down.sh behind make kind-up and kind-down: cluster, registry container on localhost:5001, Cilium, health check. Down removes cluster, registry, volumes and, if no other kind cluster exists, the kind network.
4. dev/kind/netpol-test.sh behind make kind-test: prove that everything is reachable without a policy, then apply default-deny egress with one allowed destination and prove that only that one still works. The client runs on the sandbox node.
5. Measure kind-up cold and warm on this machine, try gVisor, document in docs/dev-setup.md. Installing an ingress controller is out of scope.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Versions: Kubernetes 1.36.4, kind 0.33.0, Cilium 1.20.6 with kube-proxy replacement, kubectl and helm pinned in tools.mk.
Verified on this machine: cold kind-up 2 min 5 s plus about 1 min for the first tool install, 93 s with node and registry images present, 5 s on an existing cluster; cilium status healthy on every node, 3 of 3 nodes reachable; a pod without the toleration stays Pending on the sandbox node; an image pushed to localhost:5001 runs in the cluster; a test pod answered on localhost:8088 and 8443; kind-down leaves no containers, network or volumes.
kind-test passes, and fails as it should when Cilium runs with policyEnforcementMode=never.
make doctor: missing kubectl, kind or helm is no longer a warning, because make installs its own copies. This changes behaviour from TASK-1.5. It also recognises the registry's port.
gVisor was documented but not tried.
One Cilium module is degraded in WSL2 (socket-termination, kernel support missing); policies are not affected.
Image pulls in this session used an empty Docker config, because docker-credential-desktop.exe was not on the PATH; docs/dev-setup.md already describes that problem.
No ingress controller is installed; only the port mappings exist.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added a local kind cluster: one control-plane, a normal worker and a labelled and tainted sandbox worker, Cilium as CNI and kube-proxy replacement, an image registry on localhost:5001 and ingress ports 8088 and 8443. make kind-up creates it in about 2 minutes cold (target 6), make kind-down removes it with the registry, and make kind-test proves that default-deny egress blocks an external address and an unlisted pod while an allowed pod stays reachable. kind, helm and kubectl are pinned in tools.mk and need no installation by hand. gVisor is documented as optional and off; it was not tried.
<!-- SECTION:FINAL_SUMMARY:END -->
