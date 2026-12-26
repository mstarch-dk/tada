# Readiness of tada-rehearsal

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/tada-rehearsal` |
| Commit | `1dd8f9e49293a5e624e98ac64da905d327636d30` of 2026-12-26 |
| Snapshot | `sha256:1e1dbdd5e3cd626a7c9d378c2706587e9ad0b379104dc0cbdf2a7dde23073728` |
| Measured | 2026-12-26, rounds: 2, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 2.8, 1.4 |
| build | `make build` | 0 of 2 | 1.8, 1.1 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 2 | 9.9, 5.9 |
| test | `go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 2 | 2.2, 1.6 |

## Tests

10 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
