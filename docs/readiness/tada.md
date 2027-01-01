# Readiness of tada

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/tada` |
| Commit | `33ee1dbc87413817669e9b60c85b3715531dcd05` of 2026-12-31 |
| Snapshot | `sha256:d5456349173d994524ef05721a5fbc6186f2dc12917cec932efffee7670990fd` |
| Measured | 2027-01-01, rounds: 2, each in a new sandbox without package sources, `runsc` |
| Limits | 4 CPUs, 3072 MB for processes, 2560 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 8.9, 7.1 |
| build | `go build ./...` | 0 of 2 | 21.1, 19.4 |
| lint | `golangci-lint run ./...` | 0 of 2 | 74.9, 67.7 |
| test | `git init --quiet && git add --all && go test -count=1 -json ./... \| tee "$RESULTS"` | 0 of 2 | 194.8, 199.7 |

## Tests

1810 tests, of which 3 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
- **Only in workflows that no branch or pull request of tada can start:** 2
  - `id-token: write (login to other services) in .github/workflows/docs.yml`
  - `pages: write in .github/workflows/docs.yml`

## Required checks on the git host

A change that passes here can still fail there. What tada does not check:

| Check | Not covered |
| --- | --- |
| `check` | Nothing |
