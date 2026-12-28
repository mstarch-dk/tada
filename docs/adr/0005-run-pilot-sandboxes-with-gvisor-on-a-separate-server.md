# ADR-0005: Run pilot sandboxes with gVisor on a separate server

- **Status:** Accepted
- **Date:** 2026-12-18
- **Changed:** 2026-12-28, TASK-34.2
- **Deciders:** Martin Starch

## Context

Agents run untrusted code from real repositories. That code can try to escape (T06), to carry data out through the network (T10), and to misuse internal services (T24). The worst case is an escape that reaches the keys of the model providers and of GitHub.

The pilot runs on Hetzner Cloud, and three facts there limit the choice:

- **The Cloud Firewall does not filter everything.** The [metadata address, Hetzner's DNS resolvers and private networks](https://docs.hetzner.com/cloud/firewalls/faq/) stay open. The metadata address also serves the start-up configuration of the server.
- **Cloud servers cannot run virtual machines,** so microVMs are not possible there. gVisor does not need them.
- **In a Docker network with `--internal`, a container still reaches the host,** unless its gateway mode is `isolated`.

So default-deny has to be enforced on the servers.

## Decision

**The pilot uses two servers. The platform server runs tada's services and holds all credentials. The sandbox server runs only sandboxes, in Docker with gVisor, and holds no platform credentials. A sandbox has no route to anything except a forwarder that leads to a few fixed services of the platform.**

```mermaid
flowchart LR
  subgraph S["Sandbox server: no platform credentials"]
    subgraph N["Isolated network, one per run"]
      A["Sandbox<br/>(gVisor)"]
      F["Forwarder"]
    end
  end
  subgraph P["Platform server: all credentials"]
    G["model-gateway"]
    T["agentgateway<br/>(not on the pilot yet)"]
    J["Forgejo"]
    M["package-mirror"]
    W["Worker"]
  end
  A --> F
  F --> G
  F --> T
  F --> J
  F --> M
  W -- "SSH: starts and removes sandboxes" --> S
```

### Isolation

1. **gVisor is required.** If the runtime `runsc` is missing, the run fails. There is no fallback.
2. **Each run gets its own sandbox,** never shared or reused: not root, no capabilities, a read-only root, limits on processors, memory and processes, no Docker socket and no host mounts.
3. **Only the platform controls the sandbox server.** The worker uses Docker over SSH. Its key opens only the socket of `docker-proxy`, which allows nothing but sandboxes ([internal/dockerproxy](../../internal/dockerproxy/README.md)). In the other direction only the forwarder connects, to the ports of the services that it leads to.

### Egress, denied by default

| Way out | How it is closed |
| --- | --- |
| **Internet, private network, other runs** | Each run has a Docker network of its own, `--internal` with gateway mode `isolated` and without IPv6. There is no route out |
| **Permitted services** | The forwarder passes connections to fixed addresses and ports. It accepts no destination from the sandbox and holds no credentials. A step gets only the services that it needs |
| **DNS** | None. The names of the services are in the sandbox's `/etc/hosts` |
| **Metadata address** | No route, and the server's firewall drops it for everybody but root. **User data never contains a secret** |
| **Both servers** | The firewall of the sandbox server drops what comes from sandbox networks. That of the platform server accepts only the permitted ports |

**After an escape** the attacker controls the sandbox server, so its own rules no longer count. The firewall of the platform server and the Cloud Firewall remain, and the latter blocks the internet while sandboxes run.

### Proof

A test on the servers shows from inside a sandbox that the runtime is gVisor, that the permitted services answer, and that nothing else does, also with the sandbox server's own firewall switched off. It runs after each change to the servers, and tada refuses real repositories until it has passed. It passed on the pilot, last on 2026-12-24 ([O1](../threat-model.md)).

[internal/sandbox](../../internal/sandbox/README.md) says how it is built.

### Comparison

| | One server, plain Docker | One server, gVisor | **Two servers, gVisor** | Two-node k3s with Cilium | Dedicated server with microVMs |
| --- | --- | --- | --- | --- | --- |
| **Isolation** | Weak: shared kernel | Good | Good | Good | Best |
| **An escape reaches** | Everything | Everything | The sandbox server | A node with a credential of the cluster | Everything on that machine |
| **Effort** | Lowest | Low | Medium | High: a cluster to operate | Highest: a new runtime |
| **Extra cost per month** | None | None | About €36 | About €36 | From about €87 |

Only a separate machine limits the damage when gVisor fails. Compared with k3s, no cluster has to be operated.

## Consequences

- **What remains after an escape:** the code can read the runs in progress, use their tokens until they end, and send data out through Hetzner's DNS resolvers.
- **A repository that does not work under gVisor is not supported.** The OpenHands image and the checks of market-radar work ([trial](../research/gvisor.md)).
- **Writable directories are in memory,** so the sandbox server needs memory for the files of a run too.
- At the limit on processes, gVisor ends the whole sandbox, unlike runc.
- **Locally, compose uses the same networks and forwarder with runc.** A local pass does not prove the isolation of the pilot.
- **Kubernetes has a provider too,** which passes the same contract test in kind with runc. The pilot does not use it.
- **Updates need a window** without runs.

## Alternatives considered

- **One server with gVisor:** saves about €36 a month. But one flaw in gVisor, or one mistake in a setting, exposes all credentials.
- **k3s with Cilium:** the direction for production, where the same rules apply with a gVisor node pool. It would have added a cluster to the phase that should deliver the first pull request.
- **Only the Cloud Firewall:** see the facts above.
- **A DNS server with a list of names:** not needed for a few fixed services.

## Revisit trigger

- A second sandbox server is needed, or the move to Kubernetes in production.
- A role needs an external address. The forwarder would then need rules per name.
- gVisor or Docker has a flaw that breaks this isolation.
