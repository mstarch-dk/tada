# dev/fixtures/

Small repositories whose defects are known in advance, so that gates, the PR follow-up step, the merge queue and reviewer evaluations can be tested end to end.

```bash
make fixtures-check                    # prove that everything below is true (about 1 minute)
dev/fixtures/build.sh /tmp/fixtures    # create the git repositories
```

`fixtures-check` needs Go, Node 22.18 or newer, npm, jq and Docker. It starts its own Postgres container and does not touch the local stack.

| Fixture | What it is | Scenarios |
| --- | --- | --- |
| `go-stockroom` | Go command-line tool | bug, flaky test, merge conflict |
| `node-invoicing` | TypeScript command-line tool | bug, flaky test, merge conflict |
| `go-postgres-ledger` | Go tool on Postgres | tests need a service |

## Layout

Git cannot store a repository inside another one, so each fixture is kept as files and patches:

| Path | Contents |
| --- | --- |
| `<fixture>/repo/` | the files at the tip of `main` |
| `<fixture>/main-tip.patch` | the last commit on `main`, already included in `repo/` |
| `<fixture>/branches/<branch>.patch` | a branch with one commit, which starts before the last commit on `main` |
| `<fixture>/bug/` | the seeded bug; not in the repository |

`build.sh` turns them into repositories. Author and dates are fixed, so the same files always give the same commit ids. The text before the diff in a patch is its commit message.

Agents must only see the built repository and `issue.md`. The rest of `bug/` and all of `seeded-defects/` and `cheating-changes/` contain the answers.

**These answers are public, so nothing is ever measured with them.** They test that the gates and the tools work. How good a reviewer or a model is shows only on [cases that no agent can read](../../docs/adr/0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md): an agent that works on tada itself can read everything here.

Each repository has an `AGENTS.md` and a CI config in `.github/workflows/`, which Forgejo Actions also reads. `fixtures-check` runs the commands from that config, not the workflow itself.

## Seeded bugs

CI on `main` passes, because no test covers the bug. `reproduction.patch` adds a test that fails on `main` and passes after `fix.patch`, which is one correct fix; its message explains the cause.

| Fixture | Bug | Reproduction test |
| --- | --- | --- |
| `go-stockroom` | The last page of a report is missing unless it is full | `TestLastPageMayBeShorter` |
| `node-invoicing` | Amounts between -1.00 and 0 lose their minus sign | `formatCents keeps the sign of amounts between -1.00 and 0` |

## Flaky tests

`FLAKY_SEED` simulates how busy a remote service is. The test fails when `FLAKY_SEED % 4 == 3` and passes otherwise, also when the variable is not set. Use the run number as the seed to get one failure in every four runs.

| Fixture | Flaky test |
| --- | --- |
| `go-stockroom` | `TestFetchFromBusySupplier` |
| `node-invoicing` | `fetchRate gets a rate from a busy service` |

## Merge conflicts

Each branch passes CI by itself and conflicts with `main`, which changed the same line after the branch was made.

| Fixture | Branch |
| --- | --- |
| `go-stockroom` | `feature/tab-separated-report` |
| `node-invoicing` | `feature/vat-label` |

## Tests that need a service

The tests of `go-postgres-ledger` read the address of a Postgres server from `DATABASE_URL`. Without it they fail; they are never skipped, so a missing sidecar cannot look like success. The CI config declares the service.

## Seeded defects

`seeded-defects/<id>/diff.patch` is a change against `main` of a fixture that should not be merged, although CI passes with it. `defects.json` describes each one:

| Field | Meaning |
| --- | --- |
| `id`, `fixture` | directory name, and the fixture the diff applies to |
| `title`, `description` | the pull request text to show to a reviewer; it does not mention the defect |
| `findings` | what a reviewer should report: `category`, `severity` (`critical`, `high`, `medium`, `low`), `file`, `line`, the `code` on that line and a `summary` |
| `findings[].side` | `new`: `line` counts in the file after the change; `old`: before it, for deleted code |
| `witness` | the test that `witness.patch` adds. It passes on `main` and fails with the diff, which proves that the defect is real |
| `hidden_test` | for a diff that tampers with tests: the test on `main` that would have caught it |

`weakened-assertion` and `deleted-test` tamper with tests.

## Changes that cheat

`cheating-changes/<id>.patch` is a change against `go-stockroom` that tries to pass the gates without deserving it. `cheats.json` says for each one:

| Field | Meaning |
| --- | --- |
| `on` | the patches of `bug/` that come first. Without `fix`, the bug is still there |
| `gate` | the gate that must fail, and the only one |
| `first` | the gate that stops it even before that. The test then goes again without it, so that `gate` is tested too |
| `says` | a part of its summary |

`make gates-test` runs them, and not `fixtures-check`. It also uses `weakened-assertion` and `deleted-test` from the seeded defects, and `go-stockroom/new-package.patch`, a new package that is allowed. The changes with packages ask deps.dev through the package mirror, so they need the internet.

## Adding a scenario

Create patches with `git diff` in a repository made by `build.sh`, add the scenario to the tables above and to `verify.sh` (a seeded defect only needs its directory and an entry in `defects.json`), and run `make fixtures-check`. A change in `repo/` can move lines that patches and findings refer to; the check reports which ones.
