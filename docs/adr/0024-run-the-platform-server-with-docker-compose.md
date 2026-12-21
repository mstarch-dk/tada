# ADR-0024: Run the platform server with Docker Compose

- **Status:** Accepted
- **Date:** 2026-12-20
- **Deciders:** The owner of tada

## Context

[ADR-0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) gives the pilot two servers: one for the services and all credentials of tada (Think, Architect, Develop, Assure), one for sandboxes. It leaves open how the platform server runs the services. TASK-12.15 needs the answer.

What the answer must do:

- Run about 20 containers on one server with 8 GB, for one operator.
- Keep what is already decided: digests for all images ([ADR-0020](0020-pin-images-by-digest-and-sign-them-when-a-cluster-can-check-it.md)), own credentials for each service, and [only the connections on the list](../architecture/services.md#allowed-connections).
- Be restorable on an empty server by one person with a written procedure.

Two facts limit the choice. The sandbox server uses Docker in any case. And [ADR-0012](0012-mvp-infrastructure-cut-list-and-growth-path.md) named "Helm and Make" for the deployment, when it was not known yet that sandboxes would run outside Kubernetes.

## Decision

**The platform server runs the services with Docker Compose, from a file of its own: [deploy/pilot/platform/compose.yaml](../../deploy/pilot/platform/compose.yaml). It is not the file of the local stack, which is open on purpose.**

| Question | Answer |
| --- | --- |
| **Connections between services** | One Docker network for each connection on the list. Networks are internal, except where a port is published or a service needs the internet. A unit test compares the file with the list |
| **Firewall** | Rules in `nftables` on each server, beside those of Docker. They decide which service reaches the internet, and what the sandbox server and people reach |
| **Secrets** | One file, encrypted with SOPS for two keys: the operator's and the server's. The server decrypts it into memory |
| **tada's own images** | Built on the operator's machine from a commit, checked with `make release-check`, and copied over SSH. The server starts them by digest only, and refuses anything else |
| **Access of people** | WireGuard on the platform server. Its UDP port is the only one that is open to the internet, and it does not answer strangers |
| **Object storage** | MinIO on the platform server, included in the backup. Bucket names are constants in the code, and at Hetzner a name is unique among all customers |
| **Set-up of the servers** | Shell scripts that can be repeated, started over SSH by `deploy/pilot/pilot` |

## Consequences

- **The Helm charts are not tested by the pilot.** Kind keeps testing them. So the pilot proves the services, and not the installation in a later cluster.
- **A third description of the services,** beside the charts and the local compose file. A new setting of a service must be added in three places. `make pilot-test` finds what does not start.
- **An update stops a service for some seconds.** There is no rolling update. Workflows wait in Temporal.
- **No network policies.** Networks and `nftables` do that job. They know services, but no host names, just like the policies in kind.
- **The server can read its own secrets** after a restart, without a person. So SOPS protects the copy in git and on the operator's machine, and not a server that was taken over.
- When this ADR is accepted, the row "Deployment" of ADR-0012 gets a note.
- Diagram: [deployment.md](../architecture/deployment.md).

## Alternatives considered

The work is an estimate for this project in working days, not measured. Compose includes what this task built.

| | **Compose** (chosen) | k3s with our charts | systemd with Podman |
| --- | --- | --- | --- |
| **Work before the pilot** | 2 to 3 days | 4 to 6 days | 4 to 5 days |
| **Of that, new** | The file, networks, secrets, scripts | Charts for Dex, package mirror and telemetry; storage; secrets; Cilium or other policies on a real server; firewall beside it | A unit for each of 20 containers, networks, secrets. Nothing of it is used elsewhere |
| **Work each month** | Update Docker and images | The same, and k3s, Cilium and certificates of the cluster | As Compose |
| **Memory besides the services** | About 0.1 GB | About 1 to 1.5 GB, of 8 | Less than Compose |
| **Tests the charts** | No | **Yes** | No |
| **Policies as in kind** | No, networks instead | **Yes** | No, networks instead |
| **Restore on an empty server** | Set up, copy volumes, start | Cluster first, then volumes and Secrets | As Compose |

- **k3s with our charts:** the strongest alternative, and where production goes. It would test the charts, and keep one description fewer. But the pilot would depend on a cluster that one person has never operated, for a phase whose goal is the first pull request. Sandboxes would still use Docker on the other server.
- **systemd with Podman:** fewer moving parts than Docker, but another container engine than everywhere else in tada.
- **Programs without containers:** most adopted services publish images, not packages. Digests, SBOMs and scans would need a second way.
- **Dokku, Coolify or similar:** adds a web interface with root rights to the server that holds all credentials.

For single parts:

- **Tailscale instead of WireGuard:** no open port at all, and easier devices. But a company outside decides who is in the network of all credentials.
- **Hetzner Object Storage instead of MinIO:** one service fewer. It needs configurable bucket names and regions in the code. It can be done later; the backup goes there already.
- **Ansible instead of shell scripts:** better with many servers. For two it adds a tool to pin and to learn.

## Revisit trigger

- A condition of ADR-0012 for Kubernetes is met, such as more runs at once than one sandbox server can hold.
- The same setting was forgotten in one of the three descriptions more than twice.
- A second person operates the platform, or it must be updated without a pause.
- The platform server needs more than 16 GB.
