# Choosing the pilot repository

Study for TASK-1.27, 2026-12-18.

## The decision

**The pilot is [market-radar](https://github.com/mstarch-dk/market-radar), a public Python application with a React interface. Its data level is `standard`,** because the code is already public. Martin Starch decided both on 2026-12-18.

- **Work in scope** follows [ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md). Changes judged by eye in `web/` are refused, and so are changes to `.github/`.
- **Conditions for the first run** were all met by 2026-12-21: green tests on every date, the rules of [ADR-0004](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) on data, [tests under gVisor](gvisor.md#the-checks-of-market-radar), and an approval for `main` on GitHub.
- **It says little about other kinds of repositories.** The code was written largely with Claude, has one maintainer and good tests, and needs no service such as a database.
- **Why not the others:** much of the work on Sharpquill is migrations, login or appearance, which tada refuses. It is a good second pilot. games-park has no tests and no CI.
- **Decide again** if fewer than five supported tasks arrive in a month, or if the repository becomes private or gets personal data. The data level then has to be set again.

## The study

The owner's three public repositories on GitHub were examined. All of them changed within the last month.

**How it was measured:** in containers with 4 CPUs and 8 GB, about the size of the planned sandbox server. Dependencies were installed with internet access, and tests ran without it. The containers used runc, **not gVisor**.

## Scores

0 = unsuitable, 1 = with limits, 2 = good.

| Criterion | market-radar | Sharpquill | games-park |
| --- | --- | --- | --- |
| **Tests run headlessly** | **2.** Yes, without internet | **2.** Yes | **0.** No automated tests |
| **CI** | **2.** Required for a merge | **2.** Required for a merge | **0.** None |
| **Languages** | **2.** Python 3.14; React and TypeScript | **2.** C# (.NET 10); Vue and TypeScript | **1.** JavaScript without a build |
| **Services for tests** | **2.** None | **1.** Postgres | **2.** None |
| **Past tasks** | **2.** 80 changes of suitable size with tests | **1.** 16, in its predecessor | **0.** None with tests |
| **Size** | **2.** 39,000 lines of Python, 24,000 of interface | **1.** 81,000 lines, three applications | **2.** Small |
| **Sensitivity** | **2.** Public, no secrets found | **1.** Public, no secrets found; but much code concerns login | **2.** Public, no secrets found |
| **Sum** | **14** | **10** | **7** |

- **Past tasks** counts commits that change application code and tests, with at most 400 changed lines of application code. It is an automatic count and includes refactorings. None of the repositories uses GitHub issues, so commits and pull requests take their place.
- **Secrets** were searched with gitleaks in the whole history.

### Test results

| | market-radar | Sharpquill |
| --- | --- | --- |
| Install | 8 s (Python), 7 s (web) | 49 s with build (.NET), about 30 s per web application |
| Main tests | 1283 passed in 440, 472 and 447 s | 769 of 777 passed in 54 s |
| Other tests | 2 slow ones in 39 s; 65 in the web part in 3 s, three times | 242 and 336 in the web applications, 13 s each |
| Lint, types, build | Pass | Lint and types pass |
| Flaky tests | None in three runs, **with a fixed date** | Not measured, one run |

Sharpquill's 8 failures are image tests. The graphics library SkiaSharp did not load in the plain .NET image, so this is probably a missing system library.

## Readiness of market-radar

| Check | Result |
| --- | --- |
| Builds | Yes |
| Tests green | **Not on today's date.** Five tests failed on 2026-12-18, see below. With the date of the last CI run (2026-11-29), all pass |
| Duration | 7 to 8 minutes on one core; 2 min 20 s to 3 min 15 s with four workers (pytest-xdist, which the repository does not use yet) |
| Flaky rate | 0 of 1283 in three runs with a fixed date. With the real date, two tests fail depending on the weekday |
| Instructions for agents | `CLAUDE.md`, 56 lines, mostly about using the app. A shorter [AGENTS.md](market-radar-AGENTS.md) is drafted |
| Secrets that CI can reach | None in the repository, no environments. The default token can only read; `release.yml` can write, on version tags |
| Protection of `main` | No deletion, no force-push, pull request and five checks required, nobody exempt. No approval was required then |

### Tests that depend on the date

| Tests | Fail when | State |
| --- | --- | --- |
| 4 in `test_fundamentals_study.py` | From 30 November to about 11 March | Fixed in [pull request 58](https://github.com/mstarch-dk/market-radar/pull/58) |
| 2 in `test_discovery_scan.py` | 2 or 40 days ago was a weekend | Fixed in the same pull request |
| About 11, most in `test_tax.py` | From 1 January 2027: the app has no tax rules for 2027, and the tests need several trading days in the new year | Fixed in [pull request 59](https://github.com/mstarch-dk/market-radar/pull/59), with the rules of 2026 assumed for 2027. 2028 will need the same |
| `test_quality_and_value_scores` | From January to about the end of February | Fixed in the same pull request |
| 4 proposal tests that try to reach the network | Only with a faked clock: new files keep their real timestamp, so cached data looks too old | No fault in market-radar |

Of 80 dates in 13 months, the two files of the first two rows failed on 55 before the fix and on none after it. The full suite with the fix passes on 2026-12-18, and had failures on the three dates tried in 2027. With the second branch it passes on 2026-12-18 and 2027-01-04. On 2027-06-28 only the four errors of the faked clock remain.

**For evaluation tasks:** a faked clock must also cover file timestamps, or stay within 30 days of the real date of the files. Otherwise these four tests fail.

One more test failed only because the container had no init process. A sandbox needs one (`docker run --init`).

## Past changes as evaluation tasks

34 small changes were replayed. The tests of the change were put on the code before it, and then run on the changed code, with the clock on the day of the commit. No model was involved.

**All 34 fail before and pass after.** Two exceptions in detail: in `63e07b6` and `8a6e08d`, the same two FactSet tests also fail after the change. They do not belong to it; probably a sample file was replaced before the repository became public.

That is not yet enough for a fair task. Some tests call a function or a parameter that only the change introduced, and no agent could guess its name.

| Group | Fixes | Features |
| --- | --- | --- |
| **Tests check behaviour only: 18** | `056499b` `0a33992` `116adce` `1f70d6d` `25162cb` `69e44de` `806e83b` `9a6e8f9` `9dddfa3` `a85b088` `bb83448` `c87462c` `e80b770` `f4021c5` `f7b6edb` | `46687a4` `6689a9b` `7b05e25` |
| **Some or all tests use new names: 16** | `0bee2ce` `212a166` `4433d0a` `52ba9a4` `63e07b6` `8a6e08d` `9345143` `af284fd` `be20592` `f976253` | `05e9c67` `09e23e5` `0c62520` `cc0523e` `cc24775` `ff8a6aa` |

Before they are used:

- Write the task text from the commit message, without giving away the solution. A few tests of the first group expect a certain field or command name, which the text must then mention.
- In the second group, keep the tests of behaviour and rewrite the others.
- Give the agent the code without later history, and do not let it read the public repository.
- Models trained after October 2026 may know the solutions.

## Not examined

- Memory use.
- The owner's other repositories.
- The open work of market-radar. Its task board was removed from the repository in October 2026.
