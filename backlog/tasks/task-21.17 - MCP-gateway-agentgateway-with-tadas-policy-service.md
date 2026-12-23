---
id: TASK-21.17
title: 'MCP gateway: agentgateway with tada''s policy service'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:38Z'
updated_date: '2026-12-23T20:38:56Z'
field_updated_at:
  status: '2026-12-23T20:38:56.635Z'
  assignee: '2026-12-22T21:41:33.357Z'
  content: '2026-12-23T20:38:56.635Z'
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
modified_files:
  - cmd/mcp-gateway
  - cmd/tada/tools.go
  - internal/mcpgateway
  - internal/runtoken
  - internal/runcreds
  - internal/auth
  - db/migrations/00023_tool_calls.sql
  - proto/tada/v1/tool.proto
  - deploy/agentgateway/config.yaml
  - deploy/helm/tada/templates/mcp-gateway.yaml
  - dev/compose/compose.yaml
  - dev/kind/app.sh
  - dev/fakes/mcp
  - dev/e2e/tools_test.go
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
  - at: '2026-12-22T22:52:37Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-23T20:38:56Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Agents have no tools besides their sandbox today. ADR-0015 chose agentgateway with mcp-gateway as tada's policy service behind its hook, and no gateway pins tool descriptions, so mcp-gateway does (open item O9). It is the only tool endpoint a sandbox may reach. Memory and other tools come later; the first tools are the ones phase 2 needs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 agentgateway and mcp-gateway run in compose and kind, and a sandbox reaches tools only through them
- [x] #2 A call is allowed only with the token of a run and a tool on the allowlist of its agent definition; everything else is denied
- [x] #3 Every call is written to tool_calls with run, redacted arguments, size and trace
- [x] #4 A changed tool name, description or schema is blocked until a person approves it again
- [x] #5 T2 tests show the allowlist and the pinning, and fixtures with a malicious tool output and a changed description pass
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

Decisions while building (details in internal/mcpgateway/README.md, results in ADR-0015)
- The token for tools has the audience mcp-gateway and the claim tools; the model token has none. An agent without tools gets no token for them.
- agentgateway runs stateless: no sessions. Tools are named server_tool, so the name of a server has no underscore.
- Pinned are name, title, description, input and output schema and annotations. Definitions are read every minute (5 s in dev), and a list for an agent that shows another one blocks at once.
- Only an administrator with a fresh login approves (tada tools show, approve, block), and approves a hash, so what was read is what is approved.
- Limits: 120 requests a minute and 500 calls for each run, 64 KiB arguments, 256 KiB result. Agents get text only.
- The trace id is that of the run and not the header traceparent, which a sandbox chooses.
- A row that stays pending after its run ended means: outcome unknown.
- supportedAgent() in internal/bugfix is unchanged: it refuses an agent with tools, and no tool exists yet.
- The migration has number 00023, because TASK-29.1 and TASK-21.26 both have a 00021. Renumber if main has another order when this is merged.

Known gap: JSON-RPC errors, notifications and own requests of an MCP server do not reach mcp-gateway. Register only servers that tada runs itself until that is closed.

For TASK-29.7 [Agents read the backlog]
- The identity of the run reaches the server in the headers X-Tada-Run, X-Tada-Step and X-Tada-Repository (the id in the table repositories). agentgateway sets them from the checked token and removes what the agent sent. The server also gets its own key as Bearer token and never the run token. It must take the repository from the header and never from the arguments, and refuse everybody without its key.
- Answer a failure as a result with isError, and keep the list of tools on one page: agentgateway drops nextCursor.
- Still to connect: Tools of the agent definition into runtoken.Claims (settings in internal/bugfix), Credentials.ToolToken into the sandbox and its list of secrets (internal/agentrun), the service agentgateway for the sandbox, mcp_config of OpenHands, and supportedAgent().
- Register the server: definition.Known.Tools, MCP_TARGETS in compose, mcpGateway.targets and the connections in the charts, a key in dev/run-token-keys.sh.

Criterion 6, the pilot: OPEN, needs the owner's yes. Nothing was changed on the servers. It would
- start two more containers on the platform server, agentgateway and mcp-gateway, from images that are pinned in deploy/pilot-images.txt and built by the pilot command;
- open one more address of the platform server for sandboxes: agentgateway on the private network. That is a third gateway port besides model-gateway and forgejo, next to package-mirror, in both firewalls, in the forwarder (SANDBOX_SERVICES of orchestrator-worker and docker-proxy) and in ADR-0005's list;
- add one secret, the key between the two (hook.key), and later one for each MCP server, in new-secrets.sh, platform/secrets.sh and the runbook;
- add networks for agentgateway to mcp-gateway and mcp-gateway to postgres, and the migration 00023;
- extend proof.sh and test/run.sh: from a sandbox, agentgateway answers 401 without a token, and mcp-gateway and its other ports do not answer. The proof must pass again before any run starts, because docker-proxy refuses sandboxes after such a change;
- need make pilot-test before the deployment.
Recommendation: do it together with TASK-29.7. Until then there is no tool to call, and the pilot would only get one more open port.

Evidence for criteria 1 to 5, 2026-12-22
- 1: kind-e2e passed on 85bc5c6: TestTools calls a tool from a sandbox, TestSandboxNetwork shows that a sandbox reaches agentgateway but not mcp-gateway or the MCP server, and kind-policies the same for the services. On compose, both tests ran once: TestSandboxNetwork passed, and in TestTools only the clean-up of its rows failed. The clean-up was rewritten after that and has not run.
- 2, 3, 4, 5: make mcp-test with the real agentgateway (TestAccess, TestPinning, TestHostile, TestParallel), again after the merge with main.
- Not run, because the user decided so: the full dev-e2e, and after the merge with main kind-e2e, protection-test, scan and credentials-test (they had passed before it), kind-sandbox-test, kind-gvisor-test and pilot-test.
- Numbers of the migrations now: main has 00022, this has 00023, TASK-21.26 has 00024. Merge this one before 21.26.

2026-12-23: The criterion for the pilot moved to 21.31 [Phase 2 on the pilot]. All others are met, with the evidence in the notes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Closed on 2026-12-23 by decision of the owner. The criterion for the pilot moved to 21.31 [Phase 2 on the pilot]. All others are met, with the evidence in the notes.
<!-- SECTION:FINAL_SUMMARY:END -->
