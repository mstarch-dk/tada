# ADR-0015: Use agentgateway with a tada policy service for MCP tools

- **Status:** Accepted
- **Date:** 2026-12-19
- **Changed:** 2026-12-28, TASK-34.2
- **Not built:** on the pilot, until 21.33 [Signed definitions and tools on the pilot]
- **Deciders:** Martin Starch

## Context

Agents use tools through MCP. A tool can carry data out, its description can contain instructions, and its definition can change after somebody approved it (T04, T05, T08). So every tool call from a sandbox goes through one gateway. It must refuse calls without a token, limit each run to its tools, keep the keys of servers away from agents, block changed definitions, and record every call.

The [study of four gateways](../research/mcp-gateways.md) found none that does all of this:

| | **agentgateway 1.8.1** | ToolHive vMCP 0.81.0 | ContextForge 1.1.3 | Docker 0.44.3 |
| --- | --- | --- | --- | --- |
| **Call without a token** | Refused once set | Does not start without a choice | Refused | Refused |
| **Tools limited per run** | One rule for all runs | One rule for all runs | Bypassed through `/mcp` | No |
| **Changed definition blocked** | No, but the hook can | No | No | No |
| **Outside service decides on each call** | **Yes** | Not found | Not examined | Not examined |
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
| Limits the rate per run | Counts calls per run |
| Lets only results through, and no errors or messages of a server | Limits output, flags instructions in it, redacts and records |

1. **Definitions are pinned.** The registry holds the approved hash of name, description and schema. A changed or unknown tool is left out of the list, **and** a call to it is refused. A person approves the difference.
2. **A run has a token for tools only,** with the list of its tools from the agent definition ([ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md)). An empty list allows nothing.
3. **Repository and run come from the token,** and never from the arguments.
4. **A flag for instructions in a result is a signal, not a barrier.** A result over the limit is refused.
5. **A row in `tool_calls` is written before the call goes on,** and completed with the result. The hook gives each request the id of its row, and agentgateway returns it. The trace comes from the run and not from the sandbox.
6. **Only the MCP port of agentgateway is open to a sandbox.** Its admin ports, `mcp-gateway` and the MCP servers are not. An MCP server reaches only what it needs.
7. **agentgateway keeps no sessions,** so there is none to steal.

The gateway is for runs only. The assistant of a person does not use it ([ADR-0050](0050-a-person-talks-to-tada-through-their-own-assistant.md)). [internal/mcpgateway](../../internal/mcpgateway/README.md) says how it is built.

## Consequences

- **Two services must be up for a tool call.** If either fails, runs wait or fail.
- **tada must test that the gateway is closed,** with the real configuration: without a token, with the token of another run, with a changed description, and with `mcp-gateway` stopped.
- **Security releases must be followed closely.** agentgateway had 12 advisories in 2026, four of them about calls that escaped rules.
- **It can be replaced.** Its types appear only at the edge of `mcp-gateway`.
- **Not tested:** several instances, load, gVisor, and servers that need OAuth.

## Alternatives considered

- **ToolHive vMCP, the fallback.** Safer at start-up. Without a hook, `mcp-gateway` would have to be a full MCP proxy behind it.
- **IBM ContextForge.** Needs a user, role and virtual server per run, a database, and about 550 MB of memory.
- **Docker MCP Gateway.** Archived. One token and one tool list for the whole process.
- **Build the whole gateway.** But tada would own the MCP protocol and its security flaws. The part that only tada can decide is small.
- **agentgateway's own rules without a service of tada.** They can hide a changed tool, but not refuse a call to it, and know nothing of ended runs.

## Revisit trigger

- The hook is removed, or lets a call through when `mcp-gateway` is down.
- A serious flaw in agentgateway stays open for more than two weeks.
- Tool calls become slow enough to matter.
