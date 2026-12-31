# deploy/helm/

```text
values-kind.yaml       one values file per environment, for all charts
values-staging.yaml    placeholder
values-prod.yaml       placeholder
lint.sh                behind `make helm-lint`
tada-deps/             the backing services, installed as one release
  values.yaml          what is enabled, the names of databases, and who may connect to whom
  templates/           network policies, and Secrets for local development
  charts/
    postgres/          Postgres with pgvector, and a Job that creates databases and roles
    temporal/          server, schema, default namespace, UI
    forgejo/           used twice: forgejo (staging layer) and github-standin
    minio/             MinIO and tada's buckets
tada/                  tada's own services: api, model-gateway, orchestrator-worker, integrations, audit-copier and package-mirror,
                       mcp-gateway with agentgateway and backlog-tools,
                       and the CronJob env-builder
tada-sandboxes/        the namespace of the sandboxes, and what keeps them in
```

```bash
make helm-lint        # lint every chart, with the values of every environment
make kind-deps        # install tada-deps in the kind cluster
make kind-deps-check  # use every service from a pod in the cluster
make kind-policies    # check what a sandbox and each service can reach
make kind-app         # install tada and tada-sandboxes, after seeding and migrating
```

[docs/environments.md](../../docs/environments.md) lists what differs between environments.

## Rules

- **One release per namespace.** Resources have the name of their chart, not of the release, so that addresses equal those in compose: `postgres:5432`, `temporal:7233`, `forgejo:3000`, `github-standin:3000`, `minio:9000`.
- **Values files are per environment, not per chart.** All three charts get the same files. Helm ignores keys that a chart does not know.
- **Defaults belong in the `values.yaml` of a chart.** An environment file only has what differs.
- **Charts refer to Secrets by name and never contain them.** Only `values-kind.yaml` has `devSecrets`, with the same public credentials as compose. Staging and prod create the Secrets before the install.
- **Nothing connects unless it is listed.** `network` in `tada-deps/values.yaml` has the connections of both charts, and everything else is denied. A new service or connection needs a line there and in [services.md](../../docs/architecture/services.md#allowed-connections). What has to do with sandboxes is in `tada-sandboxes` instead.
- **Each service has its own Secrets,** named after it: `object-storage-<service>` and `temporal-certificate-<service>`.
- **Images are written as `name:tag@sha256:digest`, and equal those in compose.** `make test` and `make helm-lint` fail when they are not. tada's own images are set at install time, and the chart refuses one without a digest: `image`, and `orchestratorWorker.image`, which is the stage `worker` of `deploy/Dockerfile` and has git. See [docs/supply-chain.md](../../docs/supply-chain.md).
- **A service that runs git starts with `tini`,** which is in the stage `worker`. git leaves a finished process behind each time it fails, and only the first process of the container can remove it. In compose, `init: true` does the same. `make helm-lint` checks `integrations` and `orchestrator-worker`; add a new service there. `env-builder` needs none, because its processes end with its job.
- **Scripts in `files/` are shared with compose,** which mounts them from here.

## Sandboxes

Install `tada-sandboxes` in the namespace of tada, before `tada`. It makes another namespace, by default `tada-sandboxes`, and needs somebody who may create namespaces, runtime classes and admission policies. `orchestrator-worker` gets no such right. The nodes for sandboxes need the label and the taint `tada/pool=sandbox`, and a containerd runtime with the name in `handler`. Deleting the release deletes the namespace with every sandbox in it.

**The nodes need a login to pull snapshots.** After the first install of `tada-sandboxes`, put the Secret `snapshot-reader` in its namespace and in that of tada ([environments.md](../../docs/environments.md#the-login-for-reading-snapshots)); without it `orchestrator-worker` does not start.

**`env-builder` needs a second release** for the namespace of its builds, which opens only the package mirror, as `make kind-app` installs it:

```bash
helm upgrade --install tada-builds deploy/helm/tada-sandboxes --values <values> --set namespace=<namespace>-builds \
  --set worker=env-builder --set services.model-gateway=null --set services.forgejo=null --set services.agentgateway=null
```

Then set `envBuilder.namespace` to it. Its own namespace keeps the worker from removing its sandboxes, and its sandboxes from reaching `model-gateway` and `forgejo`.

Also set a limit on processes for each pod in the kubelet of these nodes (`podPidsLimit`), above what any environment needs. The limit of each sandbox does not depend on it; it protects the node if that one fails.

## Databases

`postgres.databases` is a list, so an environment file replaces it as a whole. A change to it runs the Job again, which creates what is missing and deletes nothing. A changed password alone does not run it: delete the Job and install again. The same Job makes the [roles of tada](../../docs/environments.md#roles-in-postgres).

## Limits

Postgres, Temporal, Forgejo and MinIO each run as one instance, and there are no backups yet. Temporal cannot be scaled by raising `replicas`; `charts/temporal/templates/server.yaml` says why.
