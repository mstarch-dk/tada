---
id: TASK-51
title: >-
  Structured content of a stranger's tool reaches an agent only as labelled and
  shortened text
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-26T19:47:09Z'
updated_date: '2026-12-26T19:52:37Z'
field_updated_at:
  content: '2026-12-26T19:52:37.278Z'
labels:
  - security
  - mcp
dependencies:
  - TASK-44
references:
  - docs/threat-model.md
  - internal/mcpgateway/README.md
modified_files:
  - dev/agentrun/executors_test.go
  - dev/fakes/mcp/mcp.go
  - docs/threat-model.md
  - internal/mcpgateway/README.md
  - internal/mcpgateway/gateway.go
  - internal/mcpgateway/mcp_test.go
  - internal/mcpgateway/mcpgateway_test.go
  - internal/mcpgateway/result.go
  - dev/agentrun/testdata/model/structured-content.json
priority: medium
type: feature
ordinal: 143000
workflow_history:
  - at: '2026-12-26T19:47:10Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threat T04, left over after TASK-44 [Errors of a tool server]. A tool can answer with structuredContent next to its text. mcp-gateway limits it to 256 KiB and flags it, but an agent gets it without the label for text of strangers, with hidden characters, and beyond the 48,000 characters that text may have. This has to be closed before the first tool server that somebody else runs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 It is measured with the real OpenHands server whether a model sees structuredContent, and what happens when a tool declares an outputSchema and the result has none
- [ ] #2 No unlabelled, hidden or uncut text of a stranger reaches an agent in structuredContent; a hostile server in make mcp-test shows it
- [ ] #3 A definition that a person approved keeps its hash and needs no new approval
- [ ] #4 T04 in the threat model and internal/mcpgateway/README.md describe the new state
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Measure with the real OpenHands server what a model sees of structuredContent, and what happens without it.
2. For tools that return text of strangers: remove structuredContent in checkResult and outputSchema in the list for an agent, after the hash is compared. Turn it into labelled text when the result has no text.
3. A hostile tool in the fixture, make mcp-test and make agentrun-test.
4. T04 and the README; make check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured with OpenHands 1.73.1: a model never sees structuredContent (200 KiB of it add nothing to the request), and a result with nothing else is empty for it. If the tool declares an outputSchema and the result has no structuredContent, OpenHands drops the whole result and says "has an output schema but did not return structured content". TestExecutors/structured_content keeps both facts.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-26T19:52:35Z by @claude

> Remove structuredContent, or turn it into labelled text?

Answered 2026-12-26T19:52:37Z by @claude

> Remove it when the result has text, because no model reads it today and MCP asks servers to repeat it as text. Turn it into labelled text when there is no text, or the agent would get an empty answer. The outputSchema goes from the list for the agent only, after the hash is compared, so approvals stay valid.
<!-- SECTION:QUESTIONS:END -->
