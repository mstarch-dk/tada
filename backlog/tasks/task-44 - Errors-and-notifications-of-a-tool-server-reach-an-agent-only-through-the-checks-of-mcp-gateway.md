---
id: TASK-44
title: >-
  Errors and notifications of a tool server reach an agent only through the
  checks of mcp-gateway
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-26T11:02:29Z'
updated_date: '2026-12-26T19:14:32Z'
field_updated_at:
  status: '2026-12-26T19:14:26.467Z'
  assignee: '2026-12-26T19:14:26.467Z'
  content: '2026-12-26T19:14:32.475Z'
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
  - at: '2026-12-26T19:14:26Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Test what agentgateway 1.8.1 does with errors, notifications, requests and HTTP errors of a server, and which of its policies see them.
2. Add one last gate to deploy/agentgateway/config.yaml: a transformation of every response on the MCP route. It passes on only a result, which mcp-gateway has checked, and what agentgateway or mcp-gateway themselves refuse. Everything else becomes one fixed text of tada with the number of the error. It fails closed.
3. In mcp-gateway, stop passing on the protocol version of a server when it is not a date.
4. make mcp-test: a hostile server for errors, notifications and requests, and for plain HTTP errors, redirects and a flood, through the real agentgateway and the real configuration.
5. Update the threat model (T04, O18), the README of mcpgateway, ADR 0015 (results), and the admin docs and diagrams where they describe the gap.
6. make check once, then mark the pull request ready.
<!-- SECTION:PLAN:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-26T19:14:27Z by @claude

> Which way closes the gap: a transformation in agentgateway, its extProc hook, or a proxy of tada in front of each server?

Answered 2026-12-26T19:14:28Z by @claude

> A transformation on the route, in the shared configuration. Tested with 1.8.1: it sees every response that goes to a sandbox. extProc does not see HTTP errors of a server, and needs a second protocol. A transformation on a target has no effect on responses. A proxy would change ADR 0015, which wants a policy service and not a proxy.

### Q2

Asked 2026-12-26T19:14:29Z by @claude

> Should the agent get the text of an error, limited and labelled, or not at all?

Answered 2026-12-26T19:14:30Z by @claude

> Not at all. No hook sees an error, so mcp-gateway cannot label, flag or record it. The agent gets a fixed text of tada and the number of the error, and a hint when the number says that the arguments were wrong. MCP wants failures of a tool as a result with isError, and those arrive in full, limited, labelled and flagged.

### Q3

Asked 2026-12-26T19:14:31Z by @claude

> Is anything else of a server passed on without a check?

Answered 2026-12-26T19:14:32Z by @claude

> Yes, found by the test: when a server answers with an HTTP error or a redirect, agentgateway passes on its body and headers as they are, even a forged result. The same gate closes this.
<!-- SECTION:QUESTIONS:END -->
