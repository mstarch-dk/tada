# MCP gateways

Study for TASK-1.19, 2026-12-18. Input for the ADR on the MCP gateway (TASK-1.20). It tests the requirements of [plan v3, section 8.1](../../plans/01-platform-plan-v3.md) and threats T04, T05 and T08 of the [threat model](../threat-model.md).

Each finding is marked with its basis: **tested** (run here), **code** (read in the source) or **docs** (claimed by the project).

## Conclusions

1. **Use agentgateway, with a small policy service of tada's own behind it.** It was the only candidate that decided everything from the run token with one fixed rule, limited output and rate without extra services, and has a hook where tada can allow, change or refuse each call.
2. **The hook was tried and does what tada needs (tested).** A stand-in of about 50 lines refused a tool whose definition had changed, limited output and recorded calls per run. When it was stopped, every call was refused.
3. **No candidate pins tool definitions by itself.** Two pass a changed description on within 31 seconds, and the others take it over at the next refresh or start. None asks for approval. This is the main gap that tada must fill.
4. **Fallback: ToolHive vMCP.** It scopes tools per run just as well and has the safest start-up default. It has no output limit, needs Redis for rate limits, and no hook like agentgateway's was found.
5. **Do not use the Docker MCP Gateway.** Its repository is archived, and it cannot tell runs apart.
6. **Do not use ContextForge.** It needs a user and a virtual server for every run, and a token limited to one virtual server can still use every public tool through another address (tested).
7. **The claim about open gateways is half true.** Three of the four refuse requests without a token by default. agentgateway's smallest configuration is **open**, so tada must test that its own configuration is closed.

## What was examined

