# deploy/pilot/

The two servers on which tada (Think, Architect, Develop, Assure) works on a real repository for the first time. The decisions are in [ADR-0005](../../docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) (two servers, gVisor, firewalls) and [ADR-0024](../../docs/adr/0024-run-the-platform-server-with-docker-compose.md) (Docker Compose). [deployment.md](../../docs/architecture/deployment.md) shows what reaches what.

**State, 2026-12-20: nothing is ordered.** All of it was rehearsed with two containers in place of the servers.

| You want to | Read |
| --- | --- |
| Order and set up the servers, with prices | [set-up-pilot.md](../../docs/runbooks/set-up-pilot.md) |
| Update them | [update-pilot.md](../../docs/runbooks/update-pilot.md) |
| Change a secret | [change-pilot-secrets.md](../../docs/runbooks/change-pilot-secrets.md) |
| Restore a backup | [restore-pilot.md](../../docs/runbooks/restore-pilot.md) |

## Files

| Path | What it does |
| --- | --- |
| `pilot` | The command of the operator. It works over SSH from your machine |
| `terraform/` | Servers, private network, Hetzner's Cloud Firewall. `terraform.sh` runs the pinned version in a container |
| `common/` | Packages, SSH, and metrics of both servers. `versions.env` has the versions that Debian does not update |
| `platform/` | Services, firewall, secrets, backup and restore, telemetry |
| `sandbox/` | gVisor, firewall, and `docker-proxy` |
| `proof.sh` | Tries to get out, from a sandbox and after an escape |
| `test/` | The rehearsal |

**What belongs to one installation is not here:** addresses, settings, encrypted secrets and the state of Terraform are in a private directory, `$PILOT_DIR`. This repository is public.

## Rules that hold it together

- **The platform connects to the sandbox server, never the other way round.** It fetches metrics and logs too.
- **The worker's SSH key opens one socket,** that of `docker-proxy`. The operator's key opens everything.
- **A new connection between two services** needs a network in `platform/compose.yaml` and a line in [services.md](../../docs/architecture/services.md#allowed-connections). `make test` compares them.
- **A published port** is on the address of the VPN or of the private network. Docker ignores the rules in `input`; those in `forward` count.
- **A new secret** needs a line in `new-secrets.sh`, one in `platform/secrets.sh`, and a row in the runbook.

## Tests

```bash
make pilot-test          # about 20 minutes; needs 4 GB of memory and the internet
QUICK=1 make pilot-test  # Terraform, alert rules and telemetry only: seconds
```

| Shown by the rehearsal | Open until the real servers |
| --- | --- |
| Set-up of empty servers, deployment, start after Docker restarts | Terraform creates what it plans; a reboot |
| From a sandbox under gVisor only three services answer. After an escape, with the server's firewall off, the platform server has three open ports | Hetzner's Cloud Firewall. A rule in the container plays its part, so closing the internet after an escape is **not** shown |
| No TCP port answers from outside; the VPN leads to the services | The same from the real internet |
| The metadata address is blocked for everybody but root | The real metadata address |
| Services reach only what is on the list | |
| Two secrets were changed, and the old password stopped working | Changing each of the others |
| Backup, and restore on an empty server | The time with real data and Hetzner's storage |
| A stopped service raises an alert; rules for disk, clock and backup have unit tests | A mail that arrives; a disk that really fills up |
| The login leads to GitHub | The login with GitHub |

## Open

- **The provider does not refuse real repositories yet** until the proof has passed, as ADR-0005 wants. `proof.sh` leaves its result in `/etc/tada/proof` on the sandbox server, and nothing reads it. Until then it is up to a person: a new repository has the data level `none`, with which no run reaches a model, so do not raise it before the proof has passed.
- **Traces go nowhere:** the pilot has no collector and no Tempo yet. Nothing else depends on them.
- **The role `tada` is still a superuser of Postgres,** because the first migration needs it. TASK-5 changes that; then `postgres-databases` in `platform/compose.yaml` must use its roles.
- **Snapshots of environments** are made on the sandbox server by `env-builder`, which needs the whole Docker. So the operator starts it, with `DOCKER_HOST=ssh://` to that server.
- **The clock of the sandbox server** is set only during maintenance, because nothing may go out otherwise. An alert comes when it is wrong by 30 seconds.
- **Whoever takes over the platform server can delete the backups,** because restic needs that right to clean up. Versioning of the bucket helps only as long as nobody deletes the versions too.
