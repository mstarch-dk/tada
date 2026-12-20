# Readiness of go-postgres-ledger

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `fixture:go-postgres-ledger` |
| Commit | `ff1c2d6fae9106f1a942c5ed953b42a72d1a16e2` of 2026-01-01 |
| Snapshot | `sha256:7b6dcf07f14910a879106c53240ca517ede43304c75615ec3ec773fd3ee533fe` |
| Measured | 2026-12-20, rounds: 4, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 13.8, 13.5, 13.3, 13.5 |
| build | `make build` | 0 of 4 | 1.9, 1.8, 1.8, 1.8 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 4 | 7.5, 7.2, 7.3, 7.6 |
| test | `go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 4 | 2.7, 2.7, 2.7, 2.7 |

## Tests

3 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

A fixture has no product on a git host, so only its workflows were read.

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
