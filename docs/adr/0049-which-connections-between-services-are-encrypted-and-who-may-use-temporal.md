# ADR-0049: Which connections between services are encrypted, and who may use Temporal

- **Status:** Accepted
- **Date:** 2026-12-27
- **Deciders:** Martin Starch

## Context

Threat [T24](../threat-model.md#t24-misuse-of-internal-services) has two gaps left, after each service got [its own role in Postgres](../environments.md#roles-in-postgres) (TASK-42 [Database roles and encryption]):

- Connections to Postgres, MinIO and Forgejo are not encrypted. Who can read the network reads passwords and code.
- Every certificate for Temporal gives all rights there.

**Where the traffic goes today:**

| Connection | On the pilot | Who could read it |
| --- | --- | --- |
| Services to Postgres, MinIO and Forgejo | Stays inside the platform server, on a Docker network of its own for each connection | Only root on that server, who also has every password, and the data |
| Services to Temporal | The same, and already with certificates on both sides | Nobody |
| **Sandboxes to Forgejo, `model-gateway` and the package mirror** | **From the sandbox server to the platform server, over Hetzner's private network, as plain HTTP:** the token of the run, code, prompts and answers | Hetzner, or somebody who gets into that network |
| Prometheus to the metrics of the sandbox server | The same network, plain HTTP: load and state, no secret | The same |
| `orchestrator-worker` to Docker on the sandbox server | SSH | Nobody |
| People | WireGuard | Nobody |
| To GitHub, providers and backups | TLS | Nobody |

Hetzner says that its private network is isolated, "but not automatically encrypted", and recommends encryption for sensitive traffic ([FAQ](https://docs.hetzner.com/cloud/networks/faq/), read on 2026-12-27). In a cluster, all connections in the table can go from one node to another over such a network.

**What Temporal can do.** Its own authoriser knows four rights for a namespace: read, write, worker and admin. It takes them from a signed token (JWT), so somebody has to issue and renew tokens. The names in our certificates count only in a server that we build ourselves ([Temporal](https://docs.temporal.io/self-hosted-guide/security), read on 2026-12-27). As far as its documentation says, a rule for one kind of signal needs such a server too.

**What `api` needs there.** Runs, pauses and approvals go through Postgres, and the worker reads them from there. `api` uses Temporal for one thing only: to start the hello path, a test of the environment ([internal/hello](../../internal/hello/workflow.go)).

## Decision

The owner accepted all three on 2026-12-27.

1. **Pilot: encrypt between the two servers, with WireGuard,** which already runs there for people. Inside the platform server nothing changes. Only SSH of the server administrator stays outside the tunnel, so that a broken tunnel can be repaired.
2. **Cluster: encrypt between the nodes, with WireGuard in Cilium,** the network that kind has already. It is one setting for all services. What leaves the cluster, such as object storage at Hetzner or a database elsewhere, uses TLS and checks the certificate.
3. **Temporal: no authoriser. `api` loses its certificate and its way there instead.** Then only `orchestrator-worker`, which needs all rights in its namespace anyway, the job that makes the namespace, and the UI, which can only show, are left.

## Consequences

| Part | Work once | Upkeep |
| --- | --- | --- |
| 1. Pilot | A second WireGuard interface on both servers, its rules in the firewall, the forwarder's addresses, the proof and the rehearsal. The owner rolls it out with the runbook, in about the time of an update | One key on each server that does not expire. A broken tunnel stops all runs, so it needs an alert |
| 2. Cluster | A setting in Cilium for kind, a test that traffic between nodes is encrypted, and a line in the requirements for staging | None: Cilium makes and changes the keys |
| 3. Temporal | The hello path starts without `api`; one certificate, one connection and one Secret go | Less than today: one certificate fewer each year |

- **Not covered on the pilot:** somebody with root on the platform server reads everything. Encryption between the services there would not change that, because the keys would be on the same server.
- **Not covered in a cluster:** traffic between two pods on the same node is not encrypted ([Cilium](https://docs.cilium.io/en/stable/security/network/encryption-wireguard/)). Reading it takes root on that node. The network policies still decide who may connect.
- **The Temporal UI keeps a certificate with all rights.** It is set to show only, and people reach it only through the VPN.
- `docs/architecture/services.md`, `deployment.md` and the poster `security.svg` change with what is built.

## Alternatives considered

- **TLS for each service (Postgres, MinIO, Forgejo), with a CA of our own, everywhere.** It also covers traffic within a server or node, and shows that the other side is the right one. But it needs three more server certificates, and the CA in every client, also in Temporal, Dex, and in the sandboxes for git. All have to be renewed each year, on time, or tada stops. On the pilot it protects against nobody who does not have the keys already. **The right choice if a rule or a customer asks for encryption of every connection.**
- **A service mesh** (Istio, Linkerd). Certificates for all without work in the services. But it is another system in a cluster that does not exist yet, and it does not help the pilot.
- **Encrypt nothing, and accept the risk.** Free. It leaves the traffic of runs readable on Hetzner's network, against Hetzner's own advice.
- **Temporal's own authoriser with tokens.** It would let `api` start and signal, but not manage the namespace. The attack in T24, any signal to any run, needs exactly the right that `api` would keep. And tada would have to issue tokens for its services.
- **A Temporal server of our own, with rules for each certificate.** Exact, but we would build, scan and update a server that we now only adopt.

## Revisit trigger

The first cluster that is not kind; a database, object storage or Forgejo that moves off the platform server; a second team or customer on one installation; a rule that asks for encryption within a server; or `api` needing Temporal again.
