# Readiness of tada

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/tada` |
| Commit | `f8906187a462cf983f8f50a87bb611b2e3c59a9d` of 2026-12-29 |
| Snapshot | `sha256:e128e2fad268c6ac01f3bca9f854b4f464741e092dbc1e76fb5c15dcaf8ea95f` |
| Measured | 2026-12-29, rounds: 2, each in a new sandbox without package sources, `runsc` |
| Limits | 4 CPUs, 3072 MB for processes, 2560 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 9.9, 16.1 |
| build | `go build ./...` | 0 of 2 | 22.9, 21.4 |
| lint | `golangci-lint run ./...` | 0 of 2 | 162.4, 79.8 |
| test | `git init --quiet && git add --all && go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 2 | 362.1, 186.9 |

## Tests

1584 tests, of which 3 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
- **Only in workflows that no branch or pull request of tada can start:** 2
  - `id-token: write (login to other services) in .github/workflows/docs.yml`
  - `pages: write in .github/workflows/docs.yml`
