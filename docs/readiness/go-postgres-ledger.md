# Readiness of go-postgres-ledger

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `fixture:go-postgres-ledger` |
| Commit | `ff1c2d6fae9106f1a942c5ed953b42a72d1a16e2` of 2026-01-01 |
| Snapshot | `sha256:ce07ba2f103e1d8e9db0145c701eead61c2f94a50353e4ce164f51a53045d0c2` |
| Measured | 2026-12-30, rounds: 4, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 15.5, 16.2, 16.3, 17.2 |
| build | `make build` | 0 of 4 | 2.5, 2.4, 2.6, 2.8 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 4 | 9.2, 10.0, 12.7, 12.3 |
| test | `go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 4 | 3.2, 3.7, 3.7, 3.6 |

## Tests

3 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

A fixture has no product on a git host, so only its workflows were read.

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
