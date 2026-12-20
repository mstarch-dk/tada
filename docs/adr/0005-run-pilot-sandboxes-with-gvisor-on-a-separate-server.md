# ADR-0005: Run pilot sandboxes with gVisor on a separate server

- **Status:** Accepted
- **Date:** 2026-12-18
- **Deciders:** Martin Starch

## Context

In phase 1, agents run untrusted code from a real repository on Hetzner. Plan v3 contradicts itself about the protection: section 7 requires gVisor and default-deny egress, while section 14 plans a single server and postpones Cilium and gVisor. Without a decision, the first real run could happen with neither, next to the provider keys. This is open item O1 of the [threat model](../threat-model.md), and concerns threats T06 (escape), T10 (data leaves through the network) and T24 (misuse of internal services).

[ADR-0003](0003-run-agents-with-the-openhands-agent-server.md) already fixes one sandbox per run, and a `SandboxProvider` for Docker and for Kubernetes.

### Facts that limit the choice

Checked on 2026-12-18. "Tested" means on a development machine with Docker 29.9.2 and runc, not on Hetzner and not with gVisor.

| Fact | Source |
| --- | --- |
| `169.254.169.254` serves the server's name, ID, public IPv4 address, private networks, zone and region, without a login | [API documentation](https://docs.hetzner.cloud/reference/cloud) |
| The same address also serves the **user data**, the start-up configuration given when the server is created. An IPv6 address, `fe80::a9fe:a9fe`, serves the same | [cloud-init's module for Hetzner](https://github.com/canonical/cloud-init/blob/main/cloudinit/sources/DataSourceHetzner.py), written by Hetzner staff. The API documentation does not mention it |
| Hetzner's Cloud Firewall **does not filter** the metadata address, Hetzner's DNS resolvers, or private networks | [Firewall FAQ](https://docs.hetzner.com/cloud/firewalls/faq/) |
| Cloud servers cannot run virtual machines | [Server FAQ](https://docs.hetzner.com/cloud/servers/faq/) |
| gVisor does not need that: its default platform, `systrap`, runs in a virtual machine | [gVisor platforms](https://gvisor.dev/docs/user_guide/platforms/) |
| Docker's own DNS does not work under gVisor in a user-defined network | [gVisor FAQ](https://gvisor.dev/docs/user_guide/faq/) |
| In a Docker network with `--internal`, a container still reaches services on the host, such as SSH. With gateway mode `isolated` the host has no IPv4 address there | [Docker documentation](https://docs.docker.com/engine/network/port-publishing/), and tested |

So the Cloud Firewall alone cannot give default-deny. The rules must be on the servers.

## Decision

**The pilot uses two Hetzner Cloud servers. The platform server runs tada's services and holds all credentials. The sandbox server runs only sandboxes, in Docker with gVisor, and holds no platform credentials. A sandbox has no route to anything except a forwarder that leads to three services of the platform.**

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
    J["Forgejo"]
    M["Package mirror"]
    W["Worker"]
  end
  A --> F
  F --> G
  F --> J
  F --> M
  W -- "SSH: starts and removes sandboxes" --> S
```

### Isolation

1. **gVisor is required.** On the sandbox server, the provider starts sandboxes and their service sidecars with the runtime `runsc` only. If it is missing, the run fails; there is no fallback to runc. gVisor uses its own network stack, never `--network=host`.
2. **Container settings** as in T06: not root, no capabilities, read-only root file system, limits on CPU, memory, processes and disk, no Docker socket, no host mounts.
3. **The platform connects to the sandbox server, never the other way round.** The worker uses Docker over SSH. Its key gives full control of the sandbox server, and stays on the platform server. No Temporal worker runs on the sandbox server, because it would need access to Temporal.
4. **What is on the sandbox server:** the code of the current run and its run tokens. No provider key, GitHub key, database password or backup.

### Egress, denied by default

| Way out | How it is closed |
| --- | --- |
| **Internet and private network** | Each run has its own Docker network, `--internal` with gateway mode `isolated` and without IPv6. There is no route out |
| **Permitted services** | A forwarder in the run's network passes connections to fixed addresses and ports: `model-gateway`, Forgejo and the package mirror. It accepts no destination from the sandbox and holds no credentials. `mcp-gateway` is added in phase 2 |
| **DNS** | None. The names of the permitted services are in the sandbox's `/etc/hosts` and point to the forwarder. No resolver is reachable |
| **Metadata address** | No route from the sandbox. The server's firewall also drops `169.254.169.254` and `fe80::a9fe:a9fe` for everything except root, which cloud-init needs. **User data never contains a secret** |
| **Addresses of the sandbox server** | The host has no IPv4 address in the run's network. Its firewall also drops all IPv4 and IPv6 that arrives from sandbox networks |
| **Other runs** | One network per run |
| **Other ports of the platform server** | The forwarder does not lead there. The platform server's own firewall accepts only the permitted ports from the sandbox server, because the Cloud Firewall does not filter private networks |

**After an escape** the attacker controls the sandbox server, so its own rules no longer count. Two limits remain outside it: the firewall of the platform server, and the Cloud Firewall. The latter blocks the internet in both directions while sandboxes run. Outbound rules must contain at least one entry, since an empty list allows everything. Agent images come from the platform server. For updates, outbound traffic is opened only while no sandbox runs.

### Proof before the first real run

A test on the pilot servers must show, from inside a sandbox:

- The runtime is gVisor.
- The three permitted services answer.
- These fail: an external address, a DNS lookup of a random name, both metadata addresses, every address of both servers on other ports, and a sandbox of another run. The name server of the test domain sees no query.
- With the sandbox server's own firewall switched off, the platform server and the Cloud Firewall still block what they should.

It runs again after each change to the servers, and the provider refuses real repositories until it has passed. The network design was tested locally: only the forwarder was reachable, and the host, the metadata address, another run and the internet were not.

## Comparison

- **A. One server, plain Docker.** Everything together, with runc.
- **B. One server, gVisor.** Everything together, sandboxes under gVisor.
- **C. Two servers, Docker and gVisor** (chosen).
- **D. Two-node k3s** with Cilium, gVisor and a tainted sandbox node.
- **E. A dedicated server with microVMs** (Kata or Firecracker).

| Criterion | A | B | **C** | D | E |
| --- | --- | --- | --- | --- | --- |
| **Isolation** | Weak: shared kernel | Good | Good | Good | Best: hardware boundary |
| **Egress enforcement** | On the same machine as the attacker | As A | Also outside the sandbox server | Cilium per pod, also by name. After an escape, as C if the firewalls are set up too | Must be built, like C |
| **Separation from credentials** | None: an escape reaches everything | None: the same | Separate machine | Separate node, but it has a node credential of the cluster | None on one machine |
| **Effort** | Lowest | Low | Medium: second server, SSH, two firewalls | High: cluster, Cilium and the Kubernetes provider must be ready for the pilot | Highest: a new runtime |
| **Extra cost per month** | None | None | About €36 | About €36 | From about €87 |

Costs are without VAT. C and D assume one extra server of type CPX32 (4 vCPU, 8 GB) at €35.49 plus €0.50 for IPv4, as [reported in October 2026](https://www.bitdoze.com/hetzner-cloud-cost-optimized-plans/). The study of OpenHands used 4 CPUs and 4 GB per run, so this fits one run at a time. The cheaper CX33 (€8.49) was not available then. E is the lowest price in [Hetzner's server auction](https://www.hetzner.com/sb/). Check prices before ordering.

**Why C.** The largest damage is an escape that reaches the provider and GitHub keys. Only a separate machine limits that when gVisor fails. Compared with D, it uses the Docker provider that compose needs anyway, and no cluster has to be operated.

## Consequences

- **Sandboxes and credentials do not share a machine,** so there is no such risk to accept. What remains: code that escapes can read the run in progress, use its tokens until they expire, and send data out through Hetzner's DNS resolvers, which the Cloud Firewall always allows.
- **Phase 1 gets more work:** Terraform for two servers, a private network and firewalls; the forwarder; Docker over SSH in the provider; and the test above.
- **The trial run of ADR-0003 must use gVisor.** The OpenHands image and the toolchain of the pilot repository have not been tried with it. A repository that does not work under gVisor is not supported.
- **The adapter needs a way in.** OpenHands is an HTTP server inside the isolated network, which the host cannot reach by address. Phase 1 chooses between `docker exec` and a forwarder in the other direction.
- **Compose uses the same networks and forwarder,** with runc instead of gVisor. A local pass does not prove the isolation of the pilot.
- **Kubernetes is not used for sandboxes in the pilot.** The Kubernetes provider is tested in kind, where Cilium stays. How the platform server runs tada's services is still open.
- **Updates need a window** without runs.
- TASK-2 (package mirror) and TASK-4 (internal services) are still needed: the permitted services are themselves a way out.

*Note 2026-12-20, TASK-12.1: the trial [passed](../research/gvisor.md). The OpenHands image and the checks of market-radar work under gVisor, in WSL2; the pilot server must confirm it. The adapter uses `docker exec` in phase 1. At the limit on processes, gVisor ends the whole sandbox, unlike runc.*

*Note 2026-12-20, TASK-12.5: the provider and the forwarder are [built](../../internal/sandbox/README.md), and the network design holds under runc and gVisor in WSL2. Writable directories are kept in memory, so the sandbox server needs memory for the files of a run too. The forwarder uses the normal runtime of Docker, because it is our own code. Service sidecars use gVisor, as decided.*

*Note 2026-12-20, TASK-12.6: the provider for Kubernetes is [built](../../internal/sandbox/README.md#how-the-kubernetes-provider-isolates) and passes the same contract test in kind, with runc. The pilot does not use it. It has [not run under gVisor](../dev-parity.md#gvisor).*

## Alternatives considered

- **A, one server with plain Docker:** fails the minimum controls of the threat model. Acceptable only for the fixture repositories.
- **B, one server with gVisor:** saves about €36 a month and some set-up. But one flaw in gVisor, or one mistake in a container setting, exposes all credentials. The owner would have to accept that risk.
- **D, k3s with Cilium:** the direction for production. It adds the operation of a cluster to the phase that should deliver the first real pull request.
- **E, microVMs:** Cloud servers cannot run them, and the dedicated server would still need a second machine for the credentials.
- **Only the Cloud Firewall:** does not filter metadata, DNS resolvers or private networks.
- **A DNS server with a list of names:** not needed while there are three fixed services.

## Revisit trigger

- The agent or the pilot repository does not work under gVisor, or is too slow in the trial run.
- More than a few runs at once are needed, or a second sandbox server. Then compare with D.
- A role needs an external address in its egress profile. The forwarder would then need rules per name.
- gVisor or Docker has a flaw that breaks this isolation.
- The move to Kubernetes in production. Section 7 of the plan then applies as written: gVisor node pool and Cilium.
