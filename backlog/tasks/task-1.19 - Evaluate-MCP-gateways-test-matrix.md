---
id: TASK-1.19
title: Evaluate MCP gateways (test matrix)
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - research
  - security
  - mcp
milestone: m-0
dependencies:
  - TASK-1.15
  - TASK-1.7
references:
  - plans/03-adversarial-review.md
parent_task_id: TASK-1
priority: medium
type: spike
ordinal: 20000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Every tool call from every sandbox will go through an MCP gateway, so it is a security boundary. Public comparisons are vendor-adjacent and one benchmark reported gateways serving tools without a token by default, so the claims must be verified by running them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Candidates run locally with two sample MCP servers: IBM ContextForge, Docker MCP Gateway and agentgateway, plus any other candidate found
- [ ] #2 A test matrix is executed per candidate: unauthenticated request refused by default; tool-level allow and deny per token; short-lived per-run tokens; audit log fields; secret injection; detection or pinning of changed tool definitions; output size and rate limits; licence; maintenance activity; resource footprint
- [ ] #3 docs/research/mcp-gateways.md records results with evidence (commands and outputs), not summaries of marketing claims
- [ ] #4 A recommendation names the best candidate, the gaps tada must cover in its own policy layer, and a fallback
<!-- AC:END -->
