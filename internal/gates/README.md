# internal/gates

Decides whether the commit of an agent is good enough for a person to look at, in tada (Think, Architect, Develop, Assure). Which gates there are, and why, is in [ADR-0023](../../docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md), the flow in [pipeline.md](../../docs/architecture/pipeline.md#gates-of-phase-1), the threat in [T18](../../docs/threat-model.md#t18-forged-gate-results).

**No workflow uses it yet.** The flow (TASK-12.10 [Fixed bug-fix flow]) will.

## Use it

```go
runner := &gates.Runner{Version: version, Sandboxes: provider, Store: gates.Postgres{Pool: pool, Objects: objects, Bucket: agentrun.Bucket}}

// Before the agent starts, in a step of its own:
_, err := runner.Baseline(ctx, gates.Change{Step: baselineStep, Repository: clone, Base: base, Snapshot: snapshot})

// After each try of the agent, in a step of its own:
report, err := runner.Run(ctx, gates.Change{Step: gatesStep, Repository: clone, Base: base, Commit: commit, Snapshot: snapshot, Pull: pull})
switch report.Decide(try) { // counted from 1
case gates.Continue: // to the approval
case gates.TryAgain: // a new attempt of the agent, with report.Feedback() in its task
case gates.ToPerson: // needs_person
}
```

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
| Skip, delete or rename a test | `tests`: every test of `main` must report, and as well as there |
| End the tests before they run | The same |
| Write a false report | `reproduction`, when it is always good; the exit code, when another test fails and none is known to fail; `existing_tests`, where the files of the tests are those of `main` |
| Loosen a test to hide a defect | `existing_tests` |
| A new test that proves nothing | `reproduction`: it must fail on the old code |
| Change CI, the instructions for agents or a file only for the settings of a test tool or linter | `changed_files` |
| Commit `node_modules` or `.venv` in any directory, with changed tools or libraries | `changed_files` |
| Put a pipe or an endless file in the place of the report | `tests`: it is read with a limit on time and size |
| Hide a file with `.gitattributes` | It is protected, and the files are read without it |
| Allow a secret with a comment or a list of exceptions | `secrets` reads neither |

Not caught, but in the diff that a person reads:

- Code of the product that notices a test run and lies.
- Settings in files with other contents, such as `pyproject.toml`, `package.json` or a `Makefile`. The approver gets their names.
- A lie about a failed test in a repository with known failures, because the exit code then says nothing. The approver is told.
- `CREATE TABLE` or cryptography in a file among the tests, which the lists of lines skip.

**An outage of the package mirror looks like a failed build** and costs a try, but only for a change of dependencies in a run that may pull.

## What is stored

| What | Where |
| --- | --- |
| One row per gate: outcome, summary, tree hash, what was not checked | `gate_results` |
| The report: every command with its exit code, time, end of the output and the outcome of each test | One object per step, type `gate_report`. All rows of the step refer to it |
| The tests of `main` | One object per environment and tree, type `test_baseline` |

- **Gates that did not run have no row.** A tree has passed only if each gate in `gates.All` has a row with `passed` for it.
- The scan for secrets stores the place and never the secret. Known forms of secrets are removed from outputs.
- `gate_results` also allows the outcome `error`. Nothing writes it: without a result there is no row.

## The lists

- Protected paths: [definitions/protected-paths](../../definitions/protected-paths/common.txt).
- Refused types: [definitions/refused-files](../../definitions/refused-files/common.yaml), with a file for each repository that needs more. `lines` are regular expressions for added and removed lines outside the tests. Keep them few: each hit ends a run.
- `steering` in [files.go](files.go): files that can change what the gates run, but that supported work changes too. They are named to the approver.

## Tests

```bash
go test ./internal/gates                # without Docker
make gates-test                         # about 5 minutes, on the fixtures
make gates-test RUN=TestNode            # one test
SANDBOX_RUNTIME=runsc make gates-test   # with gVisor
```

**Do not use market-radar for tests of tada.** Its tests are heavy, and one try runs them three times.
