# ADR-0012: MVP infrastructure cut list and growth path

- **Status:** Accepted
- **Date:** 2026-12-18 (recorded; decided on 2026-12-17)
- **Deciders:** Martin Starch

## Context

Plan v2 needed about 20 infrastructure components before the first real result, in about week 12. Each has to be operated, and the team is very small. The adversarial review rated this as a risk that could sink the project.

Plan v3: [section 14, Infrastructure: MVP cut list and growth path](../../plans/01-platform-plan-v3.md#14-infrastructure-mvp-cut-list-and-growth-path). The owner had the review worked into plan v3 on 2026-12-17.

**Parts have changed since.** [ADR-0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) gives the pilot two servers instead of one, and requires gVisor and default-deny egress from the first real run. The table shows the state after that.

## Decision

**The MVP runs with the smallest infrastructure that is safe for the pilot. A component from the growth path is added only when its condition is met, and not in advance.**

| Need | MVP | Postponed | Add it when |
| --- | --- | --- | --- |
| Servers | Two Hetzner Cloud servers, set up with Terraform | Kubernetes on several nodes (Talos) | More runs are needed at once than one sandbox server can hold, or the platform must survive the loss of a server |
| Network rules for sandboxes | Docker networks and firewalls (ADR-0005) | Cilium, used in kind from day one | Sandboxes move to Kubernetes |
| Postgres | One instance, with backups to object storage | CloudNativePG | Restoring from a backup takes longer than the pilot can wait |
| Login | Dex or Forgejo (TASK-1.24) | Keycloak | TASK-1.24 sets the condition |
| Secrets | SOPS with age | OpenBao | Secrets must be changed automatically, or more people need different access |
| Telemetry | OpenTelemetry Collector, Prometheus, Loki, Grafana | Tempo. The local `obs` profile already has it | A problem in a deployment cannot be found without traces |
| Image registry | Forgejo's own | Harbor | Scanning or signing is needed that Forgejo does not offer |
| Deployment | Helm and Make | Argo CD | There is more than one cluster, or the cluster drifts from the repository |
| Environments | Development and pilot | A separate staging cluster | Before the first production use |

*Note 2026-12-19, TASK-1.24: the login is Dex. Keycloak is added with more than 10 people, a customer who brings their own login, or roles that must be managed outside tada ([ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md)).*

The conditions in the last column were written with this ADR; the plan says only "when a concrete need appears". How the platform server runs tada's services is still open (ADR-0005).

## Consequences

- The first real pull request is planned for week 4 to 5 instead of week 12.
- Less to operate, patch and secure.
- **The pilot is not highly available.** When a server fails, runs stop until it is repaired from a backup. Temporal then continues them.
- Moving to the growth path costs work later. The same Helm charts are tested in kind from the start, to keep this small.
- Security is not on the cut list. The [minimum controls](../threat-model.md#before-the-first-run-on-a-real-repository) apply on two servers as well.

## Alternatives considered

- **The full set from the start** (plans v1 and v2): Talos, Cilium, Argo CD, CloudNativePG, Keycloak and the rest. It avoids a later move, but delays the first proof of value by about two months.
- **A small k3s cluster for the pilot:** allowed by the plan, and compared in ADR-0005. Not chosen for sandboxes, because operating a cluster is work that the pilot does not need.
- **One server for everything:** the plan's first choice. Replaced in ADR-0005, because an escape from a sandbox would reach all credentials.

## Revisit trigger

- A condition in the last column of the table is met. This needs no new ADR if the component is the one named there; otherwise write one.
- The end of phase 3, before the MVP is used for more than the pilot.
- A second person operates the platform.
