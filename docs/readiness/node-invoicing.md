# Readiness of node-invoicing

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready, with known failures.**

| | |
| --- | --- |
| Repository | `fixture:node-invoicing` |
| Commit | `77c3abfd5833bf10fbcffba33b2f519e7c64fb0c` of 2026-01-03 |
| Snapshot | `sha256:774b7ae76c7d86fdf94a8dae2e4140f7f51282c7321c1ca641d0620579582ca4` |
| Measured | 2026-12-20, 4 rounds, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 1.1, 1.2, 1.4, 1.0 |
| build | `npm run build` | 0 of 4 | 4.5, 4.3, 4.4, 4.3 |
| lint | `npm run lint` | 0 of 4 | 6.2, 6.1, 6.1, 6.0 |
| test | `FLAKY_SEED=${TADA_ROUND:-0} node --test --test-reporter=junit --test-reporter-destination="$RESULTS" "test/**/*.test.ts"` | 1 of 4 | 0.9, 0.9, 0.9, 0.9 |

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

    
