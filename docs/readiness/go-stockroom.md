# Readiness of go-stockroom

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready, with known failures.**

| | |
| --- | --- |
| Repository | `fixture:go-stockroom` |
| Commit | `cca4fbb496c7b3a6539ac7813bb8168538c426e0` of 2026-01-03 |
| Snapshot | `sha256:6d154da3d7b15034119b38c65f2c3e8ac6f23bdba241a9c2fd8f65552e5493a7` |
| Measured | 2026-12-20, 4 rounds, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 1.1, 1.1, 1.1, 1.6 |
| build | `make build` | 0 of 4 | 0.9, 0.9, 0.9, 0.9 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 4 | 5.6, 4.9, 4.9, 5.4 |
| test | `FLAKY_SEED=${TADA_ROUND:-0} go test -count=1 -json ./... \| tee "$RESULTS"` | 1 of 4 | 1.4, 1.5, 1.6, 1.7 |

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

    {"Time":"2026-12-20T11:01:48.708546746Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestRemoveMoreThanInStock","Elapsed":0}
    {"Time":"2026-12-20T11:01:48.70892792Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU"}
    {"Time":"2026-12-20T11:01:48.709045689Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Output":"=== RUN   TestLowIsOrderedBySKU\n","OutputType"…
    {"Time":"2026-12-20T11:01:48.709289784Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Output":"--- PASS: TestLowIsOrderedBySKU (0.00s)\n","Out…
    {"Time":"2026-12-20T11:01:48.709597469Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Elapsed":0}
    {"Time":"2026-12-20T11:01:48.710274537Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV"}
    {"Time":"2026-12-20T11:01:48.71042627Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Output":"=== RUN   TestReadCSV\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:48.710746628Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Output":"--- PASS: TestReadCSV (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:48.710841118Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Elapsed":0}
    {"Time":"2026-12-20T11:01:48.711095062Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader"}
    {"Time":"2026-12-20T11:01:48.711128209Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Output":"=== RUN   TestReadCSVRejectsWrongHeader…
    {"Time":"2026-12-20T11:01:48.711437002Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Output":"--- PASS: TestReadCSVRejectsWrongHeader…
    {"Time":"2026-12-20T11:01:48.711728687Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Elapsed":0}
    {"Time":"2026-12-20T11:01:48.711922074Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Output":"PASS\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:48.713280644Z","Action":"run","Package":"example.com/stockroom/internal/page","Test":"TestCount"}
    {"Time":"2026-12-20T11:01:48.713312839Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestCount","Output":"=== RUN   TestCount\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:48.713351428Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestCount","Output":"--- PASS: TestCount (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:48.713398127Z","Action":"pass","Package":"example.com/stockroom/internal/page","Test":"TestCount","Elapsed":0}
    {"Time":"2026-12-20T11:01:48.713498652Z","Action":"run","Package":"example.com/stockroom/internal/page","Test":"TestSlice"}
    {"Time":"2026-12-20T11:01:48.713529496Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Output":"=== RUN   TestSlice\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:48.713576004Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Output":"--- PASS: TestSlice (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:48.713545652Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Output":"ok  \texample.com/stockroom/internal/inventory\t0.020s\n"}
    {"Time":"2026-12-20T11:01:48.713601277Z","Action":"pass","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Elapsed":0}
    {"Time":"2026-12-20T11:01:48.71361557Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Elapsed":0.02}
    {"Time":"2026-12-20T11:01:48.713619913Z","Action":"output","Package":"example.com/stockroom/internal/page","Output":"PASS\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:48.71403341Z","Action":"output","Package":"example.com/stockroom/internal/page","Output":"ok  \texample.com/stockroom/internal/page\t0.017s\n"}
    {"Time":"2026-12-20T11:01:48.714071853Z","Action":"pass","Package":"example.com/stockroom/internal/page","Elapsed":0.017}
    {"Time":"2026-12-20T11:01:49.014000833Z","Action":"start","Package":"example.com/stockroom/internal/supplier"}
    {"Time":"2026-12-20T11:01:49.025196434Z","Action":"run","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier"}
    {"Time":"2026-12-20T11:01:49.025358813Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"=== RUN   TestFetchFromBusySupplier\n","Outp…
    {"Time":"2026-12-20T11:01:49.025401554Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"    supplier_test.go:34: gave up after 3 att…
    {"Time":"2026-12-20T11:01:49.025417925Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"--- FAIL: TestFetchFromBusySupplier (0.00s)\…
    {"Time":"2026-12-20T11:01:49.025550978Z","Action":"fail","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Elapsed":0}
    {"Time":"2026-12-20T11:01:49.025775786Z","Action":"run","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors"}
    {"Time":"2026-12-20T11:01:49.02583598Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Output":"=== RUN   TestFetchDoesNotRetryPer…
    {"Time":"2026-12-20T11:01:49.025933065Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Output":"--- PASS: TestFetchDoesNotRetryPe…
    {"Time":"2026-12-20T11:01:49.025966128Z","Action":"pass","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Elapsed":0}
    {"Time":"2026-12-20T11:01:49.025983941Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Output":"FAIL\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:49.026857282Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Output":"FAIL\texample.com/stockroom/internal/supplier\t0.013s\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:01:49.026924405Z","Action":"fail","Package":"example.com/stockroom/internal/supplier","Elapsed":0.013}
