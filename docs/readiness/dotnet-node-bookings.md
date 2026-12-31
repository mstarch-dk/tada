# Readiness of dotnet-node-bookings

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready, with known failures.**

| | |
| --- | --- |
| Repository | `fixture:dotnet-node-bookings` |
| Commit | `e60dabb64029b65f64cfba4f88329e847568a771` of 2026-01-01 |
| Snapshot | `sha256:5780a002c77a4ca6c866479bda36683343b833650b0ca794102faa16767e53a7` |
| Measured | 2026-12-31, rounds: 4, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 13.4, 13.3, 14.0, 14.2 |
| build | `make build` | 0 of 4 | 34.0, 33.3, 37.8, 34.6 |
| lint | `make lint` | 0 of 4 | 29.7, 43.7, 32.5, 32.4 |
| test | `cd api && FLAKY_SEED=${TADA_ROUND:-0} dotnet test --logger trx --results-directory "$RESULTS"` | 1 of 4 | 19.7, 20.9, 21.3, 22.5 |
| test | `cd web && node --test --test-reporter=junit --test-reporter-destination="$RESULTS" "test/**/*.test.ts"` | 0 of 4 | 0.6, 0.7, 0.7, 1.0 |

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

## Output of `cd api && FLAKY_SEED=${TADA_ROUND:-0} dotnet test --logger trx --results-directory "$RESULTS"`

    Determining projects to restore...
      Restored /workspace/repo/api/src/Bookings/Bookings.csproj (in 691 ms).
      Restored /workspace/repo/api/tests/Bookings.Tests/Bookings.Tests.csproj (in 691 ms).
      Restored /workspace/repo/api/tests/Bookings.Database.Tests/Bookings.Database.Tests.csproj (in 9 ms).
      Bookings -> /workspace/repo/api/src/Bookings/bin/Debug/net10.0/Bookings.dll
      Bookings.Tests -> /workspace/repo/api/tests/Bookings.Tests/bin/Debug/net10.0/Bookings.Tests.dll
    Test run for /workspace/repo/api/tests/Bookings.Tests/bin/Debug/net10.0/Bookings.Tests.dll (.NETCoreApp,Version=v10.0)
    A total of 1 test files matched the specified pattern.
    [xUnit.net 00:00:01.05]     Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar [FAIL]
      Failed Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar [3 ms]
      Error Message:
       Bookings.UnavailableException : calendar unavailable
      Stack Trace:
         at Bookings.Tests.HolidaysTests.<>c__DisplayClass1_0.<BusyCalendar>b__0() in /workspace/repo/api/tests/Bookings.Tests/HolidaysTests.cs:line 17
       at Bookings.Holidays.FetchAsync(Func`1 get) in /workspace/repo/api/src/Bookings/Holidays.cs:line 22
       at Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar() in /workspace/repo/api/tests/Bookings.Tests/HolidaysTests.cs:line 23
    --- End of stack trace from previous location ---
    Results File: /workspace/results/tests/_sandbox_2026-12-31_09_47_16_net10.0.trx
    
    Failed!  - Failed:     1, Passed:    12, Skipped:     0, Total:    13, Duration: 277 ms - Bookings.Tests.dll (net10.0)
    VSTEST_ARTIFACTS_DIRECTORY environment variable was not found, falling back to a user-private temporary directory. This is most likely caused by an outdated Microsoft.NET.Test.Sdk package reference in…
      Bookings.Database.Tests -> /workspace/repo/api/tests/Bookings.Database.Tests/bin/Debug/net10.0/Bookings.Database.Tests.dll
    Test run for /workspace/repo/api/tests/Bookings.Database.Tests/bin/Debug/net10.0/Bookings.Database.Tests.dll (.NETCoreApp,Version=v10.0)
    A total of 1 test files matched the specified pattern.
    Results File: /workspace/results/tests/_sandbox_2026-12-31_09_47_22_net10.0.trx
    
    Passed!  - Failed:     0, Passed:     3, Skipped:     0, Total:     3, Duration: 4 s - Bookings.Database.Tests.dll (net10.0)
    VSTEST_ARTIFACTS_DIRECTORY environment variable was not found, falling back to a user-private temporary directory. This is most likely caused by an outdated Microsoft.NET.Test.Sdk package reference in…
