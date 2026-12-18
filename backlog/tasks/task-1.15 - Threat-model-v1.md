---
id: TASK-1.15
title: Threat model v1
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - security
  - docs
milestone: m-0
dependencies:
  - TASK-1.1
references:
  - plans/01-platform-plan-v3.md
  - plans/03-adversarial-review.md
parent_task_id: TASK-1
priority: high
type: docs
ordinal: 16000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The platform holds provider keys and GitHub credentials, runs untrusted code and reads untrusted text (issues, repo content, tool output). Attack paths found after the architecture is built are expensive to fix; this model is written first and drives the sandbox, gateway and protected-path designs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/threat-model.md lists assets: provider keys, GitHub App key, repo contents, product repos, definitions, eval cases, memory, audit log
- [ ] #2 A data-flow diagram shows trust boundaries across the sandbox, model gateway, MCP gateway, Forgejo, GitHub, Temporal, object storage and UI
- [ ] #3 The threat list covers at least: prompt injection via issues, repo content, web and tool output; sandbox escape; credential theft via the gateways; malicious dependencies; tampering with definitions, gates or eval cases; webhook spoofing; cache and snapshot poisoning; poisoned memory; MCP tool-description injection
- [ ] #4 Each threat records impact, likelihood, mitigation, owning phase and a test idea
- [ ] #5 A lethal-trifecta analysis (private data, untrusted content, outbound channel) is done for each starter agent role
- [ ] #6 Assumptions and out-of-scope items are stated; every open item is tracked as a backlog task or explicitly accepted
- [ ] #7 The owner has reviewed and signed off the document
<!-- AC:END -->
