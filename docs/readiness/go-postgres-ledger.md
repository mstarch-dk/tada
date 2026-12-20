# Readiness of go-postgres-ledger

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `fixture:go-postgres-ledger` |
| Commit | `ff1c2d6fae9106f1a942c5ed953b42a72d1a16e2` of 2026-01-01 |
| Snapshot | `sha256:ff6cffbec4810beedd6f35038e9628d88c86be204bcf9f874489b5166935adcb` |
| Measured | 2026-12-20, 4 rounds, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 13.8, 14.3, 16.3, 14.5 |
| build | `make build` | 0 of 4 | 2.0, 2.2, 2.0, 2.2 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 4 | 7.5, 8.7, 8.5, 9.6 |
| test | `go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 4 | 2.7, 3.2, 3.0, 3.6 |

## Tests

3 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

A fixture has no product on a git host, so only its workflows were read.

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
