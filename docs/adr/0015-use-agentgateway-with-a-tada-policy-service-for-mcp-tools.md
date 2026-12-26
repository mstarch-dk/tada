# ADR-0015: Use agentgateway with a tada policy service for MCP tools

- **Status:** Accepted
- **Date:** 2026-12-19
- **Deciders:** Martin Starch

## Context

From phase 2, every tool call from a sandbox goes through one MCP gateway. [Plan v3, section 8.1](../../plans/01-platform-plan-v3.md#81-mcp-gateway-adopt-behind-a-tada-policy-layer) wants to adopt one and put a thin policy layer of tada's own with it. It must refuse calls without a token, limit each run to its tools, keep server keys away from agents, block changed tool definitions, and record every call. This answers open item O9 of the [threat model](../threat-model.md) and concerns threats T04, T05 and T08.

The [study for TASK-1.19](../research/mcp-gateways.md) ran four gateways through the [same tests](../research/mcp-gateways.md#test-matrix):

| | **agentgateway 1.8.1** | ToolHive vMCP 0.81.0 | ContextForge 1.1.3 | Docker 0.44.3 |
| --- | --- | --- | --- | --- |
| **Call without a token** | Open in the smallest configuration, refused once set | Does not start without a choice | Refused | Refused |
| **Tools limited per run** | One rule for all runs | One rule for all runs | Bypassed through `/mcp` | No |
| **Token after expiry** | Works up to 60 seconds longer | Refused | Refused | Does not expire |
| **Changed definition blocked** | No, but the hook can | No | No | No |
| **Output and rate limits** | Both built in | No output limit; rate needs Redis | Plugins | Neither |
| **Outside service decides on each call** | **Yes, tested** | Not found | Not examined | Not examined |
| **State** | Active, Linux Foundation | Active, Stacklok | Active, IBM | Archived |

## Decision

**tada runs agentgateway as the only tool endpoint for sandboxes. Its own service, `mcp-gateway`, sits behind agentgateway's `ExtMcp` hook and decides on every tool list, call and result. If `mcp-gateway` does not answer, the call is refused.**

```mermaid
flowchart LR
  A["Sandbox"] -- "run token" --> G["agentgateway"]
  G -- "asks: ExtMcp, fail closed" --> P["mcp-gateway<br/>(tada)"]
  G -- "own key per server" --> M["MCP servers"]
  P --> D[("Registry, tool_calls")]
```

| agentgateway does | `mcp-gateway` does |
| --- | --- |
| Checks signature, issuer, audience and expiry of the token | Refuses runs that have ended |
| Compares the tool with the list in the token | **Checks the list again,** because the hook is asked before agentgateway's own rule |
| Adds the key of the MCP server | Compares each definition with the approved one |
| Limits the rate per run | Counts calls per run across instances |
| Puts the server name before the tool name | Limits output, flags instructions in it, redacts and records |

The rest of this section is binding for phase 2.

### What the policy layer must add

The gaps found in the study, and how each is closed:

1. **Pinning.** The registry holds the approved hash of name, description and schema. A changed or unknown tool is left out of the list, **and** a call to it is refused. A person approves the difference. `mcp-gateway` also reads the definitions on a schedule, so a change raises an alert before an agent meets it.
2. **Ended runs.** A token cannot be withdrawn and works up to 60 seconds too long, so the state of the run decides.
3. **Arguments.** Repository and run come from the token. A call whose arguments name another repository is refused.
4. **Results.** Over the limit: refused. From an untrusted source: labelled, and flagged when it looks like instructions. The flag is a signal, not a barrier.

### Run tokens

- A run gets a token **for tools only**, with its own audience. It is not valid at `model-gateway`, and the model token is not valid here. A service that sees one token cannot use it elsewhere.
- It holds the run id and the allowed tools as `server/tool`, taken from the agent definition. An empty or missing list allows nothing.
- It expires at the run's time limit at the latest. Who issues and signs it is decided in TASK-1.24.

### Egress

| From | May reach |
| --- | --- |
| **Sandbox** | The MCP port of agentgateway. Not its admin, metrics or readiness ports, not `mcp-gateway`, not an MCP server |
| **agentgateway** | Registered MCP servers, `mcp-gateway`, the public keys of the token issuer, and the collector for logs |
| **MCP server** | Only what that server needs. It accepts connections from agentgateway, and from `mcp-gateway` for reading definitions |

In the pilot, the forwarder of [ADR-0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) gets one more fixed address. agentgateway, `mcp-gateway` and the MCP servers run on the platform server's side, because they hold keys.

### Audit: what goes into `tool_calls`

| Field | Source |
| --- | --- |
| Run id | The token's claim, passed to the hook by agentgateway |
| Server, tool | The hook's request |
| Definition hash | The registry, at the time of the call |
| Arguments | The hook's request, after redaction |
| Decision and reason | `mcp-gateway` |
| Result size, flags | The hook's response |
| Trace id | The request's `traceparent` header |

A row is written **before** the call is passed on, and completed when the result arrives. Two things need care:

- **The hook has no call id,** so request and result must be matched by something agentgateway sends with both, such as the trace id or the session with the JSON-RPC id. This has not been tried.
- **Some outcomes never reach the hook:** refused tokens, and errors from an MCP server. agentgateway's access log goes to the collector and fills these in. A row without a result stays visible as "unknown".

## Consequences

- **Phase 2 builds `mcp-gateway` in Go** against agentgateway's published protocol, as a policy service and not as a proxy. The plan's service list gets one adopted component more.
- **Two services must be up for a tool call.** If either fails, runs wait or fail.
- **tada must test that the gateway is closed.** A test in CI starts the real configuration and expects 401 without a token. Others change one word of a description, stop `mcp-gateway`, and use another run's token.
- **Security releases must be followed closely.** agentgateway had 12 advisories in 2026, four of them about sessions or calls that escaped rules. Version and digest are pinned; tada uses a single route for MCP, and sets a session key.
- **Replacement stays possible.** Agentgateway's types appear only at the edge of `mcp-gateway`. The registry, tokens and decisions do not know the gateway.
- **Not proven yet:** Kubernetes, several instances, load, gVisor, and servers that need OAuth. Phase 2 tests them before real use.
- The connection between agentgateway and `mcp-gateway` needs its own login (TASK-4).

## Results of building it (2026-12-22)

TASK-21.17 [MCP gateway] built both services with agentgateway 1.8.1. [internal/mcpgateway](../../internal/mcpgateway/README.md) describes them. The decision stands. What was open, or is different:

- **Request and result are matched.** The hook gives each request the id of its row in `tool_calls` as metadata, and agentgateway returns it with the result. Calls at the same time with the same JSON-RPC id do not get mixed up.
- **The trace id comes from the run,** as in the rest of tada, and not from the header `traceparent`, which a sandbox can choose.
- **No sessions.** agentgateway runs stateless, so there is no session to steal and no session key.
- **Not every message reaches the hook.** Completion and subscriptions have none, so the route allows only the methods that tada uses. JSON-RPC errors, notifications and requests *from* an MCP server have none either. **Closed on 2026-12-26** in TASK-44 [Errors of a tool server]: agentgateway's own `transformations` on the route see everything that goes to a sandbox, also HTTP errors, and let only a result through. `extProc` was the other candidate, but it skips HTTP errors. Until then, only servers that tada runs itself were allowed.
- **"Unknown" is the status `pending`** of a run that has ended. A call that ends in a protocol error stays that way.
- **The login between the two** is a key that only they have.
- **Kubernetes works,** in kind. Several instances, load, gVisor and servers with OAuth are still not tested.

## Alternatives considered

- **ToolHive vMCP, the fallback.** Equal in limiting tools, and safer at start-up. Without a hook, `mcp-gateway` would have to be a full MCP proxy behind it, and rate limits would add Redis.
- **IBM ContextForge.** Needs a user, role and virtual server per run, a database, and about 550 MB of memory. A token for one virtual server reached other public tools through `/mcp`, which its code allows on purpose.
- **Docker MCP Gateway.** Archived. One token and one tool list for the whole process.
- **Build the whole gateway.** Full control and one service less. But tada would own the MCP protocol, sessions and their security flaws. The part that only tada can decide is small: the stand-in in the study has about 50 lines.
- **agentgateway's own rules without a service of tada.** They can hide a changed tool, but not refuse a call to it, and know nothing of ended runs.

## Revisit trigger

- The hook is removed, changes without a compatible period, or lets a call through when `mcp-gateway` is down.
- Request and result cannot be matched reliably in `tool_calls`.
- A serious flaw in agentgateway stays open for more than two weeks.
- Tool calls become slow enough to matter, after measuring in phase 2.
