# Readiness of dotnet-node-bookings

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready, with known failures.**

| | |
| --- | --- |
| Repository | `fixture:dotnet-node-bookings` |
| Commit | `e60dabb64029b65f64cfba4f88329e847568a771` of 2026-01-01 |
| Snapshot | `sha256:f5fbf26f4b32eff41167c3341c3418a38d907331832c50bd2898606564fe5b6b` |
| Measured | 2027-01-01, rounds: 4, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 15.3, 14.2, 14.2, 14.8 |
| build | `make build` | 0 of 4 | 49.2, 38.0, 44.9, 39.6 |
| lint | `make lint` | 0 of 4 | 37.1, 34.9, 38.0, 37.0 |
| test | `cd api && FLAKY_SEED=${TADA_ROUND:-0} dotnet test --logger trx --results-directory "$RESULTS"` | 1 of 4 | 24.4, 22.2, 26.1, 23.1 |
| test | `cd web && node --test --test-reporter=junit --test-reporter-destination="$RESULTS" "test/**/*.test.ts"` | 0 of 4 | 0.8, 0.7, 0.9, 0.7 |

## Tests

23 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** 1
  - `Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar`: passed, passed, passed, failed

## Secrets that CI can reach

A fixture has no product on a git host, so only its workflows were read.

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none

## What tada can check

By the names of 33 files, without what package managers installed.

### .NET

Files: 14 (`.cs .csproj`)

| | Level | What tada does | What that means for the work |
| --- | --- | --- | --- |
| Test results | full | tada runs the tests and gets the result of each. |  |
| Changes of tests | by file | tada sees which test file changed, and not which test. A person looks at a file that lost or changed something. | An agent can add tests. A change to an old test waits for a person in every mode, and a test that is removed or renamed does not pass. No test can show that a criterion is met. |
| New packages | full | tada reads which packages a change adds, and checks them. Files of a tool that it does not read do not pass. |  |
| Tools without a network | full | tada sets up the tools for a sandbox without a network. |  |

### Node

Files: 8 (`.ts .js`)

| | Level | What tada does | What that means for the work |
| --- | --- | --- | --- |
| Test results | full | tada runs the tests and gets the result of each. |  |
| Changes of tests | by file | tada sees which test file changed, and not which test. A person looks at a file that lost or changed something. | An agent can add tests. A change to an old test waits for a person in every mode, and a test that is removed or renamed does not pass. No test can show that a criterion is met. |
| New packages | full | tada reads which packages a change adds, and checks them. Files of a tool that it does not read do not pass. |  |
| Tools without a network | full | tada sets up the tools for a sandbox without a network. |  |

### Other files

The most frequent endings: `.json` 2, `.md` 2, `.html` 1, `.slnx` 1, `.sql` 1, `.yml` 1. tada has no provider for these files. The commands of the environment can still build and test them. tada notices no new package there, a change to an old test file does not pass, and a person sees the rest in the difference.

## Required checks on the git host

A fixture has no product on a git host.

## Output of `cd api && FLAKY_SEED=${TADA_ROUND:-0} dotnet test --logger trx --results-directory "$RESULTS"`

    Determining projects to restore...
      Restored /workspace/repo/api/tests/Bookings.Tests/Bookings.Tests.csproj (in 734 ms).
      Restored /workspace/repo/api/src/Bookings/Bookings.csproj (in 734 ms).
      Restored /workspace/repo/api/tests/Bookings.Database.Tests/Bookings.Database.Tests.csproj (in 10 ms).
      Bookings -> /workspace/repo/api/src/Bookings/bin/Debug/net10.0/Bookings.dll
      Bookings.Tests -> /workspace/repo/api/tests/Bookings.Tests/bin/Debug/net10.0/Bookings.Tests.dll
    Test run for /workspace/repo/api/tests/Bookings.Tests/bin/Debug/net10.0/Bookings.Tests.dll (.NETCoreApp,Version=v10.0)
    A total of 1 test files matched the specified pattern.
    [xUnit.net 00:00:01.80]     Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar [FAIL]
      Failed Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar [3 ms]
      Error Message:
       Bookings.UnavailableException : calendar unavailable
      Stack Trace:
         at Bookings.Tests.HolidaysTests.<>c__DisplayClass1_0.<BusyCalendar>b__0() in /workspace/repo/api/tests/Bookings.Tests/HolidaysTests.cs:line 17
       at Bookings.Holidays.FetchAsync(Func`1 get) in /workspace/repo/api/src/Bookings/Holidays.cs:line 22
       at Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar() in /workspace/repo/api/tests/Bookings.Tests/HolidaysTests.cs:line 23
    --- End of stack trace from previous location ---
    Results File: /workspace/results/tests/_sandbox_2027-01-01_17_43_06_net10.0.trx
    
    Failed!  - Failed:     1, Passed:    12, Skipped:     0, Total:    13, Duration: 190 ms - Bookings.Tests.dll (net10.0)
    VSTEST_ARTIFACTS_DIRECTORY environment variable was not found, falling back to a user-private temporary directory. This is most likely caused by an outdated Microsoft.NET.Test.Sdk package reference in…
      Bookings.Database.Tests -> /workspace/repo/api/tests/Bookings.Database.Tests/bin/Debug/net10.0/Bookings.Database.Tests.dll
    Test run for /workspace/repo/api/tests/Bookings.Database.Tests/bin/Debug/net10.0/Bookings.Database.Tests.dll (.NETCoreApp,Version=v10.0)
    A total of 1 test files matched the specified pattern.
    Results File: /workspace/results/tests/_sandbox_2027-01-01_17_43_12_net10.0.trx
    
    Passed!  - Failed:     0, Passed:     3, Skipped:     0, Total:     3, Duration: 3 s - Bookings.Database.Tests.dll (net10.0)
    VSTEST_ARTIFACTS_DIRECTORY environment variable was not found, falling back to a user-private temporary directory. This is most likely caused by an outdated Microsoft.NET.Test.Sdk package reference in…
