---
id: TASK-12.15
title: The two pilot servers
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T18:04:00Z'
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Proposed ADR: how the platform server runs the services, with alternatives
2. Terraform for both servers, the private network and the firewalls; validated and tested without credentials
3. Set-up of both servers as code: host firewalls, Docker, gVisor, docker-proxy, VPN, SOPS, backup and restore, metrics, logs, alerts
4. Local tests in throwaway containers
5. Order plan with prices, runbooks for secrets, restore and updates, diagrams
6. Pull request; then the owner decides about the order. Nothing is ordered before that
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.1: repeat the trial on the sandbox server, with dev/baseline/compare-runtimes.sh and BASELINE_RUNTIME=runsc make baseline-test.

From TASK-12.5: SANDBOX_HOST=ssh://... SANDBOX_IMAGE=... SANDBOX_RUNTIME=runsc go test -tags sandbox ./internal/sandbox/docker runs the contract on the sandbox server. It starts containers in the network of the host and needs alpine and postgres images there. ssh should share one connection (ControlMaster), which makes a call more than twice as fast. Files of a run are kept in memory, so plan memory for them. The provider needs an existing Docker network from which the platform server is reachable.

Prepared up to the order (2026-12-20); nothing is ordered, and no criterion is ticked.

Done: ADR-0024 (Proposed: Docker Compose on the platform server), Terraform, set-up, proof, backup, restore and telemetry in deploy/pilot/, four runbooks in docs/runbooks/, and make pilot-test, which rehearses all of it with two containers in place of the servers.

Open, and where:
- The order: docs/runbooks/set-up-pilot.md has the prices and the accounts that the owner makes.
- On the real servers: Hetzner's Cloud Firewall and metadata address, GitHub login, a mail that arrives, the trial of TASK-12.1 (one single run, because market-radar's checks are heavy), the contract of the sandboxes, a restore with its time, an update by the procedure, and changing each secret.
- The provider does not refuse real repositories before the proof has passed. proof.sh writes /etc/tada/proof on the sandbox server; nothing reads it yet. Criterion 3 needs it.
- The role tada is still a superuser of Postgres; after TASK-5, postgres-databases in deploy/pilot/platform/compose.yaml must use its roles.
- The sandbox server needs 16 GB, not the 8 GB of ADR-0005: files of a run are in memory.

TASK-12.10 was merged without the refusal of criterion 3. Until it exists, the data level none of a new repository keeps runs away from models, and a person must not raise it before the proof has passed.

After TASK-5 (2026-12-20): the platform server uses its roles. Migrations run as tada_migrator, the services as tada_service, audit-copier as tada_audit, each with its own secret; no service has the administrator. This replaces the note above about the superuser. audit-copier copies to a bucket with object lock in MinIO on the same server; backup, restore, rotation and two alerts cover it, and make pilot-test shows it.

Open decision, for TASK-3: how long a hosted environment locks the copies. Until then MinIO's 30 days in the mode governance hold. A locked bucket outside the platform server needs that decision too.
<!-- SECTION:NOTES:END -->
