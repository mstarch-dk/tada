# Readiness of go-stockroom

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready, with known failures.**

| | |
| --- | --- |
| Repository | `fixture:go-stockroom` |
| Commit | `cca4fbb496c7b3a6539ac7813bb8168538c426e0` of 2026-01-03 |
| Snapshot | `sha256:23c5a315270eaac2fa18c106405d5f9fa09b3155aa79a76d3b116d2d38f90f24` |
| Measured | 2026-12-20, rounds: 4, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 1.9, 1.1, 1.1, 1.1 |
| build | `make build` | 0 of 4 | 1.1, 0.9, 0.9, 0.9 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 4 | 5.6, 4.9, 5.1, 4.7 |
| test | `FLAKY_SEED=${TADA_ROUND:-0} go test -count=1 -json ./... \| tee "$RESULTS"` | 1 of 4 | 1.4, 1.5, 1.4, 1.4 |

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

    {"Time":"2026-12-20T12:55:50.854771714Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestNewRejectsDuplicateSKU","Output":"--- PASS: TestNewRejectsDuplicateSKU (0.00…
    {"Time":"2026-12-20T12:55:50.854874585Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestNewRejectsDuplicateSKU","Elapsed":0}
    {"Time":"2026-12-20T12:55:50.854948195Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestRemove"}
    {"Time":"2026-12-20T12:55:50.854968453Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestRemove","Output":"=== RUN   TestRemove\n","OutputType":"frame"}
    {"Time":"2026-12-20T12:55:50.855151622Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestRemove","Output":"--- PASS: TestRemove (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-20T12:55:50.855336964Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestRemove","Elapsed":0}
    {"Time":"2026-12-20T12:55:50.855446958Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestRemoveMoreThanInStock"}
    {"Time":"2026-12-20T12:55:50.855590431Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestRemoveMoreThanInStock","Output":"=== RUN   TestRemoveMoreThanInStock\n","Out…
    {"Time":"2026-12-20T12:55:50.855655139Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestRemoveMoreThanInStock","Output":"--- PASS: TestRemoveMoreThanInStock (0.00s)…
    {"Time":"2026-12-20T12:55:50.85577965Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestRemoveMoreThanInStock","Elapsed":0}
    {"Time":"2026-12-20T12:55:50.854797613Z","Action":"output","Package":"example.com/stockroom/internal/page","Output":"ok  \texample.com/stockroom/internal/page\t0.013s\n"}
    {"Time":"2026-12-20T12:55:50.855981865Z","Action":"pass","Package":"example.com/stockroom/internal/page","Elapsed":0.026}
    {"Time":"2026-12-20T12:55:50.855998858Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU"}
    {"Time":"2026-12-20T12:55:50.856211923Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Output":"=== RUN   TestLowIsOrderedBySKU\n","OutputType"…
    {"Time":"2026-12-20T12:55:50.856244124Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Output":"--- PASS: TestLowIsOrderedBySKU (0.00s)\n","Out…
    {"Time":"2026-12-20T12:55:50.85626839Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Elapsed":0}
    {"Time":"2026-12-20T12:55:50.856283298Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV"}
    {"Time":"2026-12-20T12:55:50.856303988Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Output":"=== RUN   TestReadCSV\n","OutputType":"frame"}
    {"Time":"2026-12-20T12:55:50.856450161Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Output":"--- PASS: TestReadCSV (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-20T12:55:50.85648109Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Elapsed":0}
    {"Time":"2026-12-20T12:55:50.856504564Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader"}
    {"Time":"2026-12-20T12:55:50.856519152Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Output":"=== RUN   TestReadCSVRejectsWrongHeader…
    {"Time":"2026-12-20T12:55:50.856538875Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Output":"--- PASS: TestReadCSVRejectsWrongHeader…
    {"Time":"2026-12-20T12:55:50.856705111Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Elapsed":0}
    {"Time":"2026-12-20T12:55:50.856860707Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Output":"PASS\n","OutputType":"frame"}
    {"Time":"2026-12-20T12:55:50.857402136Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Output":"ok  \texample.com/stockroom/internal/inventory\t0.028s\n"}
    {"Time":"2026-12-20T12:55:50.857453254Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Elapsed":0.029}
    {"Time":"2026-12-20T12:55:51.111744603Z","Action":"start","Package":"example.com/stockroom/internal/supplier"}
    {"Time":"2026-12-20T12:55:51.12222839Z","Action":"run","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier"}
    {"Time":"2026-12-20T12:55:51.122302952Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"=== RUN   TestFetchFromBusySupplier\n","Outp…
    {"Time":"2026-12-20T12:55:51.122353478Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"    supplier_test.go:34: gave up after 3 att…
    {"Time":"2026-12-20T12:55:51.122742327Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"--- FAIL: TestFetchFromBusySupplier (0.00s)\…
    {"Time":"2026-12-20T12:55:51.122843239Z","Action":"fail","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Elapsed":0}
    {"Time":"2026-12-20T12:55:51.122998274Z","Action":"run","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors"}
    {"Time":"2026-12-20T12:55:51.123147057Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Output":"=== RUN   TestFetchDoesNotRetryPe…
    {"Time":"2026-12-20T12:55:51.123196912Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Output":"--- PASS: TestFetchDoesNotRetryPe…
    {"Time":"2026-12-20T12:55:51.12324857Z","Action":"pass","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Elapsed":0}
    {"Time":"2026-12-20T12:55:51.123454061Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Output":"FAIL\n","OutputType":"frame"}
    {"Time":"2026-12-20T12:55:51.124208355Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Output":"FAIL\texample.com/stockroom/internal/supplier\t0.012s\n","OutputType":"frame"}
    {"Time":"2026-12-20T12:55:51.124247279Z","Action":"fail","Package":"example.com/stockroom/internal/supplier","Elapsed":0.013}