| Candidate | Version | Licence | Language |
| --- | --- | --- | --- |
| [agentgateway](https://github.com/agentgateway/agentgateway) | 1.8.1 | Apache-2.0 | Rust |
| [ToolHive vMCP](https://github.com/stacklok/toolhive) | 0.81.0 | Apache-2.0 | Go |
| [IBM ContextForge](https://github.com/IBM/mcp-context-forge) | 1.1.3 | Apache-2.0 | Python |
| [Docker MCP Gateway](https://github.com/docker/mcp-gateway) | 0.44.3 | MIT | Go |

ToolHive vMCP was added because it is active, runs in Kubernetes and has a policy language for tools. [mcpproxy-go](https://github.com/smart-mcp-proxy/mcpproxy-go) was looked at but not run: it holds changed tools for review (docs), which is the pinning that the others lack, but it is made for one person's computer and one author wrote 79% of it. Its review flow is worth reading when tada builds its own.

## Method

Two sample MCP servers, `tickets` and `notes`, each demand their own key and log what they receive. `notes` can change its tools while it runs. A test client sends the same requests to every gateway with run tokens signed by a test issuer:

- **run-a** may use four tools of the five, **run-b** one, **run-c** none.
- Everything ran in containers on a network without internet.

[run.sh](mcp-gateways-run/run.sh) runs one gateway and [all.sh](mcp-gateways-run/all.sh) runs all of them. The test is [probe.py](mcp-gateways-run/probe.py), and the raw results are in [out/](mcp-gateways-run/out). To repeat one:

```bash
cd docs/research/mcp-gateways-run && docker build -t mcpeval . && ./run.sh agentgateway
```

## Test matrix

All rows are tested, except where marked.

| Requirement | agentgateway | ToolHive vMCP | ContextForge | Docker |
| --- | --- | --- | --- | --- |
| No token, by default | **Open** in the smallest configuration. Refused once a token rule is set | Does not start until a choice is made | Refused. Does not start with weak passwords | Refused; it makes up a token and prints it in the log |
| Wrong key, expired, wrong audience | Refused | Refused | Refused | No such tokens |
| Allow and deny per tool and token | **Yes**, one rule for all runs | **Yes**, one rule for all runs | Through a virtual server per run; [can be bypassed](#contextforge-a-token-for-one-server-reaches-the-others) | **No**, one list for the whole process |
| Denied tools hidden from the list | Yes | Yes | Yes | Yes, the same for everyone |
| Token of run-b in the session of run-a | Gets run-b's rights only | Session ended | Refused | Not told apart |
| Short-lived tokens | Yes, but accepted for **60 seconds after expiry** | Yes, refused within 2 seconds | Yes, refused within 2 seconds | **No** |
| Server gets its own key and never the run token | Yes | Yes | Yes | Yes |
| Changed tool definition | Passed on at once. Can be hidden by a rule; the call itself needs the hook | Passed on after about 30 seconds | Kept until a refresh, then accepted without review | Old one still shown after 3 seconds; read at start (code) |
| Two servers with the same tool name | Server name as prefix | Prefix | Prefix | Prefix, if set |
| Output limit | By rule, any size. 5 MB fails at the default buffer of 2 MB | None up to 5 MB | Plugin, and 1 MB always | None up to 5 MB |
| Rate limit | Per run, in memory | Needs Redis (code) | Plugin, per user | None (code) |
| Instructions in a tool result | Passed on | Passed on | Passed on | Passed on |

### Audit log

| Field for `tool_calls` | agentgateway | ToolHive vMCP | ContextForge | Docker |
| --- | --- | --- | --- | --- |
| Run id | Yes, any claim of the token | Yes, as user | Yes, as user | No |
| Server and tool | Yes | Yes | In the log, not in the audit table | Tool name |
| Arguments | Yes, if configured | Yes, if configured | Not found | Number of fields only |
| Result size | Yes, if configured | Not in the configuration tested | Not found | No |
| Refused calls | Yes, with reason | Yes, as `denied` | Rows on permissions, not on the tool | Not marked as refused |

ContextForge's audit table held only the creation of servers after a full test run, with `AUDIT_TRAIL_ENABLED` on. Its tracing was not tried.

### Footprint

One idle instance after the test.

| | agentgateway | ToolHive vMCP | ContextForge | Docker |
| --- | --- | --- | --- | --- |
| Memory | 17 MB | 70 MB | 556 MB, with one worker | 56 MB |
| Image | 112 MB | 128 MB | 412 MB | 103 MB |
| Needs | One file | One file; Redis for rate limits | Database; a user, role and server per run | Docker socket, unless in static mode |

### Maintenance

Read from GitHub on 2026-12-18.

| | agentgateway | ToolHive | ContextForge | Docker |
| --- | --- | --- | --- | --- |
| State | Active, project of the Linux Foundation | Active, run by Stacklok | Active, run by IBM | **Archived**, last release on 2026-10-26 |
| Merged pull requests in 3 months | 917 | 589 | 326 | 4 |
| Releases in 3 months | 4 | 43 | 6 | 0, only pre-releases |
| Share of the top author and top three | 48%, 58% | 20%, 46% | 33%, 46% | 25%, 55% |
| Published advisories | 12, worst high | At least 30, worst high | 19, worst critical | 10, worst critical |

The number of advisories mostly shows how hard people look. The kind matters more:

- **agentgateway** had four in 2026 where an MCP session or a tool call escaped its rules. tada must follow its releases closely, and avoid one of the causes by using a single route for MCP.
- **ContextForge** had several where the default signing key let anyone make an administrator token. The tested version refuses such keys.

## ContextForge: a token for one server reaches the others

Each run got a virtual server with its tools, and a token limited to that server by `scopes.server_id`. On `/servers/<id>/mcp` this works. On the general address `/mcp`, the token of run-b, which has one tool, listed all seven and called `read_ticket` (tested).

This is intended: the check lets `/mcp` through as a general endpoint (code, `middleware/token_scoping.py`). The tools were public and the run had the right to execute tools. Private tools with a team per run might close it, but were not tried. A proxy that blocks `/mcp` would also help. For tada the lesson is that the rule must look at the **tool**, not at the address.

## The recommended design

```text
sandbox ──run token──▶ agentgateway ──server key──▶ MCP servers
                            │
                            └──gRPC (ExtMcp)──▶ policy service of tada ──▶ tool_calls
```

**agentgateway** checks the token, compares the tool with the list in the token, limits the rate, and adds the key of the server. Its configuration is the same for every run:

```text
jwt.tools.exists(t, t == mcp.tool.target + "/" + mcp.tool.name)
```

**The policy service** is what the plan calls `mcp-gateway`. The gateway asks it before each call and after each result and tool list ([hook.yaml](mcp-gateways-run/agentgateway/hook.yaml), [policy.py](mcp-gateways-run/agentgateway/policy/policy.py)).

### Gaps that tada's policy layer must cover

| Gap | What tada does |
| --- | --- |
| **Definitions are not pinned** | Compare the hash of name, description and schema with the approved one in the registry. Hide the tool *and* refuse the call; the gateway's own rules can only hide it |
| **A server may change a tool without anyone listing it** | Read the definitions on a schedule as well, and raise an alert on a difference |
| **Tokens work for 60 seconds too long, and cannot be withdrawn** | Refuse calls of runs that have ended, whatever the token says |
| **The hook is asked before the gateway's own rule** (tested) | Check the tool list again in the policy service. Otherwise the record shows a call as allowed that the gateway then refuses |
| **Arguments may name another repository** (T08) | Take repository and run from the token. Refuse arguments that differ |
| **Arguments and results can hold secrets** | Redact before writing to `tool_calls` |
| **Instructions in results pass through** (T04) | Label the source and flag. This is a signal, not a barrier |
| **Budgets across several gateways** | The limits are in memory per instance. Count per run in the policy service |
| **Open by default** | A test in CI that calls the gateway without a token and expects 401 |

**When the policy service is down**, the gateway refuses every call (`failureMode: failClosed`, tested). Runs then wait or fail, which is right for a security boundary.

### If agentgateway does not work out

Move to ToolHive vMCP. The run tokens, the tool list in the token and the registry stay the same. The rule changes from CEL to Cedar ([config](mcp-gateways-run/vmcp/config.yaml)), and the policy service would have to sit as a proxy between the gateway and the servers. Keep the policy service free of agentgateway's own types, so that only the edge changes.

## For the ADR (TASK-1.20)

- Egress: sandboxes reach agentgateway's MCP port and nothing else of it. The admin and metrics ports stay internal.
- Set `SESSION_KEY`. Without it agentgateway warns that session ids are not encrypted, and they show the names of the servers.
- Give secrets as files. The gateway reads a key again when the file changes (docs), so keys can be rotated without a restart.
- The issuer of run tokens is part of the ADR on identity (TASK-1.24).

## Not examined

- Kubernetes operators of agentgateway, ToolHive and ContextForge; only the single containers were run.
- Speed under load, several instances at once, and gVisor.
- MCP servers that use OAuth, stdio servers, resources and prompts.
- The newer stateless version of the MCP protocol. The sample servers speak 2025-06-18.
- ContextForge's tracing, its Cedar and OPA plugins, and private tools per team.
