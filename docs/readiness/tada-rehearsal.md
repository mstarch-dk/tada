# Readiness of tada-rehearsal

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/tada-rehearsal` |
| Commit | `933d6ff7cc1dee8c9532d507ea6a3367aa34f155` of 2026-12-29 |
| Snapshot | `sha256:15361ec48ad6d95a010638d88c3b5df6335c5401be98a6b48cb1aadf49ce4bbc` |
| Measured | 2026-12-30, rounds: 2, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 1.3, 1.3 |
| build | `make build` | 0 of 2 | 1.0, 0.9 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 2 | 5.4, 6.0 |
| test | `go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 2 | 1.7, 2.0 |

## Tests

18 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
