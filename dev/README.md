# dev/

Local development environment (plan v3 section 15):

- `compose/`: Docker Compose stack (profiles core, obs, auth, ci). Core has the backing services and obs the telemetry; tada's own services and the other profiles do not exist yet. Start core with `make dev-up`, and core with obs with `make dev-obs-up`; see [docs/dev-setup.md](../docs/dev-setup.md).
- `doctor/`: the check behind `make doctor`. `ports.go` is the list of host ports the stack uses; take the port for a new service from there.
- `kind/`: the local Kubernetes cluster with Cilium, behind `make kind-up`, `make kind-down`, `make kind-test`, `make kind-deps` and `make kind-dev`; see [docs/dev-setup.md](../docs/dev-setup.md#run-the-kubernetes-cluster).
- `live/`: development images that restart a Go service after an edit, with air in compose and with Tilt in kind; see [Hot reload](../docs/dev-setup.md#hot-reload) and [Live update in the cluster](../docs/dev-setup.md#live-update-in-the-cluster).
- `sample/`: a small HTTP service that shows both, until tada's own services exist.
- `fixtures/`: small repositories with known bugs, flaky tests, conflicts and bad diffs; see [fixtures/README.md](fixtures/README.md).
- `seed/`: the scripts behind `make dev-seed` and `make dev-seed-check`, which fill both Forgejos; see [docs/dev-setup.md](../docs/dev-setup.md#seed-the-forgejos).
- `obs/`: the script behind `make dev-obs-smoke`, which tests the telemetry pipeline.
- `fakes/`: fake model provider and other test doubles.

`new-adr.sh` is the script behind `make adr`.

Local secrets go in `dev/.env` (gitignored); `dev/.env.example` documents the variables.
