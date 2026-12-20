# Configuration per environment

What differs between compose, kind, staging and prod. Anything not listed is the same everywhere. Kind, staging and prod use the same Helm charts with a values file each, in [deploy/helm/](../deploy/helm/README.md); compose has its own file, [dev/compose/compose.yaml](../dev/compose/compose.yaml).

What a test in one environment proves about another is in [dev-parity.md](dev-parity.md).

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
| `image` (chart `tada`) | built by air from the source | built and pushed by `make kind-app` | to be decided | to be decided |
| `modelGateway.providerKeysSecret` | `TADA_PROVIDER_KEYS`, a directory; none by default | Secret `model-provider-keys`; none by default | the Secret, with keys of this environment | as staging |
| `modelGateway.runTokenKeysConfigMap` | `dev/.run-token/public.pem` | made from the same file by `make kind-app` | ConfigMap with the public key of `orchestrator-worker` | as staging |
| `runTokens.signingKeySecret` | `dev/.run-token/private.pem` | made from the same file by `make kind-app` | Secret with the private key of `orchestrator-worker`; [how to change it](runbooks/change-run-token-key.md) | as staging |
| `forgejo.runAdminTokenSecret` | `dev/.env.forgejo`, from the seed | made from the seed by `make kind-app` | Secret with the token of `tada-run-admin`, see below | as staging |
| `modelGateway.modes` | all four | all four | `live`, the default | `live`, the default |
| `modelGateway.fakeScriptsConfigMap` | `dev/fakes/model` | made from the same directory by `make kind-app` | not used | not used |
| `temporal.certificateSecretPrefix` (both charts) | `dev/.temporal-tls/`, made by `make dev-up` | made from the same files by `make kind-deps` | Secrets from `deploy/temporal-certs.sh`; [how to change them](runbooks/change-temporal-certificates.md) | as staging |
| `objectStorage.secretPrefix`, `minio.userSecretPrefix` | a user for each service, in `compose.yaml` | same users, in the values file | a Secret for each service, see below | as staging |
| `network.connections` | not enforced | the default | the default | the default |
| `network.outside` | not enforced | `model-gateway`, the default | also `orchestrator-worker`, for the object storage | as staging |
| `minio.enabled` | always runs | `true` | `false`: Hetzner Object Storage | `false`: Hetzner Object Storage |

Kind's local disk does not enforce the volume sizes.

## Differences that are not a key

- **Addresses.** In compose, services are published on `localhost`; see [dev-setup.md](dev-setup.md#run-the-local-stack). In a cluster they are reachable inside it only. Service names are the same in both.
- **New databases.** Compose creates databases only on an empty volume. In a cluster, every install creates what is missing.
- **Telemetry.** Only compose has it, as the `obs` profile.

## The administrator for the users of runs

`orchestrator-worker` makes a Forgejo user for each run ([ADR-0019](adr/0019-dex-for-people-and-own-credentials-for-each-run.md#runs)). It needs the token of an administrator, and never a password. Locally the seed makes it. Elsewhere, a person runs this in the container of Forgejo and puts the token in the Secret; nobody needs the password that the first command prints:

```bash
forgejo admin user create --admin --username tada-run-admin --email tada-run-admin@example.com --random-password --must-change-password=false
```

```bash
forgejo admin user generate-access-token --username tada-run-admin --token-name tada --scopes write:admin,write:repository --raw
```

## Credentials of each service

No two services share one, except for the role in Postgres (TASK-5).

| Service | Temporal | Object storage | Forgejo, staging |
| --- | --- | --- | --- |
| `api` | certificate `api` | – | – |
| `orchestrator-worker` | certificate `orchestrator-worker` | user `orchestrator-worker`: write to `artifacts` | token of `tada-bot` with `write:repository`, which cannot change rules or issues; token of `tada-run-admin`, see above |
| `model-gateway` | – | user `model-gateway`: write to and read from `recorded-activities`; only with the modes record and replay | – |

The rights in object storage are in [buckets.sh](../deploy/helm/tada-deps/charts/minio/files/buckets.sh). No service can list or delete. A service that needs more, or a new one, gets its line there. Hetzner Object Storage needs a key for each service and a bucket policy with the same rights. The administrator of MinIO (`minio-credentials`) is used by no service.

## To decide before staging

- The role `tada` is a superuser of Postgres in every environment, because the first migration creates the extension `vector`, which only a superuser may do. A hosted environment should create the extension separately and give tada an ordinary role.
- The chart `tada` has keys for the endpoint and credentials of the object storage (`objectStorage.*`). Their values, the region and the bucket names are to be decided; the last two are constants in the code.
- Who creates the Secrets `forgejo-bot` and `forgejo-run-admin`, and runs the migrations. In kind, `make kind-app` does both from the host.
