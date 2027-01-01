# internal/backlogtools

The MCP server with which the agents of tada read the backlog of their repository, ask a person for a decision, propose other work, leave a closing note, and store and change a plan. The binary is `cmd/backlog-tools`. Why it exists: [ADR-0038](../../docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md) and the threats T30 and T31 of the [threat model](../../docs/threat-model.md).

| Tool | Argument | Returns |
| --- | --- | --- |
| `search` | `query`: words that must all occur | Up to 20 released and finished items, with number, title and state |
| `read` | `number`, such as `GS-12`, and `part` | The item with its criteria, links and the closing notes that were passed on |
| `ask` | `question` that a yes or a no answers, and `reason` | The answer, if a person has decided about it. Otherwise it raises a request and the run ends |
| `propose` | `title`, `description`, and `type` if the agent knows it | The number of the new draft, or of the same proposal from before, and how many are left of five |
| `note` | `done`, `decided`, `not_checked` | That the note is kept. Another call replaces it |
| `plan` | `title`, `summary`, `items`, `not_covered` | The number of the epic, and every fault of the plan, which is stored all the same. Another call replaces it. Only for a [planner](../backlog/README.md#what-agents-may-write) |
| `plan_show` | `number` of one item, or nothing, and `part` | The plan of the run as it is now, or one item of it |
| `plan_add` | What an item of `plan` has, and `after`: its place | The number of the new draft, and the faults of the plan now. So do the next three |
| `plan_change` | `number`, `version`, and what is different | See above |
| `plan_remove` | `number`, `version`, `reason` | See above, and what waited for it |
| `plan_about` | `version`, and `title`, `summary` or `not_covered` | See above |

- **It is a service of its own,** because `api` must keep refusing the tokens of runs, and `mcp-gateway` must not judge its own answers. It sees no token.
- **Only agentgateway and `mcp-gateway` can use it:** every request needs its key (`KEY_FILE`), and the network lets nobody else in.
- **Run, step and repository come from the headers** `X-Tada-Run`, `X-Tada-Step` and `X-Tada-Repository`, which agentgateway sets from the checked token and removes from what an agent sent. A call cannot name another repository, and a run that has ended gets nothing.
- **What an agent may see** is decided in [internal/backlog](../backlog/README.md#what-agents-may-read) and in the database, not here.
- **A long answer comes in parts** of at most 40,000 characters, because `mcp-gateway` gives an agent [no more than 48,000](../mcpgateway/README.md#how-much-of-a-result-an-agent-gets). The first line says which part it is and how many there are, and `part` asks for another. If somebody changes the item between two calls, the parts may not fit together.
- **A failure is a result** with `isError`, because an agent does not get [the words of a JSON-RPC error](../mcpgateway/README.md#what-else-a-server-says).
- **It writes only requests, drafts, among them those of a plan, and the closing note of the step,** and changes no item that exists, except the drafts of the plan that its own run works on. The [rules](../backlog/README.md#what-agents-may-write) are not here.

## A new environment

1. Start agentgateway, `mcp-gateway` and `backlog-tools`, with `backlog.key` for all three. In the chart, `mcpGateway.enabled` does this.
2. Let sandboxes reach agentgateway: `agentgateway` in `SANDBOX_SERVICES` of `orchestrator-worker`. Without it, agents work without tools, and the worker says so in its log.
3. An administrator approves the eleven tools: `tada tools show backlog/read`, then `tada tools approve backlog/read <sha256>`, and the same for `backlog/search`, `backlog/ask`, `backlog/propose`, `backlog/note`, `backlog/plan`, `backlog/plan_show`, `backlog/plan_add`, `backlog/plan_change`, `backlog/plan_remove` and `backlog/plan_about`. Until then, agents do not see them. Without `backlog/note`, every change says that its agent left no closing note, and without `backlog/plan` every `tada plan` fails. Without the others, every `tada rework` fails. A new text of a description needs a new approval.

## Tests

`make mcp-test RUN=TestBacklog` calls the tools through the real agentgateway. `make bugfix-test RUN=TestMaliciousBacklog` lets an agent obey a hostile item. `make bugfix-test RUN=TestMaliciousSpecification` lets a planner obey a hostile specification, and `RUN=TestMaliciousRework` lets a reworker obey a hostile request. `make bugfix-test RUN=TestReleased` lets one ask, begins again after the yes, and looks for the draft and the note. `make backlog-test` tests what is hidden.
