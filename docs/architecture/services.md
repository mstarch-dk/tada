# Services of tada (Think, Architect, Develop, Assure)

**Which services exist, and who calls whom?** Solid borders exist today, dashed ones are planned. [How to read the diagrams](README.md#how-to-read-them).

## The platform

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart TB
  web["web"]
  cli["tada"]
  github["GitHub"]
  api["api"]
  dex["dex"]
  integrations["integrations"]
  temporal["temporal"]
  worker["orchestrator-worker"]
  modelgw["model-gateway"]
  auditcopier["audit-copier"]
  envbuilder["env-builder"]
  protection["protection"]
  sandbox["Sandbox<br/>next diagram"]
  snapshots[("Snapshots<br/>Docker or a registry")]
  postgres[("postgres")]
  objects[("Object storage<br/>locally: minio")]
  forgejo[("forgejo")]

  web --> api
  cli --> api
  api -->|"login"| dex
  dex -.->|"who is it?"| github
  integrations -->|"pull requests"| github
  integrations --> postgres
  integrations -->|"synchronises"| forgejo
  temporal <-->|"work"| worker
  temporal --> postgres
  api --> postgres
  worker --> postgres
  worker --> objects
  worker --> forgejo
  auditcopier -->|"reads events"| postgres
  auditcopier -->|"write-once copy"| objects
  worker -.->|"runs"| sandbox
  github -->|"default branch"| envbuilder
  envbuilder -->|"installs in"| sandbox
  envbuilder -->|"publishes"| snapshots
  worker -->|"finds"| snapshots
  worker -->|"questions about<br/>the backlog"| modelgw
  protection -->|"compares rules"| forgejo
  protection -->|"compares rules"| github

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class web,cli,api,dex,integrations,temporal,worker,modelgw,envbuilder,auditcopier,protection service
  class postgres,objects,forgejo,snapshots store
  class github external
  class sandbox sandbox
```

## What a sandbox can reach

The four services below the sandbox are its only ways out. `agentgateway` asks `mcp-gateway` about every request and every result, and passes nothing else of a tool server on to an agent ([internal/mcpgateway](../../internal/mcpgateway/README.md)). The only tools are those of `backlog-tools`, with which an agent reads the backlog of its repository, asks a person for a decision, proposes other work, leaves a closing note, and stores and changes the plan of a specification ([internal/backlogtools](../../internal/backlogtools/README.md)). An `implementer` reads, asks, proposes and leaves a note; a `planner` and a `reworker` read, and write the drafts of one plan. None of them can release an item. The pilot does not have these three services yet, so agents there work without tools. A run reaches `package-mirror` only if the role of the person who started it, or released its item, allows that when it begins.

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart TB
  subgraph box["Sandbox: one per run"]
    runner["agent-runner"]
    openhands["OpenHands<br/>implementer, planner<br/>or reworker"]
  end
  modelgw["model-gateway"]
  agentgw["agentgateway"]
  forgejo[("forgejo")]
  mirror["package-mirror"]
  registries["Package registries<br/>Go, npm, PyPI,<br/>and deps.dev"]
  llm["Model providers"]
  mcpgw["mcp-gateway"]
  backlogtools["backlog-tools"]
  postgres[("postgres<br/>the shared backlog")]

  runner --> openhands
  openhands -->|"models"| modelgw
  openhands -->|"tools"| agentgw
  runner -->|"git"| forgejo
  openhands -->|"packages"| mirror
  modelgw --> llm
  mirror --> registries
  agentgw -->|"allowed?"| mcpgw
  mcpgw -->|"reads the tools"| backlogtools
  agentgw -->|"tools of the backlog"| backlogtools
  backlogtools -->|"reads, writes"| postgres

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class modelgw,agentgw,mcpgw,mirror,backlogtools service
  class forgejo,postgres store
  class llm,registries external
  class runner,openhands sandbox
```

Snapshots are images in the Docker of the sandboxes, or in a cluster in an image registry. There a CronJob runs `env-builder`, which alone may write to it; the worker and the nodes have a login that may only read ([ADR-0028](../adr/0028-a-job-in-the-cluster-publishes-snapshots-and-alone-may-write-them.md)).

Left out to keep the diagrams readable: `api` reads from object storage what an approver sees, `dex` will keep its state in `postgres` on the pilot, `model-gateway` reads the run and writes `model_calls` in `postgres` and, in the modes record and replay, uses object storage, `mcp-gateway` keeps the approved tools and `tool_calls` there, and every service will send telemetry to `otel-collector`. With Docker, `orchestrator-worker` reaches the daemon through `docker-proxy`, and a `forwarder` for each run sits between the sandbox and the services it may reach; see [deployment.md](deployment.md). In a cluster there is neither: the worker uses the Kubernetes API, and network policies take the place of the forwarder.

## Allowed connections

In a cluster, these are the only connections between the services. Network policies made from `network` in [tada-deps/values.yaml](../../deploy/helm/tada-deps/values.yaml) deny the rest, in both directions. `make test` compares this table with that list, and `make kind-policies` tries every other connection. Services also ask the DNS of the cluster.

<!-- connections-start: read by architecture_test.go -->

| From | To | Why |
| --- | --- | --- |
| `api` | `postgres:5432` | people, roles, sessions, the tokens of assistants, the repositories and their data levels, the backlog, runs, transcripts and approvals |
| `api` | `minio:9000` | what an approver sees of a change |
| `orchestrator-worker` | `temporal:7233` | get work |
| `orchestrator-worker` | `postgres:5432` | tada's data |
| `orchestrator-worker` | `minio:9000` | artifacts, the events of agents, and the deletion of both |
| `orchestrator-worker` | `forgejo:3000` | branches, the users of runs, and the signed versions of the definitions |
| `orchestrator-worker` | `package-mirror:8080` | licences, known vulnerabilities and dates of new packages, and the versions of a package |
| `orchestrator-worker` | `model-gateway:8080` | questions to a model about the backlog itself, without a run |
| `model-gateway` | `postgres:5432` | runs, planning, budgets and calls |
| `model-gateway` | `minio:9000` | recordings |
| `model-gateway` | `outside:443` | model providers |
| `package-mirror` | `outside:443` | package registries, and deps.dev |
| `agentgateway` | `mcp-gateway:8080` | the public keys for run tokens, and a decision about each request and result |
| `agentgateway` | `backlog-tools:8080` | calls of the tools of the backlog |
| `mcp-gateway` | `postgres:5432` | runs, approved tools and calls |
| `mcp-gateway` | `backlog-tools:8080` | the definitions of its tools |
| `backlog-tools` | `postgres:5432` | the backlog, and whether the run is active |
| `audit-copier` | `postgres:5432` | the audit log |
| `audit-copier` | `minio:9000` | its write-once copy |
| `integrations` | `postgres:5432` | approvals and promotions |
| `integrations` | `forgejo:3000` | the copy of `main`, and the branches of runs |
| `integrations` | `github-standin:3000` | the product, only in kind |
| `integrations` | `outside:443` | GitHub |
| `env-builder` | `github-standin:3000` | the fixtures, only in kind |
| `env-builder` | `outside:443` | the default branches on GitHub, and registries elsewhere |
| `temporal` | `postgres:5432` | its state |
| `temporal-ui` | `temporal:7233` | show workflows |
| `temporal-namespace` | `temporal:7233` | set-up job |
| `postgres-databases` | `postgres:5432` | set-up job: databases and roles |
| `forgejo` | `postgres:5432` | its state |
| `github-standin` | `postgres:5432` | its state |

<!-- connections-end -->

- `outside` is every public address. A network policy cannot name a host, so the list of providers is in the code of `model-gateway`, and that of registries in the configuration of `package-mirror`. Where the object storage is outside the cluster, `api`, `orchestrator-worker` and `audit-copier` may go outside too.
- **With the real login, so in staging and prod,** `api` may also reach `dex:5556`, and `dex` goes outside to GitHub. The values files of these environments add that. There is no chart for `dex` yet, and kind has only the development login.
- **Nobody may open a connection to `api` or `dex` yet:** there is no ingress. People use port forwards, which the policies do not stop.
- A pod that is not on the list reaches nothing.
- **An MCP server** may be reached by `agentgateway` and `mcp-gateway` only, and each one needs a line for both. There are two: `backlog-tools`, and one for tests, `mcp-fixture:8080`, which only compose and kind have ([values-kind.yaml](../../deploy/helm/values-kind.yaml)).
- **On the pilot, `integrations` reaches less:** its firewall opens only the published addresses of GitHub, instead of every public one.
- **`protection` is not in a cluster.** On the pilot, the timer starts it with a network to `forgejo:3000` and one to GitHub, and nothing else.
- **Sandboxes as pods** have a namespace of their own, where everything is denied too. The chart [tada-sandboxes](../../deploy/helm/tada-sandboxes/values.yaml) opens `model-gateway:8080`, `forgejo:3000`, `package-mirror:8080` and `agentgateway:8080`, each only for a sandbox whose run asked for it. It also lets `orchestrator-worker` reach the Kubernetes API.
- **`orchestrator-worker` reads snapshots of environments from an image registry, and the job `env-builder` publishes them there.** In kind the registries have private addresses, so `network.registries` opens them: that of snapshots for both, that of tada's images, with the toolchains and the agent, for `env-builder`. Only `env-builder` has the login that may write ([internal/environment](../../internal/environment/README.md#in-a-cluster)); the worker and the nodes use [another one](../environments.md#the-login-for-reading-snapshots), and nobody reads without a login. The nodes pull from outside the pods, so no policy opens the registry for a sandbox. A public registry needs the way outside.
- **`env-builder` makes its sandboxes in a namespace of its own,** a second release of `tada-sandboxes` that opens only `package-mirror:8080`, and reaches the Kubernetes API there.
- **The network is only one barrier.** Temporal also wants a [certificate](../runbooks/change-temporal-certificates.md), which of tada's services only `orchestrator-worker` has, and each service has [its own credentials](../environments.md#credentials-of-each-service), with a role in the database that may do only what its code does. These hold on the pilot too. Between two nodes, Cilium encrypts all of it with WireGuard ([ADR-0049](../adr/0049-which-connections-between-services-are-encrypted-and-who-may-use-temporal.md)); `make kind-policies` shows that too. It has no network policies; there, each connection has a Docker network of its own ([deploy/pilot](../../deploy/pilot/README.md)).

## All services

`make test` compares this table with `cmd/`, [compose](../../dev/compose/compose.yaml) and the agents in `internal/executor/`. **State** is `built` when the service exists there, even if it is not complete, and `planned` otherwise.

<!-- services-start: read by architecture_test.go -->

| Service | State | Phase | Job | Credentials it holds | Source |
| --- | --- | --- | --- | --- | --- |
| `api` | built | 0 | The API for UI and CLI. Today the login with sessions and roles, the tokens of assistants, the repositories and their data levels, the shared backlog, also as files for Backlog.md, work items and runs, messages to agents, interrupts, pauses and takeovers, which the worker carries out, the decision about a change, the transcript of a run and the scoreboard of models | Database, object storage (reads only what an approver sees), its client secret for Dex | Plan 1, ADR-0019 |
| `orchestrator-worker` | built | 0 | Runs the workflows: pipelines and gates. Today it leads a bug fix from a work item to a change, runs the hello path, cleans up the sandboxes and the Forgejo users of runs, deletes [recorded data](../adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md) whose time is over and the [branches of deleted runs](../adr/0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md), copies the [signed versions of the definitions](../adr/0036-the-owner-signs-each-version-of-the-definitions.md) into Postgres, says [why runs failed](pipeline.md#why-a-run-failed), asks a model for the [acceptance criteria](../../internal/planning/README.md) that a person wants, and has the command that stops all runs and the one that tells the alerts of the pilot what needs a person | Certificate for Temporal, database, object storage (writes, deletes, and reads only artifacts), the signing key for run tokens, and two tokens for Forgejo: of `tada-bot`, and of an administrator for users, branch rules and the branches and pull requests of deleted runs. In a cluster also a login that may only read snapshots. Later the key to the sandbox server | Plan 1, ADR-0005, 0019, 0027, 0029, 0036 |
| `tada` | built | 0 | Command-line client, and before the UI the only way to use the pilot. Today login and roles; the repositories and their data levels; the shared backlog, with JSON, and for [assistants](../assistants.md) with instructions and as an MCP server; import and export of a backlog as files of Backlog.md; work items and runs, followed live; messages to agents, interrupt, pause and stop; a run that a person takes over, as a branch in their clone, and their change on its way back; why a run ended, its cost, and where its change, transcript and gate results are; and the decision about its change. For developers also `tada eval`, which measures reviewers on a development machine without `api` (ADR-0031). Nothing that it prints can control the terminal | The session of its user, or the token of an assistant | Plan 1 |
| `dex` | built | 1 | Login of people with GitHub; in the local stack with fixed users. Adopted | Client secret for GitHub, its own signing key, database | ADR-0019 |
| `web` | built | 2 | The pages for people, which run in their browser: the shared backlog with a map, where people also write; runs, the evidence of a run, the decision about its change, the scoreboard of models, and the tokens of the person's assistants. `api` serves them where `WEB_URL` is set, so there is no container of its own. The pilot has them since 2026-12-26 | The session of its user, in a cookie that no script can read | ADR-0007, ADR-0035 |
| `integrations` | built | 1 | The only service that talks to GitHub: copies the product's `main` to Forgejo, opens a pull request for each approved change, brings the next one up to date after a merge, records its merge, and reads the product's `main` and merged pull requests once an hour for reverts and blames. Every five minutes it reads which items of the backlog the merged pull requests of people name or complete. Webhooks in phase 3 | The key of the GitHub App (locally: a token for the stand-in), database, the token of `tada-bot` for Forgejo | Plan 1, 5, ADR-0018, ADR-0025, ADR-0038 |
| `env-builder` | built | 1 | A job: builds the snapshot of the environment of a repository, and a report on its readiness. In a cluster a CronJob that publishes the snapshots of the default branches in a registry, where runs find them | In a cluster the only login that may write snapshots, and in kind a token that reads the fixtures; none reaches a sandbox. For a report, a GitHub token that may see the names of secrets | ADR-0022, 0028 |
| `protection` | built | 1 | A tool for a person and a timer: compares the branch rules on Forgejo and GitHub with the list of protected paths, and sets them. On the pilot, a timer runs it every 15 minutes, and an alert mails a difference | On the pilot, two tokens that can only read: of an administrator of Forgejo, and of the owner at GitHub, who alone sees the exceptions. Only a person sets rules, with their own | ADR-0016 |
| `model-gateway` | built | 1 | The only way to models, for the steps of runs and for [planning](../adr/0050-planning-asks-models-without-a-run-with-a-budget-of-its-own.md): keys, budgets, data level, a record of each call. It can also answer without a provider, from a script or a recording. No run uses it yet | Provider keys, database; object storage (recordings only) where recording or replay is allowed | ADR-0003, 0004, 0017 |
| `audit-copier` | built | 1 | Copies the audit log to write-once object storage, and can [compare the two](../runbooks/check-audit-log.md) | Database, with a role that only reads the audit log; object storage (`audit-log` only, without deleting) | Threat T28 |
| `agentgateway` | built | 2 | The only tool endpoint for sandboxes: speaks MCP and checks the token of the run. In compose and kind; the pilot does not have it yet. Adopted | Keys of the MCP servers, and the one that it shows to `mcp-gateway` | ADR-0015 |
| `mcp-gateway` | built | 2 | Decides on every tool list, call and result, and records each call. Reads the definitions of the tools once a minute; a changed one is blocked until an administrator approves it. The pilot does not have it yet | Database, the key that `agentgateway` shows it, and the keys of the MCP servers | ADR-0015 |
| `backlog-tools` | built | 3 | The MCP server with which agents search and read the released and finished items of their repository, ask a person for a decision, which ends their run, propose other work as drafts, leave a closing note, and store or change the plan of a specification as drafts. It takes run, step and repository only from headers of `agentgateway`. In compose and kind; the pilot does not have it yet | Database, its own key as an MCP server | ADR-0038 |
| `agent-runner` | built | 1 | The main process of a sandbox. Prepares the workspace, passes requests to the agent and makes the patch | Run tokens | ADR-0003 |
| `openhands` | built | 1 | The agent itself: the server from the published image, unchanged. Adopted | Run tokens | ADR-0003 |
| `package-mirror` | built | 1 | Packages for sandboxes, fetched on demand from fixed registries, and facts about new packages for the gates. Adopted: nginx | None | ADR-0021, ADR-0044 |
| `forwarder` | built | 1 | Passes connections from a sandbox to fixed addresses; one for each run. No run uses it yet | None | ADR-0005 |
| `sandbox-launcher` | built | 1 | The first process of a sandbox in Kubernetes: checks the isolation and sets the limits that a pod spec cannot express. The pilot does not use it | None | Threat T06 |
| `docker-proxy` | built | 1 | Gives `orchestrator-worker` what it needs of a Docker daemon, and refuses everything else | The Docker socket, which is as good as root on the machine | Threat T06 |
| `postgres` | built | 0 | The only database, also for Temporal and Forgejo | – | ADR-0009 |
| `temporal` | built | 0 | Workflow engine: state, retries, timers, waiting. Refuses callers without a certificate | Database, its own certificate | ADR-0008 |
| `temporal-schema` | built | 0 | Set-up job: creates the tables of Temporal | Database | Compose |
| `temporal-namespace` | built | 0 | Set-up job: creates the namespace | Certificate for Temporal | Compose |
| `temporal-ui` | built | 0 | Shows workflows to developers, and cannot change them | Certificate for Temporal | Plan 15 |
| `forgejo` | built | 0 | Git for work in progress | Database | ADR-0010 |
| `github-standin` | built | 0 | Second Forgejo that plays GitHub. Local only | Database | ADR-0013 |
| `minio` | built | 0 | Object storage, locally and on the pilot; Hetzner Object Storage elsewhere. Adopted: SILO, a maintained fork of MinIO (image `pgsty/silo`) | – | ADR-0012 |
| `otel-collector` | built | 0 | Receives telemetry and passes it on | None | Plan 11 |
| `prometheus` | built | 0 | Metrics | None | ADR-0012 |
| `loki` | built | 0 | Logs | None | ADR-0012 |
| `tempo` | built | 0 | Traces. Local only for now | None | ADR-0012 |
| `grafana` | built | 0 | Dashboards | None | ADR-0012 |

<!-- services-end -->
