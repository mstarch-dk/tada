# Readiness of go-stockroom

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready, with known failures.**

| | |
| --- | --- |
| Repository | `fixture:go-stockroom` |
| Commit | `cca4fbb496c7b3a6539ac7813bb8168538c426e0` of 2026-01-03 |
| Snapshot | `sha256:f39544ecd56b26da4af14dc7dd16a6597ba140759e1b0cb1a22f0a4080f833e9` |
| Measured | 2026-12-20, 4 rounds, each in a new sandbox without package sources, `runsc` |
| Limits | 2 CPUs, 2048 MB for processes, 1024 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 1.0, 1.1, 1.1, 1.0 |
| build | `make build` | 0 of 4 | 0.9, 0.9, 1.3, 0.9 |
| lint | `make lint GOLANGCI_LINT=golangci-lint` | 0 of 4 | 5.0, 4.4, 5.7, 4.6 |
| test | `FLAKY_SEED=${TADA_ROUND:-0} go test -count=1 -json ./... \| tee "$RESULTS"` | 1 of 4 | 1.4, 1.4, 1.5, 1.4 |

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

    {"Time":"2026-12-20T11:58:46.53268982Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU"}
    {"Time":"2026-12-20T11:58:46.532860997Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Output":"=== RUN   TestLowIsOrderedBySKU\n","OutputType"…
    {"Time":"2026-12-20T11:58:46.533194016Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Output":"--- PASS: TestLowIsOrderedBySKU (0.00s)\n","Out…
    {"Time":"2026-12-20T11:58:46.533354665Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestLowIsOrderedBySKU","Elapsed":0}
    {"Time":"2026-12-20T11:58:46.533463972Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV"}
    {"Time":"2026-12-20T11:58:46.533602877Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Output":"=== RUN   TestReadCSV\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.533784438Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Output":"--- PASS: TestReadCSV (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.533944322Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSV","Elapsed":0}
    {"Time":"2026-12-20T11:58:46.534126793Z","Action":"run","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader"}
    {"Time":"2026-12-20T11:58:46.534145209Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Output":"=== RUN   TestReadCSVRejectsWrongHeader…
    {"Time":"2026-12-20T11:58:46.534389619Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Output":"--- PASS: TestReadCSVRejectsWrongHeader…
    {"Time":"2026-12-20T11:58:46.534589754Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Test":"TestReadCSVRejectsWrongHeader","Elapsed":0}
    {"Time":"2026-12-20T11:58:46.534651141Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Output":"PASS\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.534884896Z","Action":"output","Package":"example.com/stockroom/internal/inventory","Output":"ok  \texample.com/stockroom/internal/inventory\t0.017s\n"}
    {"Time":"2026-12-20T11:58:46.534919531Z","Action":"pass","Package":"example.com/stockroom/internal/inventory","Elapsed":0.018}
    {"Time":"2026-12-20T11:58:46.536378987Z","Action":"start","Package":"example.com/stockroom/internal/page"}
    {"Time":"2026-12-20T11:58:46.547878945Z","Action":"run","Package":"example.com/stockroom/internal/page","Test":"TestCount"}
    {"Time":"2026-12-20T11:58:46.548058428Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestCount","Output":"=== RUN   TestCount\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.548223702Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestCount","Output":"--- PASS: TestCount (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.548695289Z","Action":"pass","Package":"example.com/stockroom/internal/page","Test":"TestCount","Elapsed":0}
    {"Time":"2026-12-20T11:58:46.549459593Z","Action":"run","Package":"example.com/stockroom/internal/page","Test":"TestSlice"}
    {"Time":"2026-12-20T11:58:46.549481234Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Output":"=== RUN   TestSlice\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.549601783Z","Action":"output","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Output":"--- PASS: TestSlice (0.00s)\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.549666967Z","Action":"pass","Package":"example.com/stockroom/internal/page","Test":"TestSlice","Elapsed":0}
    {"Time":"2026-12-20T11:58:46.550169713Z","Action":"output","Package":"example.com/stockroom/internal/page","Output":"PASS\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.550566898Z","Action":"output","Package":"example.com/stockroom/internal/page","Output":"ok  \texample.com/stockroom/internal/page\t0.014s\n"}
    {"Time":"2026-12-20T11:58:46.550674393Z","Action":"pass","Package":"example.com/stockroom/internal/page","Elapsed":0.014}
    {"Time":"2026-12-20T11:58:46.780184764Z","Action":"start","Package":"example.com/stockroom/internal/supplier"}
    {"Time":"2026-12-20T11:58:46.78987313Z","Action":"run","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier"}
    {"Time":"2026-12-20T11:58:46.789940518Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"=== RUN   TestFetchFromBusySupplier\n","Outp…
    {"Time":"2026-12-20T11:58:46.789971958Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"    supplier_test.go:34: gave up after 3 att…
    {"Time":"2026-12-20T11:58:46.789990734Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Output":"--- FAIL: TestFetchFromBusySupplier (0.00s)\…
    {"Time":"2026-12-20T11:58:46.790023446Z","Action":"fail","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchFromBusySupplier","Elapsed":0}
    {"Time":"2026-12-20T11:58:46.790086426Z","Action":"run","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors"}
    {"Time":"2026-12-20T11:58:46.790151903Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Output":"=== RUN   TestFetchDoesNotRetryPe…
    {"Time":"2026-12-20T11:58:46.790182682Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Output":"--- PASS: TestFetchDoesNotRetryPe…
    {"Time":"2026-12-20T11:58:46.790202329Z","Action":"pass","Package":"example.com/stockroom/internal/supplier","Test":"TestFetchDoesNotRetryPermanentErrors","Elapsed":0}
    {"Time":"2026-12-20T11:58:46.790211767Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Output":"FAIL\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.790941566Z","Action":"output","Package":"example.com/stockroom/internal/supplier","Output":"FAIL\texample.com/stockroom/internal/supplier\t0.011s\n","OutputType":"frame"}
    {"Time":"2026-12-20T11:58:46.791062646Z","Action":"fail","Package":"example.com/stockroom/internal/supplier","Elapsed":0.011}
