---
id: TASK-42
title: >-
  Services have their own database roles, and connections between them are
  encrypted
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-26T11:02:28Z'
updated_date: '2026-12-27T21:10:10Z'
field_updated_at:
  status: '2026-12-27T13:51:49.338Z'
  assignee: '2026-12-27T13:51:49.338Z'
  content: '2026-12-27T21:10:10.817Z'
labels:
  - security
dependencies: []
references:
  - docs/threat-model.md
modified_files:
  - db/migrations/00053_a_role_for_each_service.sql
  - deploy/helm/tada-deps/charts/postgres/files/roles.sh
  - dev/schema/roles_test.go
  - dev/schema/reach_test.go
  - >-
    docs/adr/0049-which-connections-between-services-are-encrypted-and-who-may-use-temporal.md
priority: medium
type: feature
ordinal: 128000
workflow_history:
  - at: '2026-12-26T11:02:29Z'
    status: To Do
  - at: '2026-12-27T13:51:49Z'
    from: To Do
    status: In Progress
  - at: '2026-12-27T18:19:31Z'
    checked: {ac: [1]}
  - at: '2026-12-27T19:21:44Z'
    checked: {ac: [3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threat T24. api, orchestrator-worker and model-gateway share one role in Postgres, so a flaw in one of them reaches all tables of tada. Connections to Postgres, MinIO and Forgejo are not encrypted, so whoever can read the network of the platform server reads passwords and code. Every certificate for Temporal gives all rights there, so a flaw in api can send any signal. All three were left open when TASK-4 [Internal services] and TASK-5 [Audit log] were done.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each service has a role in Postgres with only the rights that it needs, and a test tries for each what it must not do
- [ ] #2 It is decided in an ADR, for the pilot and for a cluster, which connections are encrypted and whether Temporal gets an authoriser, and what was decided is built
- [x] #3 docs/threat-model.md, docs/architecture and the runbook for changed secrets match
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Find out from the code which queries each service can reach (db/queries/services.json, kept equal to the code by a unit test), and from those which rights it needs. Services with a connection: api, orchestrator-worker, model-gateway, mcp-gateway, backlog-tools, integrations; audit-copier has tada_audit already.
2. A role for each service: tada_<service>, made by roles.sh; one without a password cannot log in. A migration gives each role its rights: by table for reading, adding and deleting, by column for changing. Nobody gets rights on a new table by default. tada_service loses its rights and its login; only local tests and branches from before keep it, as a member of all the others.
3. Tests on a throwaway Postgres: every query of a service works with its role, every right is needed by one of them, and each role is refused what it must not do. The append-only tables stay append-only for all.
4. Use the roles in compose, the charts, kind and the pilot (secrets.sh, new-secrets.sh, its rehearsal). A new password for each in the runbooks for updating and for changed secrets. Nothing is deployed.
5. ADR, Proposed: which connections are encrypted, for the pilot and a cluster, and whether Temporal gets an authoriser. The owner decides before anything of it is built.
6. Threat model, architecture, environments, runbooks. make check once on the final combination, draft pull request ready for review.

7. Second pull request, ADR-0049 as the owner accepted it on 2026-12-27.
   a. Temporal: the API for the hello path goes, and the end-to-end test starts the workflow itself, as orchestrator-worker. api loses its certificate, Secret, network and policy.
   b. Cluster: WireGuard in Cilium for kind. make kind-policies shows on two nodes that a request between them is not readable on the network. A line in the requirements for staging.
   c. Pilot: a second WireGuard interface, wg-servers, on both servers. SANDBOX_IP and PLATFORM_IP in common/addresses.env become addresses in the tunnel, so that services, firewalls, SSH of the worker and metrics all go through it; on the private network only its UDP port and the SSH of the server administrator stay. An alert when the tunnel breaks, the rehearsal and the proof, and a runbook for the roll-out and the way back. Nothing is deployed.
   d. Threat model, architecture, runbooks.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Criterion 1 is on main since pull request 181: a role in the database for each service.
Criterion 2, state on 2026-12-27: ADR-0049 is Accepted, and all three parts are built in pull request 182: a WireGuard tunnel between the servers of the pilot, WireGuard in Cilium between nodes, and no Temporal for api.
Seen: two servers of the rehearsal with data moved from the version before 181 with the steps of the runbook, and then passed the steps tunnel, proof, between, database and metrics. On a kind cluster with encryption on, kind-e2e with the protected paths passed, and all tests of kind-sandbox-test; the test of the encryption failed when encryption was off.
Not seen on the final state: bugfix-test, dev-e2e with the protected paths on compose, kind-gvisor-test, scan and a whole pilot-test. The owner decided on 2026-12-27 to merge first and to do one full test run when the performance of the tests is stable (TASK-52). Criterion 2 is checked after that run.
Before the roll-out on the pilot (docs/runbooks/update-pilot.md): a whole pilot-test. The roll-out is not done.
<!-- SECTION:NOTES:END -->
