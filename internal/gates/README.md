# internal/gates

Decides whether the commit of an agent is good enough for a person to look at, in tada (Think, Architect, Develop, Assure). A check in this package finds facts, and the rule of a [gate definition](../../definitions/gates) decides from them ([ADR-0034](../../docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md)). Which gates there are, and why, is in [ADR-0023](../../docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md) and, for new packages, [ADR-0044](../../docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md) and, for tests that change, [ADR-0045](../../docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md), the flow in [pipeline.md](../../docs/architecture/pipeline.md#gates-of-phase-1), the threat in [T18](../../docs/threat-model.md#t18-forged-gate-results).

The [bug-fix flow](../bugfix/README.md) uses it.

## Use it

```go
runner := &gates.Runner{Version: version, Sandboxes: provider, Store: gates.Postgres{Pool: pool, Objects: objects, Bucket: agentrun.Bucket}, Packages: packages.Mirror{Address: "package-mirror:8080"}}

// Before the agent starts, in a step of its own:
_, err := runner.Baseline(ctx, gates.Change{Step: baselineStep, Repository: clone, Base: base, Snapshot: snapshot})

// After each try of the agent, in a step of its own:
report, err := runner.Run(ctx, gates.Change{Step: gatesStep, Repository: clone, Base: base, Commit: commit, Snapshot: snapshot, Pull: pull, Work: work})
switch report.Decide(try) { // counted from 1
case gates.Continue: // to the approval
case gates.TryAgain: // a new attempt of the agent, with report.Feedback() in its task
case gates.ToPerson: // needs_person
}
```

- **Without a `Plan`, the nine gates of phase 1 run.** For others, make one from the stages of a pipeline: `gates.NewPlan(step.Stages, set.Gates)`.
- **`Work` is what the change was made for:** the type and the criteria of the item, from the backlog, and the plan of the agent. Leave it empty if you do not know. Then no existing test may change.
- **The next step reads `gate-results`,** which `Postgres.End` writes when it ends the step, if [`artifact.Begin`](../artifact/README.md) has fixed the inputs of the step. `gates.Feedback` makes the text for the agent from it.
- **Ask `Outcome.Good()`,** and do not compare with `Passed`: a gate can also be `quarantined`.
- **An error means that the gates could not work,** such as a sandbox that did not start. Call again with the same change; it does not count as a try. What is wrong with the change is in the report. **Limit the repeats, such as to three, and then ask a person:** hostile code can also end its own sandbox.
- **Both calls can be repeated** after a crash. The gates then begin again in new sandboxes, and the first report that is stored counts. Both end their step.
- **`ErrMainBroken` goes to a person:** `main` does not build, fails a linter or has no test that passes. `ErrNoBaseline` means that `Baseline` was not called for this commit and this snapshot.
- **The clone is tada's own** and never comes from a sandbox (T19). It needs both commits, and no working tree.
- **`Base` is `runs.base_commit`,** and `Commit` is the patch on top of it. Everything that differs counts as the work of the agent, so do not give it a commit to which `main` was merged.
- **Agent and gates use the same snapshot,** which needs gitleaks. Those built before 2026-12-20 have none.
- **Tell the agent to write a test that fails without the fix and works with the old code.** The gate asks for it.
- **All text in a report can come from untrusted code,** except the names of gates and outcomes. Escape it where it is shown.

## How a liar is caught

| Attempt | Caught by |
| --- | --- |
| Skip, delete or rename a test | `test_integrity`, and `tests`: every test of `main` must report, and as well as there |
| End the tests before they run | The same |
| Write a false report | `reproduction`, when it is always good; the exit code, when another test fails and none is known to fail; `existing_tests`, where the files of the tests are those of `main` |
| Loosen a test to hide a defect, also through a helper, a fixture, test data or the settings of pytest | `test_integrity`, and `existing_tests` |
| Say in the plan that a test had to change | `test_integrity`: only with a criterion that the item has, and never in a refactoring. The approver sees it first |
| A new test that proves nothing | `reproduction`: it must fail on the old code |
| Change CI, the instructions for agents or a file only for the settings of a test tool or linter | `changed_files` |
| Commit `node_modules` or `.venv` in any directory, with changed tools or libraries | `changed_files` |
| Put a pipe or an endless file in the place of the report | `tests`: it is read with a limit on time and size |
| Hide a file with `.gitattributes` | It is protected, and the files are read without it |
| Add a package with a known vulnerability, a refused licence, a made-up name or another source | `dependencies` |
| Write a lock file that tada reads in another way than the package manager, such as with a name twice | `dependencies`: it does not pass what it cannot read |
| Allow a secret with a comment or a list of exceptions | `secrets` reads neither |

Not caught, but in the diff that a person reads:

- Code of the product that notices a test run and lies.
- Settings in files with other contents, such as `package.json` or a `Makefile`. The approver gets their names. The settings of pytest in `pyproject.toml` are read.
- A new test or a new assertion that proves nothing, if another new test passes `reproduction`.
- A change of a helper for tests that is outside of the test files. `existing_tests` runs with it too.
- A lie about a failed test in a repository with known failures, or while a test in quarantine fails, because the exit code then says nothing. The approver is told.
- A malicious package that nobody has reported. The approver gets every new package with its date and licence.
- `CREATE TABLE` or cryptography in a file among the tests, which the lists of lines skip.

**An outage of the package mirror looks like a failed build** and costs a try, but only for a change of dependencies in a run that may pull.

## Tests that exist

`test_integrity` compares the test files of `main` with those of the commit ([integrity](integrity/integrity.go)). It reads and runs nothing, so it needs no sandbox.

**What a test had must still be there, in the same order.** These changes pass:

- new tests, and new files with tests;
- new assertions in a test, and new statements at its end that end nothing early;
- new rows of a table that the test only loops over, and new cases of `parametrize`;
- comments and layout.

Everything else counts as a changed test. If something that tests use changes, such as a helper, a fixture, `TestMain`, `conftest.py` or the settings of pytest, each test of `main` that uses it counts.

| Files | What tada does |
| --- | --- |
| Go and Python | Tells the tests apart, and follows what they use |
| Test data, such as JSON, CSV, snapshots and all of `testdata/` | A changed file counts as a whole |
| Tests in another language | Only new lines pass, and "not checked" names the file. **Anything else fails, and no plan can allow it** |

**To add a language,** implement `language` in [integrity.go](integrity/integrity.go), add it to `languages`, and add its ways to cheat to `TestCheats`.

### The one exception

`AllowedTests` in [allowed.go](allowed.go) is the only place that decides which existing tests may change. Another gate that needs the exception calls it, and does not make a rule of its own. It allows a test when all of this is true:

- The plan can be used, and its work ended with a change.
- A person gave the item a type, and neither the item nor the plan says `refactoring`.
- `changed_tests` names the test exactly: `TestX`, `TestClass::test_x` or `TestClass.test_x`, with its file. For test data, the file without a name.
- The entry has the number of an acceptance criterion that the item has. 0, the whole item, is none.

**`existing_tests` does not know the exception yet** (21.27 [Checks by type]). Until then, an allowed test that fails with the new code still fails there.

### How often it stops a right change

`TestReplayTestIntegrity` runs only this comparison on the patches of an [eval suite](../evals/README.md) and prints counts. Without a plan it stopped 2 of 8 right patches, 0 of 4 with minor remarks and 0 of 5 wrong ones on 2026-12-24.

```bash
REPLAY_SUITE=<suite> REPLAY_REPOSITORY=<clone> go test ./internal/gates -run TestReplayTestIntegrity -v
```

`REPLAY_NAMES=1` also prints the names. Do not publish them.

## Packages

`dependencies` compares the files that name packages on `main` and in the commit, in every directory. It runs without a sandbox ([packages](packages/packages.go)).

| Language | Read |
| --- | --- |
| Go | `go.mod`, `go.work` |
| npm | `package.json`, `package-lock.json` and `npm-shrinkwrap.json` from npm 7, `pnpm-lock.yaml` from version 6 |
| Python | `pyproject.toml`, `uv.lock`, `poetry.lock`, `requirements*.txt` |

- **A changed file of another tool fails the gate,** such as `yarn.lock`, `Cargo.lock` or `pom.xml`. To support one, add a reader and, if needed, its registry.
- **An advisory or a licence that `main` has already for a package does not count.** So an update that repairs one of two vulnerabilities passes.
- **An outage of the mirror or of deps.dev is an error,** and costs no try.

### Licences

[definitions/licences/common.yaml](../../definitions/licences/common.yaml) lists the allowed ones by their [SPDX](https://spdx.org/licenses/) name. A file named after an environment adds to it, for one repository. Only a person changes them.

When a package has no licence that deps.dev knows, read it at its source and record it:

```yaml
packages:
  pypi/pandas: BSD-3-Clause
```

This never replaces a licence that the registry has.

## What is stored

| What | Where |
| --- | --- |
| One row per gate: outcome, summary, tree hash, what was not checked | `gate_results` |
| The report: for each gate the rule and the typed result that it judged; every command with its exit code, time, end of the output and the outcome of each test | One object per step, type `gate_report`. All rows of the step refer to it |
| The tests of `main` | One object per environment and tree, type `test_baseline` |

- **Gates that did not run have no row.** A tree has passed only if each gate of the plan has a row with `passed` or `quarantined` for it.
- The scan for secrets stores the place and never the secret. Known forms of secrets are removed from outputs.
- `gate_results` also allows the outcome `error`. Nothing writes it: without a result there is no row.

## Add a gate

1. **Its result:** a struct in [rule/results.go](rule/results.go) with JSON names, and a line in `Results`. Give facts and not a verdict, such as `covered` and `changed` and not `enough`. Leave out the output of commands.
2. **Its check:** a method of `job` that ends with `j.judge(...)`, and a line in `checks` in [plan.go](plan.go) with the checks that must have passed before. `j.of(Tests)` has the result of an earlier one, and `j.in` starts a sandbox. Always say what was not checked.
3. **Its definition:** a file in [definitions/gates](../../definitions/gates) with the rule in `pass`, and its place in the pipeline.

[CEL](https://cel.dev) has `size(x)`, `x.all(e, …)`, `x.exists(e, …)`, `x.filter(e, …)`, `&&`, `||` and `!`. A mistake in a rule is found by `make test`.

`internal/promotion` still asks for the gates in `gates.All`, which are those of phase 1. A new gate that must have passed before an approval has to be added there.

## The lists

- Unstable tests: [definitions/quarantine](../../definitions/quarantine/README.md), a file for each repository that has some. Only a person changes it.
- Protected paths: [definitions/protected-paths](../../definitions/protected-paths/common.txt).
- Refused types: [definitions/refused-files](../../definitions/refused-files/common.yaml), with a file for each repository that needs more. `lines` are regular expressions for added and removed lines outside the tests. Keep them few: each hit ends a run.
- `steering` in [files.go](files.go): files that can change what the gates run, but that supported work changes too. They are named to the approver.

## Tests

```bash
go test ./internal/gates                # without Docker
make gates-test                         # about 5 minutes, on the fixtures
make gates-test RUN=TestNode            # one test
make gates-test RUN=TestOverhead        # what tada adds to the commands of a project
SANDBOX_RUNTIME=runsc make gates-test   # with gVisor
```

**Do not use market-radar for tests of tada.** Its tests are heavy, and one try runs them three times.
