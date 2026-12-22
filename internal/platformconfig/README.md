# internal/platformconfig

Copies the versions of the definitions of tada (Think, Architect, Develop, Assure) from the repository `platform-config` into Postgres, and says which version a run used. The owner signs each version with a key that no service has; why, is in [ADR-0036](../../docs/adr/0036-the-owner-signs-each-version-of-the-definitions.md). How to release one is in [the runbook](../../docs/runbooks/platform-config.md).

| File | What it does |
| --- | --- |
| [files.go](files.go) | A set of definitions, its hash, and what a pipeline uses |
| [signature.go](signature.go) | Who may sign, and the check of a signed tag |
| [sync.go](sync.go) | Looks for new tags in Forgejo, and stores what holds; `orchestrator-worker` runs it |
| [store.go](store.go) | Reads a version, and checks its signature again |

`orchestrator-worker` needs `DEFINITION_SIGNERS`, a file with the public keys. Without it, nothing is copied, and the manifest of a run has the hashes of the definitions without a version. `DEFINITION_REPOSITORY` and `DEFINITION_INTERVAL` have defaults.

## What to know

- **Runs do not take their definitions from here yet.** They use those in the binary. `Store.Used` compares these with the versions. The manifest names the pipeline that the run began with, and the agent, prompt and gates of the worker of the moment.
- **Read a version only with `Store`.** A row in Postgres is not trustworthy by itself: a service can add one.
- **`ErrChanged` must stop a run.** Do not fall back to another version.
- **Everything in the repository counts, except its `README.md`.** Another file is refused.
- An old version can always be read, but `Files.Load` can refuse it, if the language has changed since.

```bash
go test ./internal/platformconfig  # signatures; needs git and ssh-keygen
make definitions-test              # with a real Forgejo and Postgres, about a minute
```
