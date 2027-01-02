# Configuration per environment

What differs between compose, kind, staging and prod. Anything not listed is the same everywhere. Kind, staging and prod use the same Helm charts with a values file each, in [deploy/helm/](../deploy/helm/README.md); compose has its own file, [dev/compose/compose.yaml](../dev/compose/compose.yaml). **The two servers of the pilot** use neither: their settings are in [deploy/pilot/](../deploy/pilot/README.md), and their secrets in a [SOPS file](runbooks/change-pilot-secrets.md).

What a test in one environment proves about another is in [dev-parity.md](dev-parity.md).

There is no staging or prod cluster yet. Their columns are **placeholders** that show which keys have to be decided.

| Helm key | Compose | kind | Staging | Prod |
| --- | --- | --- | --- | --- |
| `devSecrets` | passwords in `compose.yaml` and `init/postgres.sql` | same passwords, in the values file | unset; Secrets are created beforehand | as staging |
| `postgres-credentials` (Secret) | passwords in `compose.yaml` | same passwords, in the values file | a key for each role, see [below](#roles-in-postgres) | as staging |
| `postgres.databases` | includes `github_standin` | includes `github_standin` | without it | as staging |
| `postgres.persistence.size` | Docker volume, no limit | 2Gi | 50Gi | 50Gi |
| `postgres.persistence.storageClassName` | not applicable | cluster default (local disk) | `hcloud-volumes` | `hcloud-volumes` |
| `forgejo.rootUrl` | `http://localhost:3000/` | `http://forgejo:3000/`, the default | `https://git.staging.tada.example/` | `https://git.tada.example/` |
| `forgejo.ssh.domain`, `.port` | `localhost`, 2222 | `forgejo`, 2222, the default | public host, 22 | public host, 22 |
| `forgejo.persistence.*` | Docker volume | as for Postgres | as for Postgres | as for Postgres |
| `github-standin.enabled` | always runs, port 3001 | `true`, port 3000 of its own Service | `false`: GitHub | `false`: GitHub |
| `image` (chart `tada`) | built by air from the source, with the development login | built and pushed by `make kind-app`, with the development login | to be decided; must pass `make release-check` | as staging |
| `environment` | `dev` | `dev` | `staging` | `prod` |
| `login.auth` | `dev`; `TADA_AUTH=oidc` uses the Dex of the profile `auth` | `dev` | `oidc` | `oidc` |
| `login.issuer`, `.url` | `http://localhost:5556/dex`, `http://dex:5556/dex` | not used | address of Dex for browsers; `http://dex:5556/dex`, the default | as staging |
| `login.clientSecret` | in `compose.yaml` | not used | Secret `dex-client`, which Dex knows too | as staging |
| `web.url` | `http://localhost:8080` | `http://localhost:8080` | address of `api` for browsers, with `https`; Dex must allow `<url>/auth/callback`. An assistant gives it to its person. Empty: no pages | as staging |
| `login.firstAdmin` | `local:admin` | not used | `github:<id>`; `https://api.github.com/users/<name>` shows the id | as staging |
| `modelGateway.providerKeysSecret` | `TADA_PROVIDER_KEYS`, a directory; none by default | Secret `model-provider-keys`; none by default | the Secret, with keys of this environment | as staging |
| `modelGateway.runTokenKeysConfigMap` | `dev/.run-token/public.pem` | made from the same file by `make kind-app` | ConfigMap with the public key of `orchestrator-worker` | as staging |
| `runTokens.signingKeySecret` | `dev/.run-token/private.pem` | made from the same file by `make kind-app` | Secret with the private key of `orchestrator-worker`; [how to change it](runbooks/change-run-token-key.md) | as staging |
| `forgejo.runAdminTokenSecret` | `dev/.env.forgejo`, from the seed | made from the seed by `make kind-app` | Secret with the token of `tada-run-admin`, see below | as staging |
| `mcpGateway.enabled` | always runs | `true` | `false`: agents work without tools until [it is set up](../internal/backlogtools/README.md#a-new-environment) | as staging |
| `mcpGateway.targets` | `backlog-tools`, and `mcp-fixture` for tests | the same | `backlog-tools`, the default | as staging |
| `mcpGateway.maxArgumentBytes` | `TADA_MAX_ARGUMENT_BYTES` | default | empty: the arguments of one call of a tool can have [256 KiB](../internal/mcpgateway/README.md#how-long-the-arguments-may-be) | as staging |
| `mcpGateway.keysSecret` | `dev/.mcp-keys/` | made from the same files by `make kind-app` | Secret with `hook.key`, which only agentgateway and `mcp-gateway` have, and a key for each MCP server, such as `backlog.key` | as staging |
| `modelGateway.modes` | all four | all four | `live`, the default | `live`, the default |
| `modelGateway.fakeScriptsConfigMap` | `dev/fakes/model` | made from the same directory by `make kind-app` | not used | not used |
| `temporal.certificateSecretPrefix` (both charts) | `dev/.temporal-tls/`, made by `make dev-up` | made from the same files by `make kind-deps` | Secrets from `deploy/temporal-certs.sh`; [how to change them](runbooks/change-temporal-certificates.md) | as staging |
| `objectStorage.secretPrefix`, `minio.userSecretPrefix` | a user for each service, in `compose.yaml` | same users, in the values file | a Secret for each service, see below | as staging |
| `network.connections` | not enforced | the default | also `api` to `dex` | as staging |
| `network.outside` | not enforced | `model-gateway`, the default | also `orchestrator-worker` and `audit-copier`, for the object storage, and `dex`, for GitHub | as staging |
| `minio.enabled` | always runs | `true` | `false`: Hetzner Object Storage | `false`: Hetzner Object Storage |
| `orchestratorWorker.sandboxes.snapshots` | not used: snapshots in Docker, from `make dev-snapshot` | `http://tada-snapshots:5000`, as nodes `localhost:5002/tada-environment` | placeholder: no registry yet | as staging |
| `envBuilder.*` | not used | on, every 5 minutes, for `go-stockroom`; toolchains in the registry of `make kind-up`; the fixtures from `github-standin` | off: no registry yet | as staging |
| `snapshot-reader` (Secret, in two namespaces) | not used | made by `make kind-app` from the front of the registry | the login of a robot account that may only pull snapshots, see [below](#the-login-for-reading-snapshots) | as staging |
| `snapshot-writer` (Secret) | not used | made by `make kind-app` from the front of the registry | the login of a robot account that may push to the snapshots and nothing else | as staging |

Kind's local disk does not enforce the volume sizes.

## Differences that are not a key

- **Addresses.** In compose, services are published on `localhost`; see [dev-setup.md](dev-setup.md#run-the-local-stack). In a cluster they are reachable inside it only. Service names are the same in both.
- **New databases.** Compose creates databases only on an empty volume. In a cluster, every install creates what is missing. The roles of tada are set again at every start of compose and, in a cluster, by a job that runs when its script or settings changed.
- **Telemetry.** Only compose has it, as the `obs` profile.

## The administrator for the users of runs

`orchestrator-worker` makes a Forgejo user for each run ([ADR-0019](adr/0019-dex-for-people-and-own-credentials-for-each-run.md#runs)). It needs the token of an administrator, and never a password. Locally the seed makes it. Elsewhere, a person runs this in the container of Forgejo and puts the token in the Secret; nobody needs the password that the first command prints:

```bash
forgejo admin user create --admin --username tada-run-admin --email tada-run-admin@example.com --random-password --must-change-password=false
```

```bash
forgejo admin user generate-access-token --username tada-run-admin --token-name tada --scopes write:admin,write:repository,write:issue --raw
```

## Roles in Postgres

Each service has a role of its own in the database `tada`, with only the rights that it needs. Temporal and each Forgejo have their own role and database, which no role below but the last can connect to.

| Role | Who uses it | What it may do, and what not |
| --- | --- | --- |
| `tada_api` | `api` | Logins, roles, the backlog, starting and stopping runs, approvals, the approval of tools. It cannot add the result of a gate, a promotion or the cost of a call |
| `tada_orchestrator_worker` | `orchestrator-worker` | Runs, their steps, gates and evidence, the versions of the definitions, and the clean-up. It cannot approve, see sessions, give a role or approve a tool |
| `tada_integrations` | `integrations` | Promotions, the prepared row, and what became of a change. It reads approvals and results of gates, and cannot add either. It sees no transcripts |
| `tada_backlog_tools` | `backlog-tools` | What an agent may do in the backlog. It sees no sessions, transcripts or events |
| `tada_mcp_gateway` | `mcp-gateway` | Tools and their calls. It cannot approve a tool, and reads nothing about people |
| `tada_model_gateway` | `model-gateway` | Calls to models, for runs and for planning, their cost and their recordings. It reads nothing about people, and cannot change a run |
| `tada_audit` | `audit-copier` | Read `events` |
| `tada_migrator` | `make migrate-up`, and who installs | Owns the database `tada` and its tables, so everything in there. Not a superuser. `tada eval` connects as it on a development machine, because no service may read the tables `eval_*` (ADR-0031) |
| `tada_service` | Nobody, except the tests of a local stack | All services shared it before 2026-12-27. It has no rights of its own and cannot log in. A local stack gives it a password and the rights of all services together, for tests that play several of them |
| `tada` | The script below, and the local tests. **No service** | The administrator of the server, a superuser |

**No service can change or delete** what is in `events`, `approvals`, `gate_results`, `run_manifests`, `artifacts`, `step_inputs` and [the other append-only tables](../dev/schema/rights_test.go), or read `eval_*`. The exact rights are in [a migration](../db/migrations/00053_a_role_for_each_service.sql), and `make migrations-test` shows that each service has all that its queries need, and nothing else.

[roles.sh](../deploy/helm/tada-deps/charts/postgres/files/roles.sh) makes all but the last one, and the extension `vector`, which only a superuser may create. A role without a password exists, but cannot log in: that is how the role of a service stays closed where the service is not installed. A new table gives [no right by itself](../db/migrations/README.md#rights).

| Environment | What runs the script | What migrates |
| --- | --- | --- |
| Compose | The container of Postgres, at every start | `make dev-app-up`, or `make migrate-up` |
| kind | The job `postgres-databases`, with `make kind-deps` | `make kind-app`, from the host |
| The pilot's servers | The job `postgres-databases` in [deploy/pilot](../deploy/pilot/README.md), at every deployment. The administrator is `postgres` there, and there is no role `tada` | The job `migrations`, as `tada_migrator` |
| Staging and prod | The same job as in kind, with the passwords from `postgres-credentials` | To be decided; as `tada_migrator` |
| A Postgres outside the chart | A person, once, as a superuser: `PGHOST=… PGUSER=… PGDATABASE=tada TADA_MIGRATOR_PASSWORD=… TADA_AUDIT_PASSWORD=… TADA_API_PASSWORD=… TADA_ORCHESTRATOR_WORKER_PASSWORD=… TADA_MODEL_GATEWAY_PASSWORD=… TADA_INTEGRATIONS_PASSWORD=… bash roles.sh`, and with tools for agents also `TADA_MCP_GATEWAY_PASSWORD` and `TADA_BACKLOG_TOOLS_PASSWORD` | As staging |

**A database from before these roles needs no reset.** Run `make dev-up` (compose) or `make kind-app` (kind) once: the script gives the existing tables to `tada_migrator` and keeps their rows. Running it again changes nothing.

**A database from before each service had its own role** needs the new roles, then the migration, then the new services, in one update: the migration takes the rights of `tada_service` away, so a service of the older version stops working. `make dev-app-up` and `make kind-app` do that in this order, and so does [an update of the pilot](runbooks/update-pilot.md#roles-and-the-tunnel-for-the-first-time). `goose down-to 51` gives `tada_service` its rights back, and `roles.sh` of the older version its login.

How far the append-only rule can be trusted is in [check-audit-log.md](runbooks/check-audit-log.md#how-strong-this-is).

## Credentials of each service

No two services share one, except for the token of `tada-bot`.

| Service | Postgres | Temporal | Object storage | Forgejo, staging |
| --- | --- | --- | --- | --- |
| `api` | `tada_api` | – | user `api`: only read what an approver sees, in `artifacts/changes/` | – |
| `orchestrator-worker` | `tada_orchestrator_worker` | certificate `orchestrator-worker` | user `orchestrator-worker`: read and write `artifacts`, write the events of agents to `recorded-activities`, and list and delete in both | token of `tada-bot` with `write:repository`, which cannot change rules or issues; token of `tada-run-admin`, see above |
| `model-gateway` | `tada_model_gateway` | – | user `model-gateway`: write to and read from `recorded-activities`; only with the modes record and replay | – |
| `mcp-gateway` | `tada_mcp_gateway` | – | – | – |
| `backlog-tools` | `tada_backlog_tools` | – | – | – |
| agentgateway | – | – | – | – |
| `audit-copier` | `tada_audit` | – | user `audit-copier`: write to and read from `audit-log`, and list it | – |
| `integrations` | `tada_integrations` | – | – | the same token of `tada-bot` as `orchestrator-worker` |
| `env-builder` | – | – | – | – |

**For tools,** agentgateway and `mcp-gateway` share the key of the hook, and both have the key of each MCP server: one to pass calls on, the other to read definitions. An MCP server has only its own. agentgateway reads its configuration from the ConfigMap `agentgateway`. After a new version of tada, make it again from `deploy/agentgateway/config.yaml`: it decides what of a tool server reaches an agent.

**The registry of snapshots** answers nobody without a login. Only `env-builder` may write, with the Secret `snapshot-writer`; only its pod mounts it. `orchestrator-worker` and the nodes only read, with [another login](#the-login-for-reading-snapshots). No sandbox sees either. In kind, `env-builder` also gets the token of `tada-bot` on the stand-in, to clone the fixtures, which are private there; git sends it only to that address. `make kind-policies` shows that nobody else may write, and that nobody reads without a login.

**GitHub:** only `integrations` has a credential for it: the key of tada's GitHub App ([ADR-0025](adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md), [how to make one](runbooks/github-app.md)). Locally, it has the token of `tada-bot` on the stand-in, and refuses such a token for github.com. For [several product hosts](admin/repositories.md#several-product-hosts), a file says where the credential of each is. Without a credential it does not start, so the Helm chart leaves it out until `integrations.enabled` is set. On the pilot, the key is in the SOPS file, and only the container of `integrations` mounts it.

The rights in object storage are in [buckets.sh](../deploy/helm/tada-deps/charts/minio/files/buckets.sh). Only `orchestrator-worker` can delete, because it removes [expired data](adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md), and nobody can in `audit-log`. The buckets `artifacts` and `recorded-activities` must have no versioning, or deleted data is still there. A service that needs more, or a new one, gets its line there. Hetzner Object Storage needs a key for each service and a bucket policy with the same rights. The administrator of MinIO (`minio-credentials`) is used by no service.

**The bucket `audit-log` needs object lock,** which can only be switched on when a bucket is made, and a default retention. `audit-copier` refuses a bucket without them. MinIO gets the mode `governance` with 30 days, so that a local administrator can still clean up. The pilot sets `compliance` with 365 days in `AUDIT_LOG_RETENTION`, and any other hosted environment needs the same ([ADR-0027](adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)). Nobody can undo or shorten that, so a wrong or personal entry cannot be removed either.

## The login for reading snapshots

A snapshot has the dependencies of a repository in it, so its registry must refuse everybody without a login. The Secret `snapshot-reader` (`orchestratorWorker.sandboxes.snapshots.loginSecret`) has an account that may **only pull** snapshots. It has the type `kubernetes.io/dockerconfigjson` and is in two namespaces, because a pod can only use a Secret of its own:

| Namespace | Who reads it | For |
| --- | --- | --- |
| That of tada | `orchestrator-worker`, from a mounted file | Finding the snapshot of a repository |
| That of the sandboxes | The kubelet of the node, and nothing in the pod | Pulling the image of a sandbox |

The entry must have the host of `snapshots.repository`, without `https://`:

```json
{"auths": {"registry.example": {"username": "snapshot-reader", "password": "..."}}}
```

Put it in a file that only you can read, and run this for both namespaces. The namespace of the sandboxes exists once `tada-sandboxes` is installed:

```bash
kubectl --namespace <namespace> create secret generic snapshot-reader --type kubernetes.io/dockerconfigjson --from-file=.dockerconfigjson=<file> --dry-run=client --output yaml | kubectl apply -f -
```

- **To change it,** make a second account or password, run the command again for both namespaces, wait two minutes, and only then end the old one. Nothing needs a new image or a restart: the worker reads the file for every request, and the kubelet the Secret for every pull.
- **The registry must accept a user and a password with every request** (HTTP basic authentication). One that only accepts tokens from a token service does not work for the worker yet.
- **Use `https://`** outside kind, or the login goes over the network as it is.
- **A login that is missing, wrong or expired** gives an error that says so, from the worker (`the login "..." is wrong or has expired`) and from a node (`the registry refuses the login: the Secret ...`). tada tries a step again for a while, so a run goes on if the login is repaired in that time. "No snapshot" only comes from a registry that accepted the login.

`TestSnapshotLogin` in `make kind-e2e` shows the errors, a changed login for the nodes, and that a sandbox finds no login. `TestRegistryLogin` shows a changed file for the worker.

## To decide before staging

- **The registry for snapshots and toolchains.** Until there is one, `values-staging.yaml` and `values-prod.yaml` have placeholder addresses and `envBuilder` is off. It needs a robot account that may push only to the snapshots, [one that may only pull them](#the-login-for-reading-snapshots), deleting for withdrawals, and a rule for how long old snapshots stay ([ADR-0022](adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md)). Who pushes the toolchains and the agent with each release is to be decided too; in kind, `make kind-app` does.

- **The network must encrypt between the nodes** ([ADR-0049](adr/0049-encrypt-between-servers-and-only-the-orchestrator-uses-temporal.md)): with Cilium, `encryption.enabled: true` and `encryption.type: wireguard`, as in [cilium-values.yaml](../dev/kind/cilium-values.yaml). The firewall between the nodes must let UDP 51871 pass. What leaves the cluster, such as object storage or a database elsewhere, needs TLS with a check of the certificate.
- How Dex is deployed: there is no chart for it yet. It needs a configuration as in [dev/auth/github.yaml](../dev/auth/github.yaml), with an OAuth app at GitHub of its own, its own address, and Postgres for its state.
- The chart `tada` has keys for the endpoint and credentials of the object storage (`objectStorage.*`). Their values, the region and the bucket names are to be decided; the last two are constants in the code.
- Who creates the Secrets `forgejo-bot` and `forgejo-run-admin`, and runs the migrations with the role `tada_migrator`. In kind, `make kind-app` does both from the host.
