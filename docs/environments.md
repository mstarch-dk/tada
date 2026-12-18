# Configuration per environment

What differs between compose, kind, staging and prod. Anything not listed is the same everywhere. Kind, staging and prod use the same Helm charts with a values file each, in [deploy/helm/](../deploy/helm/README.md); compose has its own file, [dev/compose/compose.yaml](../dev/compose/compose.yaml).

There is no staging or prod cluster yet. Their columns are **placeholders** that show which keys have to be decided.

| Helm key | Compose | kind | Staging | Prod |
| --- | --- | --- | --- | --- |
| `devSecrets` | passwords in `compose.yaml` and `init/postgres.sql` | same passwords, in the values file | unset; Secrets are created beforehand | as staging |
| `postgres.databases` | includes `github_standin` | includes `github_standin` | without it | as staging |
| `postgres.persistence.size` | Docker volume, no limit | 2Gi | 50Gi | 50Gi |
| `postgres.persistence.storageClassName` | not applicable | cluster default (local disk) | `hcloud-volumes` | `hcloud-volumes` |
| `forgejo.rootUrl` | `http://localhost:3000/` | `http://forgejo:3000/`, the default | `https://git.staging.tada.example/` | `https://git.tada.example/` |
| `forgejo.ssh.domain`, `.port` | `localhost`, 2222 | `forgejo`, 2222, the default | public host, 22 | public host, 22 |
| `forgejo.persistence.*` | Docker volume | as for Postgres | as for Postgres | as for Postgres |
| `github-standin.enabled` | always runs, port 3001 | `true`, port 3000 of its own Service | `false`: GitHub | `false`: GitHub |
| `minio.enabled` | always runs | `true` | `false`: Hetzner Object Storage | `false`: Hetzner Object Storage |

Kind's local disk does not enforce the volume sizes.

## Differences that are not a key

- **Addresses.** In compose, services are published on `localhost`; see [dev-setup.md](dev-setup.md#run-the-local-stack). In a cluster they are reachable inside it only. Service names are the same in both.
- **New databases.** Compose creates databases only on an empty volume. In a cluster, every install creates what is missing.
- **Telemetry.** Only compose has it, as the `obs` profile.

## To decide before staging

- The role `tada` is a superuser of Postgres in every environment, because the first migration creates the extension `vector`, which only a superuser may do. A hosted environment should create the extension separately and give tada an ordinary role.
- Endpoint, buckets and credentials of the object storage get their keys when the first service that uses them has a chart.
