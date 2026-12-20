# Readiness of go-postgres-ledger

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `fixture:go-postgres-ledger` |
| Commit | `ff1c2d6fae9106f1a942c5ed953b42a72d1a16e2` of 2026-01-01 |
| Snapshot | `sha256:cfa3d34e0dc7402e078347741a3f64bdc36a88566b48577e2b2ff6f4751e3a7a` |
| Measured | 2026-12-20, 4 rounds, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 15.8, 14.9, 15.3, 15.5 |
| build | `make build` | 0 of 4 | 2.3, 2.0, 2.5, 2.2 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 4 | 10.9, 9.3, 11.9, 8.5 |
| test | `go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 4 | 3.4, 3.0, 4.3, 3.0 |

## Tests

3 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

A fixture has no product on a git host, so only its workflows were read.

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
