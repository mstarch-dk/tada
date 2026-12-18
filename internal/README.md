# internal/

Go packages shared by the binaries in `cmd/`. Not importable from outside this module.

Planned packages (plan v1 section 11 and v2 section 12): `domain`, `store` (sqlc), `pipeline`, `agents`, `models`, `gitprov`, `gates` (CEL), `sandbox`, `environments`, `mergequeue`, `steering`, `outcomes`, `telemetry`, `auth`. Each package is created by the first task that needs it.

`gen/` holds generated code, written by `make generate` and committed: `gen/proto` from `proto/` (buf) and `gen/db` from `db/` (sqlc). Never edit it by hand.
