---
id: TASK-1.21
title: 'ADR: provider terms, credentials and data handling'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T19:27:00Z'
labels:
  - adr
  - compliance
milestone: m-0
dependencies:
  - TASK-1.2
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: docs
ordinal: 22000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The plan wraps vendor CLIs and sends source code to third-party model providers from automated, parallel runs. Whether that use is permitted under the terms, which credential types must be used, and what data may leave must be settled before real code is processed. This has external lead time, so it starts early.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The current commercial and API terms of Anthropic, Hetzner (Inference API), OpenAI and Google are read from primary sources; relevant clauses on automated use, wrapped CLIs and gateways are cited with URL and date
- [x] #2 Decision on credential type is recorded (API or enterprise credentials; consumer-subscription logins not used in sandboxes)
- [x] #3 Per provider: data-retention options (including zero-retention availability) and EU-region endpoint availability are recorded
- [x] #4 A per-repo flag policy for whether code may be sent to providers is defined
- [x] #5 Anything that needs legal or account-manager confirmation is listed separately and marked unresolved until confirmed
- [x] #6 Status is Accepted by the owner, or Proposed with the unresolved items tracked as tasks
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Read the current terms and data policies of Anthropic, Hetzner, OpenAI and Google from their own pages; record clause, URL and date. Anthropic and Hetzner first, because phase 1 uses them.
2. Check the decisive clauses a second time against the page itself.
3. Write the ADR as Proposed: credential type, data handling per provider, per-repository flag, and a separate list of points that need legal or provider confirmation.
4. The owner decides. Unresolved points become tasks only with the owner's approval.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-18: Hetzner added, because ADR-0003 makes it a provider in phase 1. Anthropic and Hetzner matter first; wrapped CLIs are no longer part of phase 1.

2026-12-18: evidence in docs/research/provider-terms.md, with the decisive clauses checked twice; all links work. docs/adr/0004 drafted as Proposed: API credentials only, data level per repository (none, eu, standard), seven open points marked unresolved. Notes in plan v3 sections 13 and 19 prepared. Not read: contracts of Amazon Bedrock and Google Cloud for Claude. Waiting for the owner's decision.

2026-12-18: accepted by the owner, with the seven open points listed as unresolved in the ADR.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0004 is accepted. tada uses only API credentials of its operator, held by the model gateway. Every repository has a data level, with none as default: eu allows only Hetzner, standard allows Hetzner and Anthropic. OpenAI and Google are not approved before phase 3. The clauses behind it are in docs/research/provider-terms.md, read from the providers' own pages on 2026-12-18. Plan v3 has dated notes in sections 13 and 19.

Risks: seven questions for providers or a lawyer are unresolved (U1 to U7 in the ADR). The owner accepts U1, Anthropic's clause on competing products, for own use. U3, the basis for personal data, must be answered before the first repository with data of other people. The owner must accept the data processing agreements of Hetzner and Anthropic before the first real repository.

For later tasks: the pilot repository needs a data level (TASK-1.27), and the gateway needs a route table that enforces it (phase 1).
<!-- SECTION:FINAL_SUMMARY:END -->
