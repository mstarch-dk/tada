---
id: TASK-21.17
title: 'MCP gateway: agentgateway with tada''s policy service'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:38Z'
labels:
  - phase-2
  - tools
  - security
  - pilot
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - docs/adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md
  - docs/threat-model.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67170
workflow_history:
  - at: '2026-12-22T07:39:38Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Agents have no tools besides their sandbox today. ADR-0015 chose agentgateway with mcp-gateway as tada's policy service behind its hook, and no gateway pins tool descriptions, so mcp-gateway does (open item O9). It is the only tool endpoint a sandbox may reach. Memory and other tools come later; the first tools are the ones phase 2 needs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 agentgateway and mcp-gateway run in compose and kind, and a sandbox reaches tools only through them
- [ ] #2 A call is allowed only with the token of a run and a tool on the allowlist of its agent definition; everything else is denied
- [ ] #3 Every call is written to tool_calls with run, redacted arguments, size and trace
- [ ] #4 A changed tool name, description or schema is blocked until a person approves it again
- [ ] #5 T2 tests show the allowlist and the pinning, and fixtures with a malicious tool output and a changed description pass
- [ ] #6 After the owner's yes, it runs on the pilot, and the proof covers it
<!-- AC:END -->
