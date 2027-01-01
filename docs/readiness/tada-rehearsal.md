# Readiness of tada-rehearsal

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/tada-rehearsal` |
| Commit | `933d6ff7cc1dee8c9532d507ea6a3367aa34f155` of 2026-12-29 |
| Snapshot | `sha256:c464df6c7404775c33b8bea4fb30a23dc610037dc093d7259da5168a21779062` |
| Measured | 2027-01-01, rounds: 2, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 1.7, 1.6 |
| build | `make build` | 0 of 2 | 1.0, 1.0 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 2 | 6.1, 5.2 |
| test | `go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 2 | 1.7, 1.6 |

## Tests

18 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none

## Required checks on the git host

A change that passes here can still fail there. What tada does not check:

| Check | Not covered |
| --- | --- |
| `ci` | Nothing |
