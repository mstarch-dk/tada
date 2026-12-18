# dev/

Local development environment (plan v3 section 15):

- `compose/`: Docker Compose stack (profiles core, obs, auth, ci).
- `kind/`: kind cluster config with Cilium.
- `seed/`: fixture repositories and seed data.
- `fakes/`: fake model provider and other test doubles.

`new-adr.sh` is the script behind `make adr`.

Local secrets go in `dev/.env` (gitignored); `dev/.env.example` documents the variables.
