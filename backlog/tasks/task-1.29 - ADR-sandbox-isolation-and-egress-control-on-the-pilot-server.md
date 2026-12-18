---
id: TASK-1.29
title: 'ADR: sandbox isolation and egress control on the pilot server'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-18T13:21:00Z'
updated_date: '2026-12-18T19:38:00Z'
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
- [x] #1 The ADR compares options for running sandboxes on the pilot server on isolation, egress enforcement, separation from platform credentials, effort and cost
- [x] #2 The decision says how egress is denied by default, including DNS, the Hetzner metadata address and the addresses of the node itself
- [x] #3 The decision says whether sandboxes share a machine with services that hold credentials; if they do, the owner accepts that risk explicitly
- [x] #4 What Hetzner serves at its metadata address is verified against its documentation or on a server
- [x] #5 Plan v3 has a dated note that resolves the difference between sections 7 and 14
- [x] #6 Status is Accepted with the owner as decider
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify facts: Hetzner metadata address, Cloud Firewall and nested virtualisation; gVisor on Docker; Docker network isolation (with a local test)
2. Write ADR-0005 as Proposed: compare five options, recommend one, define default-deny egress (DNS, metadata, node addresses) and the separation from credentials
3. Add dated notes to plan v3 sections 7 and 14, and update the threat model (O1, T10, verified facts)
4. Ask the owner to decide; on acceptance set the status and commit
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
ADR-0005 drafted as Proposed: two servers, gVisor in Docker on a sandbox server without platform credentials, one isolated network per run with a forwarder. Metadata service verified against Hetzner's API documentation, firewall FAQ and the cloud-init source (user data is served there too). Docker network design tested locally with runc: only the forwarder was reachable. Not tested: gVisor, and anything on a Hetzner server. Waiting for the owner's decision (criterion 6).

The owner accepted ADR-0005 with two servers on 2026-12-18.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0005 (Accepted): the pilot uses two Hetzner servers. The platform server holds all credentials; the sandbox server runs only sandboxes, in Docker with gVisor. Egress is denied by default: one isolated network per run, no DNS, and a forwarder to model-gateway, Forgejo and the package mirror. Plan v3 sections 7 and 14 have dated notes, and threat model O1 and T10 are updated.

Verified: Hetzner documentation and cloud-init source for the metadata address; the network design locally with Docker and runc. Not verified: gVisor, the OpenHands image under gVisor, and anything on a Hetzner server. The ADR requires a test on the pilot servers before the first real run. Remaining risk: after an escape, data can leave through Hetzner's DNS resolvers.
<!-- SECTION:FINAL_SUMMARY:END -->
