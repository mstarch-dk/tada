# internal/mcpgateway/

Decides which tools the agents of a run can use. The binary is `cmd/mcp-gateway`. Why it exists: [ADR-0015](../../docs/adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md) and threats T04, T05 and T08.

agentgateway is the only tool endpoint for a sandbox. It speaks MCP with agents and servers, and asks `mcp-gateway` before each request and after each result. If `mcp-gateway` does not answer, nothing passes. [Its configuration](../../deploy/agentgateway/config.yaml) is the same everywhere.

There are two servers: [`backlog-tools`](../backlogtools/README.md), with which agents read the backlog, and a fixture for tests, `mcp-fixture`. An environment without agentgateway runs its agents without tools.

## What happens to a call

1. **agentgateway checks the run token** (audience `mcp-gateway`), its rate limit of 120 requests a minute for each run, and that the MCP method is one that tada uses.
2. **`mcp-gateway` decides,** with the run locked: are run and step active, is the tool in the token, is it offered exactly as a person approved it, has the run made fewer than 500 calls, are the arguments [short enough](#how-long-the-arguments-may-be), and do they name no other repository or run.
3. **The call is recorded** in `tool_calls` before it is passed on, also when it is refused. [Secrets are removed](../modelgateway/README.md#recording) from the arguments first. After the 500th call, every one is refused and only its size is recorded, not its arguments.
4. **The server gets the call** with its own key, never the run token.
5. **The result is checked** and the row completed. The agent gets text only, and at most [48,000 characters](#how-much-of-a-result-an-agent-gets). A result over 256 KiB is withheld. Text of strangers is labelled as such, and characters that a person cannot see are made visible.

| `status` in `tool_calls` | Meaning |
| --- | --- |
| `pending` | Passed on, no result yet. When the run has ended: the outcome is unknown |
| `succeeded`, `failed` | What the server said about its result |
| `withheld` | The server did it, but the agent did not get the result; `reason` says why |
| `refused` | Not passed on; `reason` says why |

`flags` are signals for a person, not a barrier: `instructions`, `hidden-characters` and `other-content` (something else than text, which was removed). `cut` is no suspicion: the agent got only the beginning of the result.

## How much of a result an agent gets

At most 48,000 characters, with the words of tada around them. OpenHands removes the middle of a longer text than 50,000, and does not say how to get it. So `mcp-gateway` cuts first: it keeps the beginning, and says before it that the answer is incomplete, how long it is and how to ask for the rest. That text is outside of the marks for the text of a stranger. `make agentrun-test RUN=TestExecutors/cut_answers` measures the limit of OpenHands with its real server.

**A tool that can return more offers it in parts,** if nobody can make the answer shorter by asking for less. `backlog/read` and `backlog/plan_show` do it with the argument `part`. The page of a run and `tada show` count the answers that were cut or withheld.

## Which tools a run has

The run token has a list of `server/tool`, and an empty one allows nothing. An agent without tools gets no token for them ([runcreds](../runcreds/runcreds.go)). An agent sees a tool as `server_tool`, such as `backlog_read`. The list comes from the definition of the agent (`tools`). A tool that nobody approved in this environment is missing, and the agent works without it.

## How long the arguments may be

At most 256 KiB for one call. Whoever runs tada can set another number of bytes with `MAX_ARGUMENT_BYTES` of `mcp-gateway`: `TADA_MAX_ARGUMENT_BYTES` for compose, `mcpGateway.maxArgumentBytes` in the chart. It is read at the start, and a value that is not a number from 1 to 8388608 (8 MiB, the most for one message) stops the start. An agent, a definition or a repository cannot change it.

- **Above about 2 MiB it has no effect.** agentgateway reads at most 2 MiB of a request and answers 403 to a longer one, which is then not in `tool_calls`.
- **Everything that passes is recorded as a whole.** With 500 calls, a run stores at most about 125 MB in Postgres. A higher limit raises that.

## Approving a tool

`mcp-gateway` reads the definitions of every server each minute. A tool that is new, or whose name, title, description, schema or annotations changed, is hidden and refused until an administrator approves exactly this text:

```bash
tada tools                                 # the list; CHANGED needs a decision
tada tools show backlog/read               # all that an agent sees, and what was approved before
tada tools approve backlog/read <sha256>   # as printed by show
tada tools block backlog/read "<reason>"   # from the next call on
```

Each change and decision is an event in the audit log: `tool.offered`, `tool.changed`, `tool.withdrawn`, `tool.approved` and `tool.blocked`. Nobody is notified yet.

## Adding a server

1. Write the server so that it takes run, step and repository from the headers `X-Tada-Run`, `X-Tada-Step` and `X-Tada-Repository`. agentgateway sets them from the checked token and removes what an agent sent. **Never take them from the arguments,** and refuse everybody without the server's own key.
2. Let it answer a failure as a result with `isError`, not as a JSON-RPC error: those, notifications and requests from the server do not pass `mcp-gateway`. For the same reason, register only servers that tada runs itself.
3. Say in [catalog.go](../definition/catalog.go) what each tool reads and where its arguments go. A tool that is not there counts as one that returns text of strangers.
4. Add it to `MCP_TARGETS` in [compose.yaml](../../dev/compose/compose.yaml) and to `mcpGateway.targets` in the chart, with its key in `/run/keys` and the connections from agentgateway and `mcp-gateway` to it. The name has no underscore.
5. Approve its tools.

agentgateway passes on only the first page of a server's list of tools, so keep the list on one page.

## Tests

`make mcp-test` starts the real agentgateway with its real configuration, a throwaway Postgres and the MCP server for tests. `RUN=TestPinning` runs one of them. `TestTools` in [dev/e2e](../../dev/e2e/tools_test.go) does one call from a sandbox, in compose and kind.
