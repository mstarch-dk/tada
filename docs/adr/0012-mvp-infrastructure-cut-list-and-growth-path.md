# ADR-0012: MVP infrastructure cut list and growth path

- **Status:** Accepted
- **Date:** 2026-12-17
- **Changed:** 2026-12-28, TASK-34.2
- **Deciders:** Martin Starch

## Context

An earlier plan needed about 20 infrastructure components before the first real result. Each has to be operated, and the team is one person. The adversarial review rated this as a risk that could sink the project.

## Decision

**The MVP runs with the smallest infrastructure that is safe for the pilot. A component from the growth path is added only when its condition is met, and not in advance.**

| Need | MVP | Postponed | Add it when |
| --- | --- | --- | --- |
| Servers | Two Hetzner Cloud servers, set up with Terraform ([ADR-0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md)) | Kubernetes on several nodes (Talos) | More runs are needed at once than one sandbox server can hold, or the platform must survive the loss of a server |
| Deployment | Docker Compose ([ADR-0024](0024-run-the-platform-server-with-docker-compose.md)) | Helm on Kubernetes, then Argo CD | With Kubernetes. Argo CD when there is more than one cluster, or the cluster drifts from the repository |
| Network rules for sandboxes | Docker networks and firewalls | Cilium, used in kind from day one | Sandboxes move to Kubernetes |
| Postgres | One instance, with backups to object storage | CloudNativePG | Restoring from a backup takes longer than the pilot can wait |
| Login | Dex ([ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md)) | Keycloak | More than 10 people, a customer who brings their own login, or roles that must be managed outside tada |
| Secrets | SOPS with age | OpenBao | Secrets must be changed automatically, or more people need different access |
| Telemetry | Prometheus, Alertmanager, Loki, Alloy and Grafana. The local stack has the OpenTelemetry Collector | Tempo. The local profile `obs` already has it | A problem in a deployment cannot be found without traces |
| Image registry | None on the pilot: images are copied to the server | Forgejo's own, then Harbor | With Kubernetes. Harbor when scanning or signing is needed that Forgejo does not offer |
| Environments | Development and pilot | A separate staging cluster | Before the first production use |

**Security is not on the cut list.** The [minimum controls](../threat-model.md#before-the-first-run-on-a-real-repository) apply here as well.

## Consequences

- Less to operate, patch and secure, and the first real result comes earlier.
- **The pilot is not highly available.** When a server fails, runs stop until it is repaired from a backup. Temporal then continues them.
- Moving to the growth path costs work later. The Helm charts are tested in kind, to keep this small.

## Alternatives considered

- **The full set from the start.** It avoids a later move, but delays the first proof of value by about two months.
- **A small k3s cluster for the pilot:** compared in ADR-0005 for sandboxes and in ADR-0024 for the services. Operating a cluster is work that the pilot does not need.
- **One server for everything:** an escape from a sandbox would reach all credentials.

## Revisit trigger

- A condition in the last column of the table is met.
- The MVP is used for more than the pilot.
- A second person operates the platform.
