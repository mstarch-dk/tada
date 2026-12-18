---
id: TASK-1.19
title: Evaluate MCP gateways (test matrix)
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T21:19:00Z'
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
- [x] #1 Candidates run locally with two sample MCP servers: IBM ContextForge, Docker MCP Gateway and agentgateway, plus any other candidate found
- [x] #2 A test matrix is executed per candidate: unauthenticated request refused by default; tool-level allow and deny per token; short-lived per-run tokens; audit log fields; secret injection; detection or pinning of changed tool definitions; output size and rate limits; licence; maintenance activity; resource footprint
- [x] #3 docs/research/mcp-gateways.md records results with evidence (commands and outputs), not summaries of marketing claims
- [x] #4 A recommendation names the best candidate, the gaps tada must cover in its own policy layer, and a fallback
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Derive the requirements from plan v3 section 8.1 and threats T04, T05, T08 and T18.
2. Survey candidates, pin versions, record licence and maintenance.
3. Run each candidate in containers with two sample MCP servers, one of which can change its tool definitions, and needs a secret.
4. Run the same test matrix against each; keep scripts and raw outputs in docs/research/mcp-gateways-run.
5. Write docs/research/mcp-gateways.md with a recommendation, gaps for tada's policy layer and a fallback.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Run on 2026-12-18 in containers without internet: agentgateway 1.8.1, ToolHive vMCP 0.81.0 (added), ContextForge 1.1.3 and Docker MCP Gateway 0.44.3, each with two sample servers. Scripts and raw outputs are in docs/research/mcp-gateways-run. mcpproxy-go was read about, not run. Footprint is one idle instance; no load test and no Kubernetes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
docs/research/mcp-gateways.md recommends agentgateway with a policy service of tada behind its ExtMcp hook, and ToolHive vMCP as the fallback. A stand-in policy service showed that the hook can refuse changed tool definitions at call time, and that calls fail closed without it. No candidate pins definitions with approval. The Docker gateway is archived and cannot tell runs apart. A ContextForge token limited to one virtual server reached other public tools through /mcp. The report lists the gaps that tada must cover. Next: TASK-1.20 records the choice.
<!-- SECTION:FINAL_SUMMARY:END -->
