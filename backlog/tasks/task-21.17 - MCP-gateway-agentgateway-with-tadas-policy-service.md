---
id: TASK-21.17
title: 'MCP gateway: agentgateway with tada''s policy service'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:38Z'
updated_date: '2026-12-22T21:44:40Z'
field_updated_at:
  status: '2026-12-22T21:41:33.357Z'
  assignee: '2026-12-22T21:41:33.357Z'
  content: '2026-12-22T21:44:40.081Z'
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
  - at: '2026-12-22T21:41:33Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. DONE: small experiment with agentgateway 1.8.1 (see the notes): matching of request and result, identity of the run, methods that pass the hook by.
2. Run token for tools: audience mcp-gateway, claim tools from the agent definition, a key id for agentgateway; no token for an agent without tools.
3. Migration: tool_definitions (append-only), tools (what a server offers now and what a person approved), tool_calls.
4. internal/mcpgateway + cmd/mcp-gateway: the ExtMcp hook over gRPC with its own login, public run keys as JWKS, decisions (run active, allowlist, pinning, arguments, number of calls), results (limit, label, flag), and reading definitions on a schedule.
5. Approval by a person: api and tada tools.
6. agentgateway with one configuration for compose and kind; the servers come from the environment. Fixture MCP server only in dev. Sandboxes reach only its MCP port.
7. make mcp-test with the real agentgateway: allowlist, pinning, ended run, other token, hook down, malicious output, changed description; e2e in compose and kind.
8. Rules in dev/affected, diagrams, threat model, supply chain, ADR-0015 results.
9. make check, pull request. Criterion 6 stays open: prepare the pilot step only.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Experiment, 2026-12-22, agentgateway 1.8.1, stateless mode, throwaway containers.
- Request and result ARE matched reliably. The request hook may return metadata, which CEL then sees as mcpGuardrails.<key>, and agentgateway evaluates the metadata of the processor again for the result. With "call: mcpGuardrails.call" in the configuration, the id of the row in tool_calls comes back with the result. Tried with 8 calls at the same time that had the same JSON-RPC id and no trace: all matched. The sandbox cannot set it.
- Identity of the run: "claims: jwt" in the metadata gives the hook the checked claims (run_id, step_id, tools) with every request and result. The run token itself is removed and does not reach the MCP server, which gets its own key.
- Methods without a rule in the configuration pass the hook by, so the rule is "*". Even so, completion/complete and resources/subscribe have no request hook (code), so the route must allow only the methods that tada uses.
- JSON-RPC errors and notifications of an MCP server pass the hook by (code): their text is neither limited nor labelled.
- agentgateway demands a key id (kid) in the token and in the key set.
<!-- SECTION:NOTES:END -->
