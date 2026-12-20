# Readiness of market-radar

**Put together by hand** from a trial with `env-builder report`, because the tests are heavy and were not to be run again. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict of the trial: ready, with known failures.** The one failure came from tada and not from market-radar, see [below](#the-test-that-failed).

## How it was measured

- **Trial on 2026-12-20, two rounds, with runc and not gVisor.** Every number in the tables comes from it. Other work on the machine ran at the same time.
- **Flaky tests are judged from these two rounds only.**
- **tada changed after the trial:** the setting of the fixed date, and the image under the toolchain, which no longer has the agent. Python, Node and uv are the same. **No complete run has confirmed this.** A snapshot with the new image was built, without its tests.
- A run of four rounds under gVisor was stopped in its second round, and its results are lost. Earlier, all tests passed twice under gVisor with another image ([gvisor.md](../research/gvisor.md)).
- The next report runs everything once.

## Summary

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/market-radar` |
| Commit | `432f1a428142a05e02ae80ba28c9c3d0ce9b12a2` of 2026-12-19 |
| Snapshot | `sha256:89cb7ecd77089444d8dff40e5001817f65432a3b5adb27d4e8f5362b967e3fcd`, removed since |
| Measured | 2026-12-20, 2 rounds, each in a new sandbox without package sources, `runc` |
| Limits | 4 CPUs, 4096 MB for processes, 4096 MB for files |
| Date | `commit` |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 3.8, 3.3 |
| build | `pnpm -C web build` | 0 of 2 | 22.6, 10.9 |
| lint | `uv run ruff check` | 0 of 2 | 2.1, 1.3 |
| lint | `uv run mypy` | 0 of 2 | 14.9, 13.6 |
| lint | `uv run lint-imports` | 0 of 2 | 0.9, 0.8 |
| test | `uv run pytest -q --junitxml="$RESULTS"` | 1 of 2 | 366.0, 401.9 |
| test | `uv run pytest -q -m slow --junitxml="$RESULTS"` | 0 of 2 | 40.0, 40.6 |
| test | `pnpm -C web exec vitest run --reporter=junit --outputFile="$RESULTS"` | 0 of 2 | 2.7, 2.3 |

## Tests

1417 tests, of which 1 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** 1
  - `tests.test_studyrun.test_one_at_a_time_with_updates_rebuilds_and_terminals`: failed, passed

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** 1
  - `contents: write in .github/workflows/release.yml`

## The test that failed

`test_one_at_a_time_with_updates_rebuilds_and_terminals` waits for another process to end, and sometimes missed it. The cause was one setting of libfaketime, the library for the fixed date. Measured with runc, on this test alone:

| Clock | Failed |
| --- | --- |
| Real | 0 of 40 |
| Fixed, with the setting of the trial | 23 of 52 |
| Fixed, as it is now | 0 of 12 |

All 9 tests of its file also passed 16 of 16 times with the clock 100 days back and a year ahead.
