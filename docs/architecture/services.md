# Services of tada (Think, Architect, Develop, Assure)

**Which services exist, and who calls whom?** Solid borders exist today, dashed ones are planned. [How to read the diagrams](README.md#how-to-read-them).

```mermaid
flowchart TB
  web["web<br/>operator UI"]
  github["GitHub"]
  llm["Model providers"]

  subgraph control["Control plane"]
    api["api"]
    temporal["temporal"]
    worker["orchestrator-worker<br/>pipelines, gates, promotion"]
    integrations["integrations"]
    envbuilder["env-builder"]
  end

  subgraph stores["Data stores"]
    postgres[("postgres")]
    minio[("Object storage<br/>locally: minio")]
    forgejo[("forgejo<br/>scratch, staging")]
  end

  subgraph sandbox["Sandbox: one per run, untrusted"]
    runner["agent-runner"]
    openhands["OpenHands<br/>agent server"]
  end

  subgraph gateways["The only ways out of a sandbox, besides forgejo"]
    modelgw["model-gateway"]
    agentgw["agentgateway"]
    mirror["Package mirror"]
  end

  mcpgw["mcp-gateway<br/>policy, audit"]
  mcp["MCP servers"]

  web -.-> api
  api -->|"starts, signals"| temporal
  api -.-> postgres
  worker -->|"takes work"| temporal
  temporal --> postgres
  worker --> postgres
  worker --> minio
  worker -->|"branches"| forgejo
  worker -.->|"starts, follows"| runner
  runner -.-> openhands
  openhands -.->|"model calls"| modelgw
  openhands -.->|"tool calls"| agentgw
  openhands -.->|"packages"| mirror
  openhands -.->|"fetch, push"| forgejo
  modelgw -.-> llm
  agentgw -.->|"asks on every call"| mcpgw
  agentgw -.-> mcp
  github <-.->|"webhooks, pull requests"| integrations
  integrations -.->|"starts, signals"| temporal
  envbuilder -.->|"snapshots"| minio

  classDef planned stroke-dasharray:5 5
  class web,github,llm,integrations,envbuilder,runner,openhands,modelgw,agentgw,mirror,mcpgw,mcp planned
```

Left out to keep it readable: the gateways also write to `postgres` (`llm_calls`, `tool_calls`), and every service will send telemetry to `otel-collector`. In the pilot, a forwarder sits between the sandbox and the services it may reach; see [deployment.md](deployment.md).

## All services

`make test` compares this table with `cmd/` and [compose](../../dev/compose/compose.yaml). **State** is `built` when the service exists there, even if it is not complete, and `planned` otherwise.

<!-- services-start: read by architecture_test.go -->

| Service | State | Phase | Job | Credentials it holds | Source |
| --- | --- | --- | --- | --- | --- |
| `api` | built | 0 | The API for UI and CLI. Today only the hello path | None | Plan 1 |
| `orchestrator-worker` | built | 0 | Runs the workflows: pipelines, gates, promotion. Today only the hello path | Database, object storage, Forgejo; later the key to the sandbox server | Plan 1, ADR-0005 |
| `tada` | built | 0 | Command-line client. Today it only prints its version | None | Plan 1 |
| `web` | planned | 2 | Operator UI | None | ADR-0007 |
| `integrations` | planned | 1 | The only service that talks to GitHub; receives webhooks. Phase 3 adds the GitHub App | Access to GitHub | Plan 1, 5 |
| `env-builder` | planned | 1 | Builds and snapshots the environment of each repository | Not decided | Plan 7 |
| `model-gateway` | planned | 1 | The only way to models: keys, budgets, recording, data level | Provider keys | ADR-0003, 0004 |
| `agentgateway` | planned | 2 | The only tool endpoint for sandboxes. Adopted | Keys of the MCP servers | ADR-0015 |
| `mcp-gateway` | planned | 2 | Decides on every tool list, call and result; records calls | Not decided (TASK-4) | ADR-0015 |
| `agent-runner` | planned | 1 | Prepares the workspace in the sandbox and follows the agent | Run tokens | ADR-0003 |
| `openhands` | planned | 1 | The agent itself. Adopted | Run tokens | ADR-0003 |
| `package-mirror` | planned | 1 | Packages for sandboxes, from allowed sources | Not decided (TASK-2) | ADR-0005 |
| `forwarder` | planned | 1 | Passes connections from a sandbox to fixed addresses | None | ADR-0005 |
| `postgres` | built | 0 | The only database, also for Temporal and Forgejo | – | ADR-0009 |
| `temporal` | built | 0 | Workflow engine: state, retries, timers, waiting | Database | ADR-0008 |
| `temporal-schema` | built | 0 | Set-up job: creates the tables of Temporal | Database | Compose |
| `temporal-namespace` | built | 0 | Set-up job: creates the namespace | None | Compose |
| `temporal-ui` | built | 0 | Shows workflows to developers | None | Plan 15 |
| `forgejo` | built | 0 | Git for work in progress | Database | ADR-0010 |
| `github-standin` | built | 0 | Second Forgejo that plays GitHub. Local only | Database | ADR-0013 |
| `minio` | built | 0 | Object storage. Local only; Hetzner Object Storage elsewhere | – | ADR-0012 |
| `otel-collector` | built | 0 | Receives telemetry and passes it on | None | Plan 11 |
| `prometheus` | built | 0 | Metrics | None | ADR-0012 |
| `loki` | built | 0 | Logs | None | ADR-0012 |
| `tempo` | built | 0 | Traces. Local only for now | None | ADR-0012 |
| `grafana` | built | 0 | Dashboards | None | ADR-0012 |

<!-- services-end -->
