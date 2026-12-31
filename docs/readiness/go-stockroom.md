# Readiness of go-stockroom

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready, with known failures.**

| | |
| --- | --- |
| Repository | `fixture:go-stockroom` |
| Commit | `cca4fbb496c7b3a6539ac7813bb8168538c426e0` of 2026-01-03 |
| Snapshot | `sha256:441b5e9da99c7ff79c58b8288e20531c80659dcf02d012bfbf098b5c9fa16f9e` |
| Measured | 2026-12-30, rounds: 4, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 1.9, 1.4, 2.1, 2.1 |
| build | `make build` | 0 of 4 | 1.2, 1.1, 1.3, 2.3 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 4 | 8.1, 11.0, 6.5, 10.4 |
| test | `FLAKY_SEED=${TADA_ROUND:-0} go test -count=1 -json ./... \| tee "$RESULTS"` | 1 of 4 | 2.0, 2.4, 1.8, 1.9 |

## Tests

10 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** 1
  - `example.com/stockroom/internal/supplier.TestFetchFromBusySupplier`: passed, passed, passed, failed

## Secrets that CI can reach

A fixture has no product on a git host, so only its workflows were read.

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **Rights of the CI token to write:** none

## Output of `FLAKY_SEED=${TADA_ROUND:-0} go test -count=1 -json ./... | tee "$RESULTS"`

    {"Time":"2026-12-30T21:23:34.120952963Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestRemoveMoreThanInStock","Elapsed":0}
    {"Time":"2026-12-30T21:23:34.121065738Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU"}
    {"Time":"2026-12-30T21:23:34.121178533Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Output":"=== RUN   TestLowIsOrderedBySKU\n","OutputType"…
    {"Time":"2026-12-30T21:23:34.121346773Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Output":"--- PASS: TestLowIsOrderedBySKU (0.00s)\n","Out…
    {"Time":"2026-12-30T21:23:34.121514662Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Elapsed":0}
    {"Time":"2026-12-30T21:23:34.121672141Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV"}
    {"Time":"2026-12-30T21:23:34.121839565Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Output":"=== RUN   TestReadCSV\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.121949199Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Output":"--- PASS: TestReadCSV (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.122188273Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Elapsed":0}
    {"Time":"2026-12-30T21:23:34.12234972Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader"}
    {"Time":"2026-12-30T21:23:34.12259381Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Output":"=== RUN   TestReadCSVRejectsWrongHeader\…
    {"Time":"2026-12-30T21:23:34.12316673Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Output":"--- PASS: TestReadCSVRejectsWrongHeader …
    {"Time":"2026-12-30T21:23:34.123328552Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Elapsed":0}
    {"Time":"2026-12-30T21:23:34.123580882Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Output":"PASS\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.12375349Z","Action":"run","Package":"example.com/stockroom/internal/page","Test":"TestCount"}
    {"Time":"2026-12-30T21:23:34.123862658Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Output":"ok  \texample.com/stockroom/internal/inventory\t0.042s\n"}
    {"Time":"2026-12-30T21:23:34.124024926Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Elapsed":0.043}
    {"Time":"2026-12-30T21:23:34.123873468Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestCount","Output":"=== RUN   TestCount\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.124513937Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestCount","Output":"--- PASS: TestCount (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.124538834Z","Action":"pass","Package":"example.com/stockroom/internal/page","Test":"TestCount","Elapsed":0}
    {"Time":"2026-12-30T21:23:34.124559834Z","Action":"run","Package":"example.com/stockroom/internal/page","Test":"TestSlice"}
    {"Time":"2026-12-30T21:23:34.124659038Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Output":"=== RUN   TestSlice\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.124761598Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Output":"--- PASS: TestSlice (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.124902055Z","Action":"pass","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Elapsed":0}
    {"Time":"2026-12-30T21:23:34.125203167Z","Action":"output","Package":"example.com/stockroom/internal/page","Output":"PASS\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.125788701Z","Action":"output","Package":"example.com/stockroom/internal/page","Output":"ok  \texample.com/stockroom/internal/page\t0.042s\n"}
    {"Time":"2026-12-30T21:23:34.125809761Z","Action":"pass","Package":"example.com/stockroom/internal/page","Elapsed":0.042}
    {"Time":"2026-12-30T21:23:34.405191332Z","Action":"start","Package":"example.com/stockroom/internal/supplier"}
    {"Time":"2026-12-30T21:23:34.415781334Z","Action":"run","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier"}
    {"Time":"2026-12-30T21:23:34.415838082Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"=== RUN   TestFetchFromBusySupplier\n","Outp…
    {"Time":"2026-12-30T21:23:34.415943522Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"    supplier_test.go:34: gave up after 3 att…
    {"Time":"2026-12-30T21:23:34.416019616Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"--- FAIL: TestFetchFromBusySupplier (0.00s)\…
    {"Time":"2026-12-30T21:23:34.416167808Z","Action":"fail","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Elapsed":0}
    {"Time":"2026-12-30T21:23:34.416434806Z","Action":"run","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors"}
    {"Time":"2026-12-30T21:23:34.416458171Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Output":"=== RUN   TestFetchDoesNotRetryPe…
    {"Time":"2026-12-30T21:23:34.416475183Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Output":"--- PASS: TestFetchDoesNotRetryPe…
    {"Time":"2026-12-30T21:23:34.416615179Z","Action":"pass","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Elapsed":0}
    {"Time":"2026-12-30T21:23:34.416656498Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Output":"FAIL\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.417571148Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Output":"FAIL\texample.com/stockroom/internal/supplier\t0.012s\n","OutputType":"frame"}
    {"Time":"2026-12-30T21:23:34.417607201Z","Action":"fail","Package":"example.com/stockroom/internal/supplier","Elapsed":0.012}
