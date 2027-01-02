# Deployment of tada (Think, Architect, Develop, Assure)

**Which machine holds what, and what can reach it?** Solid borders exist today, dashed ones are planned. [How to read the diagrams](README.md#how-to-read-them).

## Pilot: two Hetzner servers

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  people["People"]
  admin["Machine of the<br/>server administrator"]
  subgraph sandboxes["Sandbox server: no platform credentials"]
    sandbox["Sandbox, gVisor<br/>implementer or planner"]
    forwarder["Forwarder"]
    proxy["docker-proxy"]
  end
  subgraph platform["Platform server: holds all credentials"]
    modelgw["model-gateway"]
    agentgw["agentgateway"]
    tools["mcp-gateway,<br/>backlog-tools"]
    forgejo[("forgejo")]
    mirror["Package mirror"]
    services["tada's other services"]
    integrations["integrations"]
    protection["protection<br/>every 15 minutes"]
    data[("postgres, with<br/>the shared backlog<br/>minio")]
  end
  backup[("Backups<br/>Hetzner Object Storage")]
  outside["Model providers"]
  github["GitHub"]
  registries["Package registries,<br/>deps.dev"]

  sandbox --> forwarder
  forwarder -->|"tunnel"| modelgw
  forwarder -->|"tools"| agentgw
  agentgw --> tools
  tools -->|"backlog"| data
  forwarder --> forgejo
  forwarder --> mirror
  modelgw --> outside
  services -->|"new packages"| mirror
  mirror --> registries
  services --> data
  integrations -->|"pull requests"| github
  integrations -->|"synchronises"| forgejo
  integrations --> data
  services -->|"SSH, tunnel"| proxy
  proxy -->|"starts"| sandbox
  people -->|"VPN"| services
  admin -->|"snapshots, images<br/>of services"| sandboxes
  data -->|"every night"| backup
  protection -->|"compares rules"| forgejo
  protection -->|"compares rules"| github

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  class people,admin person
  class modelgw,agentgw,tools,mirror,services,integrations,forwarder,proxy,protection service
  class forgejo,data store
  class outside,github,registries,backup external
  class sandbox sandbox
```

**Both servers run since 2026-12-21,** without a real repository so far. `integrations` is [there](../runbooks/update-pilot.md#integrations-for-the-first-time) since 2026-12-24. The set-up is in [deploy/pilot/](../../deploy/pilot/README.md). The platform server runs the services with Docker Compose, as decided in [ADR-0024](../adr/0024-run-the-platform-server-with-docker-compose.md).

- "tada's other services" are `api`, `dex`, `orchestrator-worker`, `audit-copier`, `env-builder` and `temporal`. Agents reach the backlog through `agentgateway`, `mcp-gateway` and `backlog-tools`, on the servers since 2026-12-28 (TASK-21.33 [Signed definitions, pilot]). Each tool is hidden until an administrator approves it, and at the moment none is approved. Telemetry runs there too: `prometheus`, `loki`, `grafana`, `alertmanager`, which sends mails, and `alloy`, which reads the logs.
- **`orchestrator-worker` starts and removes sandboxes** with Docker over SSH. Its key opens only the socket of `docker-proxy` on the sandbox server, and not the whole daemon.
- **`docker-proxy` starts no sandbox until the server has passed [the proof](../../internal/dockerproxy/README.md#the-proof-of-the-server) of ADR-0005** in its present state. A set-up, a deployment, another kernel or an open way to the internet ends that.
- **People reach the platform server only through a VPN,** WireGuard. Its UDP port is the only one that is open to the internet. In the VPN the server has two addresses: `10.78.0.254` only for `api` and its pages, and `10.78.0.1` for Forgejo, Dex, Grafana and the Temporal UI. A browser sends a cookie to every port of an address, so they must not share one ([ADR-0035](../adr/0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md)).
- **The definitions of agents, pipelines and gates come from `platform-config`** on `forgejo`, in versions that the owner signs with a key that no server has. `orchestrator-worker` copies them, and an [alert](../admin/alerts.md#definitionsrefused) mails when it refuses one or finds a changed one ([ADR-0036](../adr/0036-the-owner-signs-each-version-of-the-definitions.md)). A run follows the newest version from its begin to its end; `api` reads the versions too, and says why none can begin.
- **Metrics and logs of the sandbox server are fetched** by the platform server.
- **`integrations` alone can write to GitHub,** with the key of the [GitHub App](../runbooks/github-app.md). The firewall lets it reach only the published addresses of GitHub and DNS, and nothing connects to it. A timer checks every 5 minutes whether GitHub takes the key, and an alert follows if not.
- **What tada stopped itself reaches a person by mail.** A timer runs `orchestrator-worker attention` every 2 minutes in the container of the worker. It reads from `postgres` which repositories tada has paused and which approved tools their servers changed, and `alertmanager` mails it, without any text of an agent or a stranger ([all alerts](../admin/alerts.md#work-of-tada)).
- **`dex` also connects to GitHub,** for the login of people.
- **`protection` compares the rules** of every repository on `forgejo` and of the products on GitHub with the list of protected paths, with two tokens that can only read. A timer starts it; an alert mails each difference ([runbook](../runbooks/protected-paths.md)).
- **Snapshots of environments** are images in the Docker of the sandbox server. The server administrator makes them with `env-builder` on their own machine and sends them over SSH with `pilot ship`, together with the images of the services that an environment names, such as Postgres. Nothing on the sandbox server can fetch an image, and a run whose image is missing goes to a person before it costs anything.
- Backups of `postgres`, `forgejo` and `minio` go to Hetzner Object Storage, in another project, encrypted on the server.
- **`audit-copier` copies the audit log to `minio`,** to a bucket with object lock. That is the same server, so whoever takes it over reaches the copy too; only the nightly backup is elsewhere. A locked bucket at Hetzner is still open. Copies are locked for 365 days ([ADR-0027](../adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)).
- Each run has its own isolated network with its own forwarder, which leads only to fixed addresses. Both are built and tested locally ([internal/sandbox](../../internal/sandbox/README.md)).
- **The forwarder leads to the package mirror only for runs that may pull packages** ([ADR-0021](../adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md)).
- **Everything between the two servers goes through a tunnel of its own,** also WireGuard, because Hetzner does not encrypt its private network ([ADR-0049](../adr/0049-encrypt-between-servers-and-only-the-orchestrator-uses-temporal.md)): what sandboxes send to the platform server, Docker over SSH, metrics and logs. The platform server opens it, and the firewalls let nothing past it but SSH of the server administrator. An [alert](../admin/alerts.md#tunneldown) comes when it breaks.
- The sandbox server **never opens a connection** to the platform, except through the forwarder.
- A sandbox has no DNS, no route to the internet and no route to another run.
- The firewall of the platform server and Hetzner's Cloud Firewall still hold after an escape from a sandbox.

- **Temporal refuses every caller without a [certificate](../runbooks/change-temporal-certificates.md)**, also on this server. Of tada's services only `orchestrator-worker` has one. There are no network policies. Instead, every [allowed connection](services.md#allowed-connections) has a Docker network of its own. Such a network has no direction, so `backlog-tools` could also connect to `mcp-gateway`, which decides nothing without a key that `backlog-tools` does not have.

## Local: compose and kind

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart TB
  subgraph kind["kind with Cilium"]
    kapp["api<br/>orchestrator-worker<br/>model-gateway<br/>audit-copier"]
    kdeps[("Backing<br/>services")]
    kbox["Sandboxes<br/>as pods"]
    kbuild["env-builder<br/>CronJob"]
  end
  kreg[("Snapshot registry<br/>login to read, another<br/>to write")]
  subgraph gvisor["kind tada-gvisor, only during a test"]
    gbox["Sandboxes as pods<br/>gVisor"]
    gplain["Node with a false<br/>runsc"]
  end
  subgraph compose["Docker Compose"]
    capp["api<br/>orchestrator-worker<br/>model-gateway<br/>audit-copier"]
    cdeps[("Backing<br/>services")]
    cproxy["docker-proxy"]
    cbox["Sandboxes<br/>as containers"]
    cobs["Telemetry<br/>profile obs"]
  end

  capp --> cdeps
  capp --> cproxy
  cproxy --> cbox
  capp -.-> cobs
  kapp --> kdeps
  kapp --> kbox
  kapp -->|"reads"| kreg
  kbox -->|"image pulled<br/>by the node"| kreg
  kbuild -->|"installs in"| kbox
  kbuild -->|"publishes"| kreg

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class capp,kapp,cobs,cproxy,kbuild service
  class cdeps,kdeps,kreg store
  class cbox,kbox,gbox,gplain sandbox
```

## Environments side by side

| | Compose | kind | Pilot | Production |
| --- | --- | --- | --- | --- |
| **State** | Exists | Exists | Exists, without a real repository | Later |
| **Backing services** | `postgres`, `temporal`, `minio`, `forgejo`, `github-standin`, `package-mirror` | As compose | `postgres`, `temporal`, `minio`, `forgejo`, `package-mirror` | As the pilot, without `minio` |
| **Sandboxes** | Docker, runc; gVisor when chosen | Pods, runc; gVisor in the test cluster `tada-gvisor` | Docker, gVisor, own server | Pods, gVisor node pool |
| **Between services** | Open, except Temporal's certificates | Network policies that [deny by default](services.md#allowed-connections), and certificates | Certificates, and one Docker network for each allowed connection | As kind |
| **Egress control** | Docker networks and forwarder | Cilium | Docker networks, forwarder, firewalls | Cilium, which balances Services in the packets of pods, for gVisor |
| **Login of people** | Development login; Dex with fixed users in the profile `auth` | Development login | Dex with GitHub | Dex with GitHub |
| **Product repositories** | `github-standin` | `github-standin` | GitHub | GitHub |
| **Object storage** | `minio` | `minio` | `minio`; backups in Hetzner Object Storage | Hetzner Object Storage |
| **Telemetry** | Optional, profile `obs` | None | Prometheus, Loki, Grafana, Alertmanager | The same, with Tempo when needed |

In compose, `orchestrator-worker` starts sandboxes through `docker-proxy` for the agents of runs, and removes those that are left over. In kind it does the same through the Kubernetes API, and finds the snapshots of environments in a registry of their own, next to the cluster. The CronJob `env-builder` builds them there every five minutes, in sandboxes of the namespace `tada-builds`, and is the only one with the login that may write. `orchestrator-worker` and the nodes have one that may only read, and nobody reads without a login. A sandbox cannot reach the registry: its node pulls the image. The other entries about sandboxes and egress show the plan.

`make kind-gvisor-test` makes a second kind cluster, `tada-gvisor`, next to `tada`, and deletes it after the test. One node for sandboxes runs them under gVisor. The other one has a handler `runsc` that is really runc, to show that such a node starts no sandbox. Only the image registry is shared with `tada`.

Settings per environment are in [environments.md](../environments.md), and what a local test does not prove is in [dev-parity.md](../dev-parity.md).

Sources: [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md), [ADR-0012](../adr/0012-mvp-infrastructure-cut-list-and-growth-path.md), [ADR-0013](../adr/0013-four-test-tiers-with-the-inner-loop-on-one-machine.md), [ADR-0015](../adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md), [ADR-0024](../adr/0024-run-the-platform-server-with-docker-compose.md), plan section [14](../../plans/01-platform-plan-v3.md#14-infrastructure-mvp-cut-list-and-growth-path).
