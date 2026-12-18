---
id: TASK-1.10
title: kind cluster with Cilium and network policy test
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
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
- [ ] #1 kind config defines 1 control-plane and 2 workers, with one worker labelled and tainted for sandboxes, a local image registry and ingress port mappings
- [ ] #2 Cilium is installed as the CNI (default CNI disabled) and cilium status reports healthy
- [ ] #3 make kind-up completes in under 6 minutes; make kind-down removes everything including the registry
- [ ] #4 A committed test applies a default-deny egress NetworkPolicy and proves a pod cannot reach an external address while an explicitly allowed in-cluster destination still works
- [ ] #5 Running gVisor in kind is documented as optional and off by default, with the WSL2 reason
- [ ] #6 Everything works on this WSL2 machine
<!-- AC:END -->
