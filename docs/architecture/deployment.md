# Deployment of tada (Think, Architect, Develop, Assure)

**Which machine holds what, and what can reach it?** Solid borders exist today, dashed ones are planned. [How to read the diagrams](README.md#how-to-read-them).

## Pilot: two Hetzner servers

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  subgraph sandboxes["Sandbox server: no platform credentials"]
    sandbox["Sandbox<br/>gVisor"]
    forwarder["Forwarder"]
  end
  subgraph platform["Platform server: holds all credentials"]
    modelgw["model-gateway"]
    agentgw["agentgateway"]
    forgejo[("forgejo")]
    mirror["Package mirror"]
    services["tada's other services"]
    data[("postgres")]
  end
  outside["Model providers"]
  github["GitHub"]
  registries["Package registries"]

  sandbox --> forwarder
  forwarder --> modelgw
  forwarder --> agentgw
  forwarder --> forgejo
  forwarder --> mirror
  modelgw --> outside
  mirror --> registries
  services --> data
  services --> github

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class modelgw,agentgw,mirror,services,forwarder service
  class forgejo,data store
  class outside,github,registries external
  class sandbox sandbox
  class modelgw,agentgw,mirror,services,forwarder,forgejo,data,outside,github,registries,sandbox planned
```

- "tada's other services" are `api`, `dex`, `orchestrator-worker`, `audit-copier`, `integrations`, `env-builder`, `temporal` and, from phase 2, `mcp-gateway` with the MCP servers. agentgateway also starts in phase 2.
- **`orchestrator-worker` starts and removes sandboxes** with Docker over SSH. This connection is not drawn. The image of tada's services has neither `docker` nor `ssh` yet. `docker-proxy` should run on the sandbox server too, so that the key of the worker opens only its socket and not the whole daemon. Both are part of TASK-12.15.
- **`dex` also connects to GitHub,** for the login of people. `api` and `dex` are reachable only through a VPN, never openly.
- **Snapshots of environments** are images in the Docker of the sandbox server. `env-builder` makes them there, in a sandbox that reaches only the package mirror.
- Backups of `postgres` go to Hetzner Object Storage. `audit-copier` copies the audit log there too, to a bucket with object lock. This connection is not drawn.
- Each run has its own isolated network with its own forwarder, which leads only to fixed addresses. Both are built and tested locally ([internal/sandbox](../../internal/sandbox/README.md)).
- **The forwarder leads to the package mirror only for runs that may pull packages** ([ADR-0021](../adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md)).
- The sandbox server **never opens a connection** to the platform, except through the forwarder.
- A sandbox has no DNS, no route to the internet and no route to another run.
- The firewall of the platform server and Hetzner's Cloud Firewall still hold after an escape from a sandbox.

- **Temporal refuses every caller without a [certificate](../runbooks/change-temporal-certificates.md)**, also on this server. It has no network policies, so Temporal must not depend on the network alone.

**Not decided yet:** how the platform server runs tada's services (ADR-0005).

## Local: compose and kind

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart TB
  subgraph kind["kind with Cilium"]
    kapp["api<br/>orchestrator-worker<br/>model-gateway<br/>audit-copier"]
    kdeps[("Backing<br/>services")]
    kbox["Sandboxes<br/>as pods"]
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

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class capp,kapp,cobs,cproxy service
  class cdeps,kdeps store
  class cbox,kbox sandbox
```

## Environments side by side

| | Compose | kind | Pilot | Production |
| --- | --- | --- | --- | --- |
| **State** | Exists | Exists | Planned, phase 1 | Later |
| **Backing services** | `postgres`, `temporal`, `minio`, `forgejo`, `github-standin`, `package-mirror` | As compose | `postgres`, `temporal`, `forgejo`, `package-mirror` | As the pilot |
| **Sandboxes** | Docker, runc; gVisor when chosen | Pods | Docker, gVisor, own server | Pods, gVisor node pool |
| **Between services** | Open, except Temporal's certificates | Network policies that [deny by default](services.md#allowed-connections), and certificates | Certificates; networks to be decided | As kind |
| **Egress control** | Docker networks and forwarder | Cilium | Docker networks, forwarder, firewalls | Cilium |
| **Login of people** | Development login; Dex with fixed users in the profile `auth` | Development login | Dex with GitHub | Dex with GitHub |
| **Product repositories** | `github-standin` | `github-standin` | GitHub | GitHub |
| **Object storage** | `minio` | `minio` | Hetzner Object Storage or MinIO | Hetzner Object Storage |
| **Telemetry** | Optional, profile `obs` | None | Prometheus, Loki, Grafana | The same, with Tempo when needed |

In compose, `orchestrator-worker` starts sandboxes through `docker-proxy` for the agents of runs, and removes those that are left over. In kind it does the same through the Kubernetes API, and finds the snapshots of environments in the local image registry. The other entries about sandboxes and egress show the plan.

Settings per environment are in [environments.md](../environments.md), and what a local test does not prove is in [dev-parity.md](../dev-parity.md).

Sources: [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md), [ADR-0012](../adr/0012-mvp-infrastructure-cut-list-and-growth-path.md), [ADR-0013](../adr/0013-four-test-tiers-with-the-inner-loop-on-one-machine.md), [ADR-0015](../adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md), plan section [14](../../plans/01-platform-plan-v3.md#14-infrastructure-mvp-cut-list-and-growth-path).
