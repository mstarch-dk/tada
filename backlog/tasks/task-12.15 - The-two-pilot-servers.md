---
id: TASK-12.15
title: The two pilot servers
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:57:00Z'
labels:
  - phase-1
  - infrastructure
  - security
milestone: m-1
dependencies:
  - TASK-12.5
  - TASK-4
references:
  - docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md
  - docs/adr/0012-mvp-infrastructure-cut-list-and-growth-path.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 56000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A real repository may only run on the servers of ADR-0005, where sandboxes and credentials are apart. How the platform server runs tada's services is still open there. The servers cost money each month: the owner approves the order and the price first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 It is decided and recorded how the platform server runs tada's services
- [ ] #2 Both servers, the private network and both firewalls are created from Terraform, and no secret is in its files or in user data
- [ ] #3 The proof of ADR-0005 passes on the servers themselves, also with the firewall of the sandbox server switched off, and the provider refuses real repositories until it has
- [ ] #4 Nothing is reachable from the internet; people use a VPN
- [ ] #5 Secrets are kept with SOPS, and changing each of them is described and was tried
- [ ] #6 A backup of Postgres and Forgejo was restored on an empty server, and the time is recorded
- [ ] #7 Metrics and logs of both servers are visible, and a full disk or a stopped service raises an alert
- [ ] #8 An update of both servers was done by following a written procedure
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.1: repeat the trial on the sandbox server, with dev/baseline/compare-runtimes.sh and BASELINE_RUNTIME=runsc make baseline-test.

From TASK-12.5: SANDBOX_HOST=ssh://... SANDBOX_IMAGE=... SANDBOX_RUNTIME=runsc go test -tags sandbox ./internal/sandbox/docker runs the contract on the sandbox server. It starts containers in the network of the host and needs alpine and postgres images there. ssh should share one connection (ControlMaster), which makes a call more than twice as fast. Files of a run are kept in memory, so plan memory for them. The provider needs an existing Docker network from which the platform server is reachable.
<!-- SECTION:NOTES:END -->
