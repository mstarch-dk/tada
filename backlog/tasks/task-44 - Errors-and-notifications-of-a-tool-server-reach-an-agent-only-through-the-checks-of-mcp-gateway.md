---
id: TASK-44
title: >-
  Errors and notifications of a tool server reach an agent only through the
  checks of mcp-gateway
status: To Do
assignee: []
created_date: '2026-12-26T11:02:29Z'
labels:
  - security
  - mcp
dependencies: []
references:
  - docs/adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md
  - docs/threat-model.md
priority: medium
type: feature
ordinal: 130000
workflow_history:
  - at: '2026-12-26T11:02:29Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threat T04. agentgateway does not show mcp-gateway the JSON-RPC errors, notifications and own requests of an MCP server, so their text reaches the agent without limit, label or flag. Until this is closed only servers that tada runs itself may be registered. That is a rule for people, and no code enforces it. It has to be solved before the first server of somebody else.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Text in an error, a notification or a request of an MCP server is limited, labelled and flagged like a result, or does not reach the agent
- [ ] #2 make mcp-test has a hostile server for each of the three
- [ ] #3 Until then, registering a server that tada does not run itself is refused or needs an explicit confirmation
<!-- AC:END -->
