# Deployment of tada (Think, Architect, Develop, Assure)

**Which machine holds what, and what can reach it?** Solid borders exist today, dashed ones are planned. [How to read the diagrams](README.md#how-to-read-them).

## Pilot: two Hetzner servers

```mermaid
flowchart LR
  internet["GitHub,<br/>model providers"]
  backup[("Hetzner<br/>Object Storage")]

  subgraph platform["Platform server: holds all credentials"]
    services["api, orchestrator-worker,<br/>integrations, env-builder"]
    data["postgres, temporal"]
    modelgw["model-gateway"]
    forgejo["forgejo"]
    mirror["Package mirror"]
    agentgw["agentgateway<br/>phase 2"]
    policy["mcp-gateway,<br/>MCP servers<br/>phase 2"]
  end

  subgraph sandboxes["Sandbox server: no platform credentials"]
    subgraph net["Isolated network, one per run"]
      sandbox["Sandbox<br/>gVisor"]
      forwarder["Forwarder<br/>fixed addresses only"]
    end
  end

  services -->|"Docker over SSH"| sandboxes
  sandbox --> forwarder
  forwarder --> modelgw
  forwarder --> forgejo
  forwarder --> mirror
  forwarder --> agentgw
  agentgw --> policy
  services --> data
  services --> internet
  modelgw --> internet
  data -->|"backups"| backup

  classDef planned stroke-dasharray:5 5
  class internet,backup,services,data,modelgw,forgejo,mirror,agentgw,policy,sandbox,forwarder planned
```

- The sandbox server **never opens a connection** to the platform, except through the forwarder.
- A sandbox has no DNS, no route to the internet and no route to another run.
- The firewall of the platform server and Hetzner's Cloud Firewall still hold after an escape from a sandbox.

**Not decided yet:** how the platform server runs tada's services (ADR-0005).

## Local: compose and kind

```mermaid
flowchart LR
  subgraph compose["Docker Compose: make dev-up, make dev-app-up"]
    capp["api, orchestrator-worker"]
    cdeps["postgres, temporal, minio,<br/>forgejo, github-standin"]
    cobs["otel-collector, tempo,<br/>prometheus, loki, grafana"]
    csandbox["Sandboxes as containers<br/>runc, same networks as the pilot"]
  end
  subgraph kind["kind with Cilium: make kind-up, make kind-app"]
    kapp["api, orchestrator-worker"]
    kdeps["postgres, temporal, minio,<br/>forgejo, github-standin"]
    ksandbox["Sandboxes as pods<br/>network policies"]
  end

  capp --> cdeps
  capp -.-> cobs
  capp -.-> csandbox
  kapp --> kdeps
  kapp -.-> ksandbox

  classDef planned stroke-dasharray:5 5
  class csandbox,ksandbox planned
```

## Environments side by side

| | Compose | kind | Pilot | Production |
| --- | --- | --- | --- | --- |
| **State** | Exists | Exists | Planned, phase 1 | Later |
| **Sandboxes** | Docker, runc | Pods | Docker, gVisor, own server | Pods, gVisor node pool |
| **Egress control** | Docker networks and forwarder | Cilium | Docker networks, forwarder, firewalls | Cilium |
| **Product repositories** | `github-standin` | `github-standin` | GitHub | GitHub |
| **Object storage** | `minio` | `minio` | Hetzner Object Storage or MinIO | Hetzner Object Storage |
| **Telemetry** | Optional, profile `obs` | None | Prometheus, Loki, Grafana | The same, with Tempo when needed |

No environment has sandboxes yet, so the rows about sandboxes and egress show the plan.

Settings per environment are in [environments.md](../environments.md), and what a local test does not prove is in [dev-parity.md](../dev-parity.md).

Sources: [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md), [ADR-0012](../adr/0012-mvp-infrastructure-cut-list-and-growth-path.md), [ADR-0013](../adr/0013-four-test-tiers-with-the-inner-loop-on-one-machine.md), [ADR-0015](../adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md), plan section [14](../../plans/01-platform-plan-v3.md#14-infrastructure-mvp-cut-list-and-growth-path).
