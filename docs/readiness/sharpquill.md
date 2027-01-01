# Readiness of sharpquill

Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).

**Verdict: ready.**

| | |
| --- | --- |
| Repository | `https://github.com/mstarch-dk/sharpquill` |
| Commit | `811e798fda491ada1b98a5ca325b2ab3fdb7a181` of 2026-12-01 |
| Snapshot | `sha256:d84eb83c32253dde531b66c57ebf7918c2b3284d7c23ce4444796176c1b43975` |
| Measured | 2027-01-01, rounds: 3, each in a new sandbox without package sources, `runsc` |
| Limits | 4 CPUs, 1920 MB for processes, 2560 MB for files |
| Date | the real one |
| `AGENTS.md` | Yes |

## Commands

| | Command | Failed | Seconds in each round |
| --- | --- | --- | --- |
| start | Sandbox, dependencies and checkout | – | 33.7, 24.3, 19.3 |
| build | `dotnet build src/backend/SharpQuill.sln` | 0 of 3 | 63.3, 62.5, 62.6 |
| build | `npm --prefix src/frontend/web run build` | 0 of 3 | 24.0, 25.1, 26.8 |
| build | `npm --prefix src/frontend/admin run build` | 0 of 3 | 17.5, 40.4, 21.5 |
| lint | `npm --prefix src/frontend/web run lint` | 0 of 3 | 7.1, 20.4, 10.1 |
| lint | `npm --prefix src/frontend/web run typecheck` | 0 of 3 | 20.9, 46.3, 19.2 |
| lint | `npm --prefix src/frontend/admin run lint` | 0 of 3 | 9.4, 37.2, 11.4 |
| lint | `npm --prefix src/frontend/admin run typecheck` | 0 of 3 | 23.4, 88.0, 25.1 |
| test | `dotnet test src/backend/SharpQuill.sln --logger trx --results-directory "$RESULTS"` | 0 of 3 | 121.4, 181.7, 114.8 |
| test | `cd src/frontend/web && npx vitest run --reporter=junit --outputFile="$RESULTS"` | 0 of 3 | 17.7, 17.3, 18.8 |
| test | `cd src/frontend/admin && npx vitest run --reporter=junit --outputFile="$RESULTS"` | 0 of 3 | 21.2, 21.3, 23.1 |

## Tests

1172 tests, of which 0 were skipped in the first round.

- **Fail in every round:** none
- **Flaky:** none

## Secrets that CI can reach

- **Secrets of CI:** none
- **Secrets in the git history:** none
- **In the git history, and harmless in the judgement of the owner of tada:** 1
  - `generic-api-key in src/backend/api.Tests/Services/JwtSecretValidationTests.cs, line 14, commit 4a1845491b4a: a made-up key in a unit test`
- **Rights of the CI token to write:** none
- **Only in workflows that no branch or pull request of tada can start:** 1
  - `packages: write in .github/workflows/publish-images.yml`

## Required checks on the git host

A change that passes here can still fail there. What tada does not check:

| Check | Not covered |
| --- | --- |
| `Frontend admin` | The minimum of coverage: 64% of the lines and 73% of the branches |
| `Frontend web` | The minimum of coverage: 62% of the lines and 64% of the branches |
| `Security scans` | Critical advisories for packages that are already in use |
| `Test Backend` | The minimum of coverage: 94% of the lines and 79% of the branches |
