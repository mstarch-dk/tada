---
id: TASK-1.18
title: 'ADR: adopt, wrap or build the agent runtime layer'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T19:14:00Z'
labels:
  - adr
  - runtime
milestone: m-0
dependencies:
  - TASK-1.16
  - TASK-1.17
  - TASK-1.15
  - TASK-1.2
parent_task_id: TASK-1
priority: high
type: docs
ordinal: 19000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 1 scope depends on whether tada writes its own sandbox and executor layer, wraps OpenHands or Optio as an executor, or borrows patterns only. Deciding with evidence now avoids rebuilding a commodity part.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The ADR compares the options against explicit criteria (security model, control over credentials and egress, manifest and recording hooks, licence, maintenance risk, effort) using the two study documents
- [x] #2 The decision states consequences for phase 1 scope and for the executor interface
- [x] #3 A revisit trigger is stated
- [x] #4 Status is Accepted with the owner as decider
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Compare the options on the six criteria, with the two studies as evidence.
2. Check Hetzner's inference API and Anthropic's position on Claude Code with other models, from their own documentation.
3. Write the ADR as Proposed: decision, phase 1 scope, requirements for the executor interface, revisit triggers.
4. The owner decides. On acceptance: status Accepted and index row, in one commit with the dated notes in plan v3; extend TASK-1.21 with Hetzner.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-18: docs/adr/0003 drafted as Proposed: thin runtime layer in Go, Claude Code as first executor, OpenHands agent server kept as a later option and as fallback. Waiting for the owner's decision. On acceptance: set status and index row, add dated notes to plan v3 sections 7 and 19 in the same commit, then finalize.

2026-12-18: the owner requires that agents can also run on the Hetzner Inference API. ADR-0003 revised and renamed: Claude Code for Claude models (phase 1), OpenHands agent server for Hetzner models (phase 2, after a trial run), because Anthropic does not support Claude Code with non-Claude models. On acceptance, plan v3 also needs notes in sections 4, 7, 16 and 19, and TASK-1.21 must cover Hetzner.

2026-12-18: the owner wants Hetzner in phase 1 and asked for a choice between OpenHands and an own proxy or gateway. Choice: OpenHands agent server as first executor for both providers, with tada's own small model-gateway in front; Claude Code moves to a later executor. This replaces the two-executor proposal above. ADR-0003 renamed and rewritten, notes in plan v3 prepared (sections 4, 7, 16, 19). Not tested: OpenHands with a model on Hetzner.

2026-12-18: accepted by the owner.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0003 is accepted: tada wraps the open-source OpenHands agent server as its first executor, for Claude models and models on the Hetzner Inference API, behind its own small model gateway and in its own sandbox. No platform is adopted and no own agent loop is written. The ADR compares the options on the six criteria, sets the phase 1 scope and ten rules for the executor interface, and names the revisit triggers.

Changed with it: dated notes in plan v3 (sections 4, 7, 16 and 19), and Hetzner added to TASK-1.21.

Risk: OpenHands has not run with a model on Hetzner. Phase 1 starts with a trial run, which needs a Hetzner inference token from the owner. TASK-1.26 plans an ADR for wrapped CLIs as default executors; it must follow ADR-0003 instead.
<!-- SECTION:FINAL_SUMMARY:END -->
