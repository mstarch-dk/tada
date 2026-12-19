---
id: TASK-1.20
title: 'ADR: MCP gateway choice'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T07:09:00Z'
labels:
  - adr
  - mcp
milestone: m-0
dependencies:
  - TASK-1.19
  - TASK-1.2
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 21000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Records which gateway tada adopts behind its own policy layer, and what that layer must add.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The decision cites the test-matrix results and lists the gaps the policy layer must close
- [x] #2 Consequences cover egress rules, run-scoped token issuance and audit-log mapping to tool_calls
- [x] #3 Status is Accepted with the owner as decider
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Draft the ADR from docs/research/mcp-gateways.md: the choice, what the policy layer adds, egress, run tokens and the mapping to tool_calls.
2. Update the plan note, the threat model and the ADR index.
3. The owner accepts or changes the decision.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
ADR-0015 is drafted with status Proposed. The plan note and threat model item O9 are prepared and are committed together with the acceptance. Open: the owner's decision (AC 3).

The owner accepted ADR-0015 on 2026-12-19.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0015 is accepted: agentgateway is the only tool endpoint for sandboxes, and tada's mcp-gateway decides on every tool list, call and result through its ExtMcp hook, failing closed. ToolHive vMCP is the fallback. The plan (section 8.1) and threat model item O9 point to it. Not proven: matching a result to its call in tool_calls, Kubernetes, several instances, load and gVisor; phase 2 tests these.
<!-- SECTION:FINAL_SUMMARY:END -->
