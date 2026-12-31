# Readiness of market-radar

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/market-radar` |
| Commit | `6050f37111255ca9276160074ff53cb9a2dbb92c` of 2026-12-30 |
| Snapshot | `sha256:140035d5152986d641c2e0a95a7eb7301f734f949fa59dfb2f12b02ab5735e64` |
| Measured | 2026-12-31, rounds: 1, each in a new sandbox without package sources, `runsc` |
| Limits | 4 CPUs, 2560 MB for processes, 2048 MB for files |
| Date | `commit` |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 4.6 |
| build | `pnpm -C web build` | 0 of 1 | 13.1 |
| lint | `uv run ruff check` | 0 of 1 | 2.1 |
| lint | `uv run mypy` | 0 of 1 | 17.3 |
| lint | `uv run lint-imports` | 0 of 1 | 1.2 |
| test | `uv run pytest -q --junitxml="$RESULTS"` | 0 of 1 | 371.2 |
| test | `uv run pytest -q -m slow --junitxml="$RESULTS"` | 0 of 1 | 44.6 |
| test | `pnpm -C web exec vitest run --reporter=junit --outputFile="$RESULTS"` | 0 of 1 | 7.7 |

## Tests

1428 tests, of which 1 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** not judged, because everything ran once

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none
- **Only in workflows that no branch or pull request of tada can start:** 1
  - `contents: write in .github/workflows/release.yml`
