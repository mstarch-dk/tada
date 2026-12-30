# internal/platformconfig

Copies the versions of the definitions of tada (Think, Architect, Develop, Assure) from the repository `platform-config` into Postgres, and gives a run the one that it follows. The owner signs each version with a key that no service has; why, is in [ADR-0036](../../docs/adr/0036-the-owner-signs-each-version-of-the-definitions.md). How to release one is in [the runbook](../../docs/runbooks/platform-config.md).

| File | What it does |
| --- | --- |
| [files.go](files.go) | A set of definitions, its hash, and what a pipeline uses |
| [signature.go](signature.go) | Who may sign, and the check of a signed tag |
| [sync.go](sync.go) | Looks for new tags in Forgejo, and stores what holds; `orchestrator-worker` runs it |
| [store.go](store.go) | Reads a version, checks its signature again, and says whether this tada can follow it |
| [metrics.go](metrics.go) | What the alerts of the pilot need |
| [platformconfigtest](platformconfigtest/platformconfigtest.go) | Versions without Postgres and signatures, for tests |

`orchestrator-worker` and `api` need `DEFINITION_SIGNERS`, a file with the public keys. Without it, nothing is copied and no run begins. `DEFINITION_REPOSITORY` and `DEFINITION_INTERVAL` have defaults.

## What to know

- **`Store.Follow` gives a run its definitions:** the newest version when it begins (`0`), then the number that its plan has. [internal/pipeline](../pipeline/definitions.go) says with `Supported` what it can run.
- **Read a version only with `Store`.** A row in Postgres is not trustworthy by itself: a service can add one.
- **Never take another version instead,** neither an older one nor the copy in the binary. `NeedsPerson` says which errors only a person can end; the others are worth another try.
- **Everything in the repository counts, except its `README.md`.** Another file is refused.
- An old version can always be read, but `Files.Load` can refuse it, if the language has changed since.

```bash
go test ./internal/platformconfig  # signatures; needs git and ssh-keygen
make definitions-test              # with a real Forgejo and Postgres, about a minute
```
