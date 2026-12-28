# ADR-0049: Encrypt between servers, and let only the orchestrator use Temporal

- **Status:** Accepted
- **Date:** 2026-12-27
- **Changed:** 2026-12-28, TASK-34.2
- **Not built:** the tunnel is built, and the owner has not rolled it out on the pilot yet (42 [Database roles and encryption])
- **Deciders:** Martin Starch

## Context

Two gaps in the protection of internal services ([T24](../threat-model.md#t24-misuse-of-internal-services)) needed a decision:

- **Connections to Postgres, MinIO, Forgejo and the gateways are plain.** Who can read the network reads passwords and code. On the platform server, that is only root, who has every password anyway. Between the two servers of the pilot, or two nodes of a cluster, it is also the hoster, and whoever gets into that network. Hetzner says that its private network is isolated, "but not automatically encrypted" ([FAQ](https://docs.hetzner.com/cloud/networks/faq/)).
- **Every certificate for Temporal gives all rights there.** Its own authoriser needs signed tokens that somebody issues and renews, and has no rule for one kind of signal ([Temporal](https://docs.temporal.io/self-hosted-guide/security)). `api` needed Temporal only for a test of the environment, because runs, pauses and approvals go through Postgres.

## Decision

1. **Pilot: WireGuard between the two servers,** which already runs there for people. Inside the platform server nothing changes: only connections to Temporal are encrypted there. Only SSH of the server administrator stays outside the tunnel, so that a broken tunnel can be repaired.
2. **Cluster: WireGuard between the nodes, in Cilium.** It is one setting for all services. What leaves the cluster uses TLS and checks the certificate.
3. **Temporal: no authoriser, and as few certificates as possible.** Only `orchestrator-worker`, which needs all rights anyway, the job that makes the namespace, and the UI, which can only show, have one. `api` has no certificate and no way there.

[services.md](../architecture/services.md) shows each connection, [environments.md](../environments.md) the settings.

## Consequences

- **A broken tunnel stops all runs,** so it needs an alert. Its keys do not expire.
- **Not covered on the pilot:** somebody with root on the platform server reads everything. Encryption between the services there would not change that, because the keys would be on the same server.
- **Not covered in a cluster:** traffic between two pods on the same node ([Cilium](https://docs.cilium.io/en/stable/security/network/encryption-wireguard/)). Reading it takes root on that node.
- **The Temporal UI keeps a certificate with all rights.** People reach it only through the VPN.

## Alternatives considered

- **TLS for each service, with a CA of our own.** It also covers traffic within a server, and shows that the other side is the right one. But all certificates have to be renewed on time, or tada stops, and on the pilot it protects against nobody who does not have the keys already. **The right choice if a rule or a customer asks for encryption of every connection.**
- **A service mesh** (Istio, Linkerd). Another system in a cluster that does not exist yet, and it does not help the pilot.
- **Encrypt nothing, and accept the risk.** It leaves the traffic of runs readable on Hetzner's network.
- **Temporal's own authoriser with tokens.** The attack in T24, any signal to any run, needs exactly the right that `api` would keep.
- **A Temporal server of our own, with rules for each certificate.** Exact, but we would build, scan and update a server that we now only adopt.

## Revisit trigger

The first cluster that is not kind; a database, object storage or Forgejo that moves off the platform server; a second team or customer on one installation; a rule that asks for encryption within a server; or `api` needing Temporal again.
