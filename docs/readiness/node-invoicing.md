# Readiness of node-invoicing

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready, with known failures.**

| | |
| --- | --- |
| Repository | `fixture:node-invoicing` |
| Commit | `77c3abfd5833bf10fbcffba33b2f519e7c64fb0c` of 2026-01-03 |
| Snapshot | `sha256:26d9a9effe62093f30f503f5ff08469fe8d8e1346e7c21a3067ce4151f9c092c` |
| Measured | 2026-12-30, rounds: 4, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 2.4, 1.9, 1.9, 2.2 |
| build | `npm run build` | 0 of 4 | 7.7, 7.7, 7.7, 8.3 |
| lint | `npm run lint` | 0 of 4 | 12.2, 11.5, 10.1, 9.4 |
| test | `FLAKY_SEED=${TADA_ROUND:-0} node --test --test-reporter=junit --test-reporter-destination="$RESULTS" "test/**/*.test.ts"` | 1 of 4 | 1.4, 1.4, 1.3, 1.4 |

## Tests

9 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** 1
  - `test.fetchRate gets a rate from a busy service`: passed, passed, passed, failed

## Secrets that CI can reach

A fixture has no product on a git host, so only its workflows were read.

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none

## Output of `FLAKY_SEED=${TADA_ROUND:-0} node --test --test-reporter=junit --test-reporter-destination="$RESULTS" "test/**/*.test.ts"`

    
