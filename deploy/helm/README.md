# deploy/helm/

```text
values-kind.yaml       one values file per environment, for all charts
values-staging.yaml    placeholder
values-prod.yaml       placeholder
lint.sh                behind `make helm-lint`
tada-deps/             the backing services, installed as one release
  values.yaml          what is enabled, and the names of databases
  templates/           Secrets for local development
  charts/
    postgres/          Postgres with pgvector, and a Job that creates databases
    temporal/          server, schema, default namespace, UI
    forgejo/           used twice: forgejo (staging layer) and github-standin
    minio/             MinIO and tada's buckets
tada/                  tada's own services: api, model-gateway and orchestrator-worker
```

```bash
make helm-lint        # lint every chart, with the values of every environment
make kind-deps        # install tada-deps in the kind cluster
make kind-deps-check  # use every service from a pod in the cluster
make kind-app         # install tada, after seeding and migrating
```

[docs/environments.md](../../docs/environments.md) lists what differs between environments.

## Rules

- **One release per namespace.** Resources have the name of their chart, not of the release, so that addresses equal those in compose: `postgres:5432`, `temporal:7233`, `forgejo:3000`, `github-standin:3000`, `minio:9000`.
- **Values files are per environment, not per chart.** `tada-deps` and `tada` get the same files. Helm ignores keys that a chart does not know.
- **Defaults belong in the `values.yaml` of a chart.** An environment file only has what differs.
- **Charts refer to Secrets by name and never contain them.** Only `values-kind.yaml` has `devSecrets`, with the same public credentials as compose. Staging and prod create the Secrets before the install.
- **Images are written as `name:tag@sha256:digest`, and equal those in compose.** `make test` and `make helm-lint` fail when they are not. tada's own image is set at install time, and the chart refuses one without a digest. See [docs/supply-chain.md](../../docs/supply-chain.md).
- **Scripts in `files/` are shared with compose,** which mounts them from here.

## Databases

`postgres.databases` is a list, so an environment file replaces it as a whole. A change to it runs the Job again, which creates what is missing and deletes nothing. A changed password alone does not run it: delete the Job and install again.

## Limits

Postgres, Temporal, Forgejo and MinIO each run as one instance, and there are no backups or network policies yet. Temporal cannot be scaled by raising `replicas`; `charts/temporal/templates/server.yaml` says why.
