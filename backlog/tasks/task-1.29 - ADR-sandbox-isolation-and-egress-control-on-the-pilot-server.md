---
id: TASK-1.29
title: 'ADR: sandbox isolation and egress control on the pilot server'
status: To Do
assignee: []
created_date: '2026-12-18T13:21:00Z'
labels:
  - security
  - adr
milestone: m-0
dependencies:
  - TASK-1.15
references:
  - docs/threat-model.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: docs
ordinal: 30000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The phase 1 pilot runs agents on a real repository on a single Hetzner server. Plan v3 section 7 requires gVisor and default-deny egress in production, but section 14 postpones Cilium to the growth path and gVisor until there is a Kubernetes node pool. Without a decision, the first real run could happen with neither, next to the platform credentials. Open item O1 of the threat model; threats T06, T10 and T24.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The ADR compares options for running sandboxes on the pilot server on isolation, egress enforcement, separation from platform credentials, effort and cost
- [ ] #2 The decision says how egress is denied by default, including DNS, the Hetzner metadata address and the addresses of the node itself
- [ ] #3 The decision says whether sandboxes share a machine with services that hold credentials; if they do, the owner accepts that risk explicitly
- [ ] #4 What Hetzner serves at its metadata address is verified against its documentation or on a server
- [ ] #5 Plan v3 has a dated note that resolves the difference between sections 7 and 14
- [ ] #6 Status is Accepted with the owner as decider
<!-- AC:END -->
