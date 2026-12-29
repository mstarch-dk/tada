# For an agent that works on tada in a sandbox

For the agents that tada (Think, Architect, Develop, Assure) starts on its own repository. A coding assistant on the machine of a person follows [CLAUDE.md](CLAUDE.md) instead.

**A sandbox has Go and golangci-lint, but no Docker, no Node and no internet.** Ignore what CLAUDE.md says about the `backlog` command, pull requests and `make check`: none of it works there, and tada does those steps.

## Build and test

```bash
go build ./...
go test ./...
golangci-lint run ./...
```

- **Files with a build tag** at the top, such as `//go:build postgres`, are tests on throwaway stacks. They do not run in a sandbox. Change them only where your change needs it, check them with `go vet -tags <tag>`, and say in your plan that nobody ran them.
- **A new test needs no build tag,** or no gate runs it.

## What you cannot change

A push that touches one of these is refused, so choose another way or end with a question:

- [definitions/protected-paths/common.txt](definitions/protected-paths/common.txt) and [tada.txt](definitions/protected-paths/tada.txt)

The gates refuse these too:

- [definitions/refused-files/common.yaml](definitions/refused-files/common.yaml) and [tada.yaml](definitions/refused-files/tada.yaml), such as `web/` and `internal/auth/`
- **`internal/gen/` is generated** from `proto/` and `db/`, and the generators do not run in a sandbox. Work that needs a new query or a new message belongs to a person.

## How the code is written

- Read the `README.md` of the package before you change it, and update it when what it says is no longer true.
- Errors are wrapped with `%w`, and compared with `errors.Is` and `errors.As`.
- Comments say why, in short sentences. Follow the style of the file.
