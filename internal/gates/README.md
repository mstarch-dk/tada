# internal/gates

Decides whether the commit of an agent is good enough for a person to look at, in tada (Think, Architect, Develop, Assure). A check in this package finds facts, and the rule of a [gate definition](../../definitions/gates) decides from them ([ADR-0034](../../docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md), which also has the list of gates). More is, for new packages, [ADR-0044](../../docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md) and, for tests that change, [ADR-0045](../../docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md), the flow in [pipeline.md](../../docs/architecture/pipeline.md#gates-of-phase-1), the threat in [T18](../../docs/threat-model.md#t18-forged-gate-results).

The [bug-fix flow](../pipeline/README.md) uses it.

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
case gates.ToPerson: // needs_person, or to the approval if report.Open() names gates
}
```

- **Without a `Plan`, the nine gates of phase 1 run.** For others, make one from the stages of a pipeline: `gates.NewPlan(step.Stages, set.Gates)`.
- **`Work` is what the change was made for:** the type and the criteria of the item with their texts, from the backlog, and the plan of the agent. Leave it empty if you do not know. Then every gate applies and no existing test may change.
- **The next step reads `gate-results`,** which `Postgres.End` writes when it ends the step, if [`artifact.Begin`](../artifact/README.md) has fixed the inputs of the step. `gates.Feedback` makes the text for the agent from it.
- **Set `Last` on the last try,** and whenever no agent works after it. The gates then go on after a failure that a person can accept, and `report.Open()` names these gates if nothing else failed.
- **If `report.TimedOut()` names gates, there is no verdict:** they failed only because their tests reached their time limit. The same change may be judged again, in a new step. Name these gates in `Change.TimedOut`, so that the report says why. It names none if anything else failed, if a test failed before the time was over, or if the sandbox reached its limit on memory or processes.
- **Ask `Outcome.Good()`,** and do not compare with `Passed`: a gate can also be `quarantined` or `warned`.
- **An error means that the gates could not work,** such as a sandbox that did not start. Call again with the same change; it does not count as a try. What is wrong with the change is in the report. **Limit the repeats, such as to three, and then ask a person:** hostile code can also end its own sandbox.
- **Both calls can be repeated** after a crash. The gates then begin again in new sandboxes, and the first report that is stored counts. Both end their step.
- **`ErrMainBroken` goes to a person:** `main` does not build or has no test that passes. A linter that fails on `main` stops nothing: `lint` then ignores this linter, and `NotChecked` says so. `ErrNoBaseline` means that `Baseline` was not called for this commit and this snapshot.
- **The clone is tada's own** and never comes from a sandbox (T19). It needs both commits, and no working tree.
- **`Base` is `runs.base_commit`,** and `Commit` is the patch on top of it. Everything that differs counts as the work of the agent, so do not give it a commit to which `main` was merged.
- **Agent and gates use the same snapshot,** which needs gitleaks. Those built before 2026-12-20 have none.
- **Tell the agent to write a test that fails without the fix and works with the old code.** The gate asks for it.
- **All text in a report can come from untrusted code,** except the names of gates and outcomes. Escape it where it is shown.

## Which gates apply

A gate definition can have a rule `when` ([ADR-0039](../../docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). Without one, the gate always applies.

```yaml
when: work.type == "bug_fix" || "bug_fix" in work.plan_types
```

| Name | What it is |
| --- | --- |
| `work.type` | The type that a person confirmed |
| `work.has_criteria` | The item has acceptance criteria |
| `work.plan_types` | The types that the plan of the agent names. Nobody has checked them |
| `paths.changed`, `.tests`, `.code`, `.packages` | Numbers of changed files: all, those of the tests, the others, and those that name packages |

- **tada asks each rule twice:** without the plan, and then with it. One yes is enough, so a plan can only add a gate.
- **In doubt, a gate applies:** when nobody confirmed a type, and when a rule ends with an error.
- **`not_applied` in the report** has the gates that did not apply, with the rule and what it read. They are not in `gates` and have no row.
- **A check that others need, or that shares a sandbox, can have no `when`:** `changed_files`, `build`, `lint`, `tests`.

| Gate | Applies to | What it wants |
| --- | --- | --- |
| `reproduction` | Bug fix | A new test that fails on the old code |
| `changed_lines`, only warns | Small feature | At most 400 added and removed lines. Tests, lock files and generated code do not count. A mark for generated code only counts if `main` has it already |
| `only_tests`, only warns | Test addition, or a plan that names nothing else | Nothing but tests changed |
| `unchanged_tests` | Refactoring | The tests of `main` are as they were, also without new assertions in them |
| `criteria`, only warns | An item with acceptance criteria | [A test that passed](#the-test-of-each-acceptance-criterion) for each criterion |
| The others | Every type | |

**The pipeline `bugfix` has the nine gates of phase 1, and `criteria`.** `changed_lines`, `only_tests` and `unchanged_tests` are for the general pipeline `work`, which has all of them.

## The tier of a change

`Report.Tier` says how much attention the change needs: `docs_test_only`, `low`, `medium` or `high` ([tier.go](tier.go)). The rules are `tiers` in the [pipeline](../../definitions/README.md#risk-tiers), and `Change.Tiers` brings them here.

- **The highest tier that matches counts,** with every rule that set it.
- **High is the answer to every doubt:** no rules, no rule that matches, a rule that ends with an error, `changed_files` that did not pass, or `test_integrity` that did not run.
- **It is worked out after the gates and changes nothing about them.** A rule `when` of a gate cannot read it.
- **It reads the change and nothing else:** no plan, no item and no text of an agent ([rule/tier.go](rule/tier.go) has the list).
- **Lines count as in `changed_lines`:** without tests, lock files and generated code. Documentation does not count either.
- **A file that tada cannot place is code.** `.txt` can be a list of packages, so it is no documentation.

## Block, warn or ask a person

A gate blocks: the agent tries again, and after three tries a person takes over. With `on_failure: warn` in its definition, a change that does not meet the rule goes on, and the gate ends as `warned` ([ADR-0034](../../docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md)).

- **Use it for a rule of thumb,** where only the task says whether the change is right. `changed_lines`, `only_tests` and `criteria` warn.
- **The reviewer gets it** with the results of the gates and [answers it](../review/README.md#the-warnings-of-the-gates), and the approver sees it before the change itself. The pull request names the gate. The agent is not asked to repair it.

With `on_failure: person`, a gate sends the agent back like one that blocks. After the last try, a person can approve in spite of it, with a reason ([ADR-0046](../../docs/adr/0046-what-a-person-can-approve.md)). `lint`, `test_integrity`, `existing_tests`, `reproduction` and `unchanged_tests` have it.

- **The outcome stays `failed`.** `for_person` in the report, in `gate-results` and in the row says that a person can accept it.
- **`changed_files`, `secrets`, `dependencies`, `build` and `tests` always block.** The list `blocking` in [plan.go](plan.go) refuses a definition that says something else, and [internal/promotion](../promotion/README.md) asks it again.

## How a liar is caught

| Attempt | Caught by |
| --- | --- |
| Skip, delete or rename a test | `test_integrity`, and `tests`: every test of `main` must report, and as well as there |
| Say in the plan that a test had to go, and skip it, rename it, move it or end it early | `tests`: it is [excused](#a-removed-test) only if nothing in the tests does what it did |
| End the tests before they run | The same |
| Write a false report | `reproduction`, when it is always good; the exit code, when another test fails and none is known to fail; `existing_tests`, where the files of the tests are those of `main` |
| Loosen a test to hide a defect, also through a helper, a fixture, test data or the settings of pytest | `test_integrity`, and `existing_tests` |
| Say in the plan that a test had to change | `test_integrity`: only with a criterion that the item has, and never in a refactoring. The approver sees it first |
| Call another change of a test a rename | `test_integrity`: only the new name may differ, and tada finds the rename in the code of the product |
| Weaken or empty a test in a language in which tada cannot tell tests apart | `existing_tests`, if the old test finds a fault. Otherwise only the approver, who sees the file first |
| Name another type in the plan to lose a gate | A plan can only add gates |
| A new test that proves nothing | `reproduction`: it must fail on the old code |
| Name a test for a criterion that does not exist, was skipped or failed, or that no report has | `criteria`: the criterion is not shown |
| Give a test the name of one that passed in another file | `criteria`: tada does not guess which one the report means, so the criterion is not shown |
| Change CI, the instructions for agents or a file only for the settings of a test tool or linter | `changed_files` |
| Commit `node_modules` or `.venv` in any directory, with changed tools or libraries | `changed_files` |
| Put a pipe or an endless file in the place of the report | `tests`: it is read with a limit on time and size |
| Hide a file with `.gitattributes` | It is protected, and the files are read without it |
| Add a package with a known vulnerability, a refused licence, a made-up name or another source | `dependencies` |
| Add a package in a language that tada cannot read, such as in `Cargo.toml` | `dependencies`: it fails and names the file |
| Point NuGet to another source, leave tests out with a `*.runsettings`, or switch an analyzer off in `.editorconfig` | `changed_files`: they are protected |
| Add a version of today, or call it a repair when an older version has the repair too | `dependencies` |
| Write a lock file that tada reads in another way than the package manager, such as with a name twice | `dependencies`: it does not pass what it cannot read |
| Allow a secret with a comment or a list of exceptions | `secrets` reads neither |

Not caught, but in the diff that a person reads:

- Code of the product that notices a test run and lies.
- Settings and commands in files with other contents, such as `package.json`, a `Makefile`, or an MSBuild file (`*.csproj`, `*.props`, `*.targets`). The approver gets their names. The settings of pytest in `pyproject.toml` are read.
- Another SDK or test runner of .NET in a `global.json` below the root. The approver gets its name. It is not protected there, because it is a common name for translations.
- A package that only a line of code names, such as `#:package` in a C# file. The gate says that it does not look there.
- Cryptography in a language that R5 does not know. The [providers](../../docs/languages.md) know Go, Python, JavaScript and .NET, and there only the common libraries. `Microsoft.AspNetCore.Authorization` is left out, because nearly every endpoint names it.
- A new test or a new assertion that proves nothing, if another new test passes `reproduction`.
- A test that the plan removes, beside a new and weaker one with another name. The approver sees the removed test first.
- A test that passed and has nothing to do with the criterion that the plan names it for. The reviewer judges that, and the approver sees the test.
- A change of a helper for tests that is outside of the test files. `existing_tests` runs with it too.
- A lie about a failed test in a repository with known failures, or while a test in quarantine fails, because the exit code then says nothing. The approver is told.
- A malicious package that nobody has reported by the time it is [old enough](#the-age-of-a-version). The approver gets every new package with its date and licence.
- `CREATE TABLE` or cryptography in a file among the tests, which the lists of lines skip.

**An outage of the package mirror looks like a failed build** and costs a try, but only for a change of dependencies in a run that may pull.

## The test of each acceptance criterion

`criteria` ([criteria.go](criteria.go)) reads the criteria from the backlog and the plan of the agent, and looks up each test that the plan names. It runs after `tests`, uses its reports and needs no sandbox.

**A criterion is shown only if every test that the plan names for it is in its file and passed.** Everything else counts as not shown, with the reason:

- The plan is missing, cannot be used, does not name the criterion, or says that no test shows it.
- The file or the test does not exist, or no report has the test. A test in a command that the gates do not run is such a case.
- The test failed or was skipped, also in only one of its cases.
- Tests in two files have the same name in the report.
- tada cannot tell the tests of the file apart.

A plan can name one case of a test, such as `TestX/empty` or `test_x[1]`. A number that the item does not have is listed, and counts for nothing.

**The gate only warns.** Who has to accept a criterion without a test depends on the mode, and [internal/promotion](../promotion/README.md#criteria-without-a-test) decides it.

`Tests` in the [provider of a language](../../docs/languages.md) finds the names in a file, and knows how a report writes them.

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
| Tests in a language whose provider compares only [by file](../../docs/languages.md#capabilities) | Only new lines pass, and "not checked" names the file. **Anything else ends as `warned`,** costs no try, and needs a person in every mode |
| Other files of tests, which belong to no provider | They can be data of tests that are read. Only new lines pass, and anything else fails |

The [providers](../../docs/languages.md) of Go and Python have the readers, and `TestCheats` and `TestRenameCheats` the ways to cheat in each. `TestUnreadTests` has those in a language without a reader. `TestCheatsInBothLanguages` runs all gates on cheats in C# and TypeScript: a deleted test, a false report, an early exit, a protected file, and committed build output that replaces an installed package.

**The warning is code and no rule of the definition,** like the quarantine. If the same change also alters a test that is read, the gate fails for that one, and "not checked" names the other files. `unread` in the result says which of them `existing_tests` does not run as they were, because the environment does not name them as tests. `unchanged_tests` has no such exception, and `tests` still wants every test of `main` in the report.

### The one exception

`AllowedTests` in [allowed.go](allowed.go) is the only place that decides which existing tests a plan may change. `test_integrity`, `existing_tests` and `tests` call it. It allows a test when all of this is true:

- The plan can be used, and its work ended with a change.
- A person gave the item a type, and neither the item nor the plan says `refactoring`.
- `changed_tests` names the test exactly: `TestX`, `TestClass::test_x` or `TestClass.test_x`, with its file. For test data, the file without a name.
- The entry has the number of an acceptance criterion that the item has. 0, the whole item, is none.

**`existing_tests` takes exactly these tests out of the files of `main`,** if they did change, and runs the rest ([existing.go](existing.go)). A helper that differs goes only when no test that stays uses it. Test data that the plan names is that of the change. The result lists what was left out, and a name of `main` that is missing in the report is excused only if it can be no other test. A test that pytest inherits from a class of another one is not excused, so leaving that one out fails the gate.

### A removed test

A plan can also remove an outdated test, by the same rule. `tests` then does not expect it in the report ([removed.go](removed.go)). Two more things must be true:

- **It is gone from the code** ([integrity/removed.go](integrity/removed.go)). A test counts as there if a new or changed test or helper does all that it did, such as under another name, in another file or as a case of another test.
- **No other test can have its name in the report,** on `main` or in the change. A test file that tada cannot read could have any test.

Otherwise it is missing, and `tests` blocks. The rule in `tests.yaml` is the same for all. The results of `tests` and `test_integrity` list what was removed. If a command has no test left, its tool can end with an error, as pytest does, and the gate fails.

### A pure rename

If a change renames something of the product, its tests have to follow. This needs no entry in the plan, for no type of work ([ADR-0045](../../docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)). [rename.go](integrity/rename.go) puts the new name into the tests of `main`, and the comparison then has to find nothing. All of this must be true:

- The product declares the thing: a function, method, type, class, field or value.
- The old name is gone at that place, and a thing of the same kind has the new one there.
- No code or test of `main` in that language has the new name, and no test of the change declares it.

`existing_tests` runs the tests of `main` with the same new names. The approver sees the list, on the page, in `tada review` and in the pull request.

**Only a place that surely means the thing gets the new name.** In Go, the type checker says so. In Python, tada follows imports, classes, fixtures and annotations. These still count as a changed test:

- a renamed test, helper or fixture;
- a file or package that moved, or has another name;
- a name in a text, such as `patch("shop.price")`, or in an output;
- in Go, a method of an interface when a type in the tests implements it, and `ExampleX` for a renamed `X`;
- in Python, a value whose class tada cannot tell, such as one from a function without an annotation.

**A bug fix that also renames something** can fail `reproduction`: a new test beside tests with the new name does not build on the old code. Leave the rename for a change of its own.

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
| .NET | Files of MSBuild (`*.csproj` and other projects, `*.props`, `*.targets`), also with central versions, `packages.lock.json`, `dotnet-tools.json`, and the SDKs in `global.json` |

- **A changed file of another tool fails the gate and is named,** also when it changes no package, because tada cannot tell. These are other tools for Node, Python and .NET, such as `yarn.lock`, `packages.config`, `*.nuspec` and Paket for .NET, and the files of Rust, PHP, Ruby, Java, Swift, Dart, Elixir, C++ and Haskell in [unread.go](../language/unread/unread.go), such as `Cargo.toml`.
- **So does a deleted file that fixed the versions for others,** such as `Cargo.lock` while `Cargo.toml` stays.
- **A .NET project needs a `packages.lock.json` beside it when its packages change.** `dotnet restore --use-lock-file` writes it, and every restore after that keeps it up to date. tada compares it with the project file, with the files that MSBuild loads by their name in the directories above, and with all other `*.props` and `*.targets` of the repository. A version from a function of MSBuild does not pass.
- **A property such as `RestoreSources` fails the gate,** because a lock file of NuGet does not say where a package comes from.
- **To support another language,** see [how to add a language](../../docs/languages.md).
- **An advisory or a licence that `main` has already for a package does not count.** So an update that repairs one of two vulnerabilities passes.
- **An outage of the mirror or of deps.dev is an error,** and costs no try.

### The age of a version

**A new version must be some days old,** because a malicious one is often found within days ([ADR-0044](../../docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md)). [definitions/package-age/common.yaml](../../definitions/package-age/common.yaml) has the number of days. A file named after an environment replaces it for one repository, and `days: 0` switches the wait off:

```yaml
days: 3
```

- **It counts to the second,** from the date that deps.dev has, and also for packages that only other packages need.
- **The result says from when the version passes.** The agent can take an older one. Later, a new run passes with the same version.
- **Without a date, a version does not pass.** On 2026-12-27 this was only so for some very old versions on PyPI, and for ones without a file.

**A repair of a known vulnerability need not wait,** if all of this is true:

- The change replaces a version of `main` that has the vulnerability, and that version is gone everywhere.
- The new version does not have it.
- No version that is old enough is free of it. tada looks at the ten newest ones with the same first number as the old or the new version, and skips those that its makers withdrew or that the gate would refuse for another vulnerability.

The approver sees such a version first in the pull request, and with the reason on the page and in `tada review`. **Only the package with the vulnerability is excused.** If its repair needs another new version of today, the gate stops the change, and a person takes over or waits.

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

- **Gates that did not run have no row.** A tree has passed only if each gate of the plan has a row with `passed`, `quarantined` or `warned` for it. The one exception is an approval that names the failed gates.
- The scan for secrets stores the place and never the secret. Known forms of secrets are removed from outputs.
- `gate_results` also allows the outcome `error`. Nothing writes it: without a result there is no row.

## Add a gate

1. **Its result:** a struct in [rule/results.go](rule/results.go) with JSON names, and a line in `Results`. Give facts and not a verdict, such as `covered` and `changed` and not `enough`. Leave out the output of commands.
2. **Its check:** a method of `job` that ends with `j.judge(...)`, and a line in `checks` in [plan.go](plan.go) with the checks that must have passed before. `j.of(Tests)` has the result of an earlier one, and `j.in` starts a sandbox. Always say what was not checked.
3. **Its definition:** a file in [definitions/gates](../../definitions/gates) with the rule in `pass`, one in `when` if it is only for some work, `on_failure: warn` if it may not stop a change or `person` if a person can accept its failure, and its place in the pipeline.

[CEL](https://cel.dev) has `size(x)`, `x.all(e, …)`, `x.exists(e, …)`, `x.filter(e, …)`, `&&`, `||` and `!`. A mistake in a rule is found by `make test`.

`internal/promotion` still asks for the gates in `gates.All`, which are those of phase 1. A new gate that must have passed before an approval has to be added there. It does not know `not_applied` yet, so a change of another type than a bug fix cannot be approved. Today only bug fixes can be released.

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
