---
id: TASK-4
title: Authentication and network policies between internal services
status: To Do
assignee: []
created_date: '2026-12-18T13:21:00Z'
updated_date: '2026-12-19T20:42:00Z'
labels:
  - security
milestone: m-1
dependencies:
  - TASK-1.15
references:
  - docs/threat-model.md
  - plans/01-platform-plan-v3.md
priority: high
type: feature
ordinal: 33000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Temporal has no authentication in our set-up, so whoever reaches it can start workflows and send approval signals. The kind cluster has no network policies of tada itself, so every pod reaches every other. Sandboxes with hostile code will join this network in phase 1. Open item O4 of the threat model; threat T24.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Network policies in the Helm charts deny ingress and egress by default and allow only documented connections
- [ ] #2 A test in kind shows that a pod in the place of a sandbox cannot reach Temporal, Postgres, object storage or the Kubernetes API
- [ ] #3 Only the services that need Temporal can use it, shown by a test that is refused for another service
- [ ] #4 Each service has its own credentials for object storage and Forgejo, with only the rights it needs
- [ ] #5 What compose does not enforce is listed in docs/dev-parity.md
<!-- AC:END -->
