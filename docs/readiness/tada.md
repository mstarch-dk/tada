# Readiness of tada

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/tada` |
| Commit | `e16ec003323c95997f117197c637e49dfc51c9df` of 2026-12-30 |
| Snapshot | `sha256:1039915b731d6ee09aaeb1bf90f508ddd4a35ebc74cc9a590002fd53be3bf91f` |
| Measured | 2026-12-31, rounds: 2, each in a new sandbox without package sources, `runsc` |
| Limits | 4 CPUs, 3072 MB for processes, 2560 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 17.6, 18.8 |
| build | `go build ./...` | 0 of 2 | 41.8, 25.6 |
| lint | `golangci-lint run ./...` | 0 of 2 | 113.0, 95.3 |
| test | `git init --quiet && git add --all && go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 2 | 215.5, 263.5 |

## Tests

1681 tests, of which 3 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
- **Only in workflows that no branch or pull request of tada can start:** 2
  - `id-token: write (login to other services) in .github/workflows/docs.yml`
  - `pages: write in .github/workflows/docs.yml`
