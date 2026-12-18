---
id: TASK-1.15
title: Threat model v1
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T13:23:00Z'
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
- [x] #1 docs/threat-model.md lists assets: provider keys, GitHub App key, repo contents, product repos, definitions, eval cases, memory, audit log
- [x] #2 A data-flow diagram shows trust boundaries across the sandbox, model gateway, MCP gateway, Forgejo, GitHub, Temporal, object storage and UI
- [x] #3 The threat list covers at least: prompt injection via issues, repo content, web and tool output; sandbox escape; credential theft via the gateways; malicious dependencies; tampering with definitions, gates or eval cases; webhook spoofing; cache and snapshot poisoning; poisoned memory; MCP tool-description injection
- [x] #4 Each threat records impact, likelihood, mitigation, owning phase and a test idea
- [x] #5 A lethal-trifecta analysis (private data, untrusted content, outbound channel) is done for each starter agent role
- [x] #6 Assumptions and out-of-scope items are stated; every open item is tracked as a backlog task or explicitly accepted
- [x] #7 The owner has reviewed and signed off the document
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Write docs/threat-model.md from plan v3, the adversarial review and the code as it is today: scope, rating scale, assets, Mermaid data-flow diagram with numbered trust boundaries and flows.
2. Threat register with impact, likelihood and owning phase per threat; mitigation and test idea per threat. Cover the categories of AC 3 plus gaps found on the way (provider-side tools, CI secrets on GitHub, gate result forgery, package mirror as outbound channel, internal services).
3. Lethal-trifecta analysis per starter agent role, with an explicit definition of an outbound channel.
4. Controls needed before the first run on a real repository; assumptions, out of scope, accepted risks, open items with a task for each.
5. Render the diagram, check links, IDs and coverage with a script; link the document from README.
6. Ask the owner to approve new tasks for untracked open items and to sign off.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wrote docs/threat-model.md: 11 assets, data-flow diagram, 29 threats, trifecta analysis for all starter roles plus env-builder, minimum controls for the phase 1 pilot, accepted risks and 12 open items.

Checked by script: every threat in the register has a mitigation and a test, all references resolve, all categories of criterion 3 are present. The Mermaid source parses with the Mermaid library; its layout has not been looked at.

Open: criterion 6 needs owner approval for five new tasks (O1 to O5); criterion 7 needs the owner to review and sign. The definition of an outbound channel interprets plan v3 section 8.2, because the literal rule would forbid every agent that writes code. GitHub Actions secrets, the workflows permission and the Hetzner metadata service are from general knowledge, not verified.

The owner approved tasks for O1 to O5: TASK-1.29 (phase 0 ADR) and TASK-2 to TASK-5 (phase 1 and before staging, outside the phase 0 epic). Only the sign-off, criterion 7, is open.

The owner signed off version 1 on 2026-12-18.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added docs/threat-model.md, signed off by the owner: assets, data-flow diagram with trust boundaries, 29 threats with mitigation, phase and test idea, a lethal-trifecta analysis per starter agent role, minimum controls before the first run on a real repository, accepted risks and 12 open items, each with a task. README and the ADR index link to the new work.

Main outcomes: no starter agent gets an outbound channel, with an explicit definition of that term; plan v3 sections 7 and 14 disagree on isolation in phase 1 (TASK-1.29).

Checked: references and structure by script, Mermaid source by parser. Not checked: the rendered layout of the diagram; the statements on GitHub Actions secrets, the workflows permission and Hetzner metadata, which the document marks as unverified.

Follow-ups: TASK-1.29, TASK-2, TASK-3, TASK-4, TASK-5.
<!-- SECTION:FINAL_SUMMARY:END -->
