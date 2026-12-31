# ADR-0034: A gate is a check in code and a pass rule in CEL

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2026-12-31, TASK-63.7
- **Deciders:** Martin Starch

## Context

What an agent reports from its own sandbox proves nothing ([T18](../threat-model.md#t18-forged-gate-results)). So tada checks each change itself. It has to be clear which checks there are, who may change when they pass, and how often an agent may try again.

Two facts narrow the choice. In the [baseline](../research/baseline.md#defects-found-in-review), three of twelve patches were wrong although every test passed, so green gates must not look like proof. And the tests of a project can take minutes, so each extra run of them costs.

## Decision

**A check in Go finds facts and gives a typed result. A gate definition names the check and has a rule in CEL, `pass`, that decides from this result alone. An agent gets three tries, and each result says what was not checked.**

```yaml
check: secrets
pass: result.complete && size(result.found) == 0
```

### The gates

| Gate | Wants | Applies to | If it fails |
| --- | --- | --- | --- |
| `changed_files` | No protected path ([ADR-0016](0016-protected-paths-and-dogfooding-rules.md)) or refused work ([ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md)), no link, nothing that replaces an installed package, not too large | All | Blocks |
| `secrets` | No new secret in the changed files | All | Blocks |
| `dependencies` | New packages are known, old enough, and without known flaws ([ADR-0044](0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md)) | All | Blocks |
| `build` | The build commands succeed | All | Blocks |
| `tests` | Every test of `main` reports, none is worse than on `main`, and new ones pass | All | Blocks |
| `lint` | The linters find nothing. One that already fails on `main` does not count | All | A person can accept |
| `test_integrity` | No test of `main` was weakened ([ADR-0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)) | All | A person can accept. Warns where tests cannot be told apart. That is code, so no definition can hide it |
| `existing_tests` | The tests as they are on `main` pass with the new code | All | A person can accept |
| `reproduction` | A new test fails on the old code | Bug fix | A person can accept |
| `unchanged_tests` | No test of `main` changed | Refactoring | A person can accept |
| `criteria` | Each acceptance criterion has a test that passed | Item with criteria | Warns |
| `changed_lines` | At most 400 changed lines | Small feature | Warns |
| `only_tests` | Only tests changed | Test addition | Warns |

[ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) decides which work needs which gate, and [ADR-0046](0046-what-a-person-can-approve.md) which gates a person can accept.

### How a gate is defined

1. **The rule decides, the check explains.** The words of a check never change the outcome. If a rule allows something that the check complains about, the approver reads it under "not checked".
2. **A wrong rule is found when it is loaded.** It is compiled against the type of the result. A rule that fails while it runs is an error of tada and not of the change.
3. **A rule sees no output of a command,** because an agent could write there what the rule looks for.
4. **The evidence is enough to decide again:** rule, typed result, commands and tree hash are kept.
5. **`when` says whether the gate applies.** It sees the type of work, whether there are criteria, the types in the plan and numbers of changed paths, and no result. Without it, the gate always applies.
6. **`on_failure` says what a failure means.** Without it, the gate blocks. `person` blocks until the last try, and then a person can accept it. `warn` lets the change go on, and the reviewer and the approver see it. That is for rules of thumb, where a tool cannot know what the task needs. The code refuses a definition that loosens one of the five that block.
7. **A pipeline chooses the gates and their stages.** A slow stage runs only if those before it passed.

### How they judge

1. **Failures of `main` are recorded before the agent starts.** A known failure may happen again, but may not be skipped or removed. If `main` does not build, there is no run.
2. **The names of the tests of `main` decide, not the report.** A test that is missing is a failure, and so is a command that fails without a failed test.
3. **After a failure the agent tries again,** with the output. After the third try, a person takes over. A protected path or refused work goes to a person at once. **Tests that only reached their time limit gave no verdict:** tada repeats the gates once in a run by itself, and again when the agent finds nothing to repair, which uses up a try. A test that failed is never repeated on the same change.
4. **A failure of a sandbox is not a try.** When code reaches the limit on memory or processes, that is a failed gate.

### Quarantine

A test of `main` that is unstable can be on a list, and then its failure lets the change go on. The gate ends as `quarantined`, and the approver sees the name and the reason. That is code, so no definition can hide it.

- **The list is in [definitions/quarantine](../../definitions/quarantine/README.md),** one file for each repository. It is a protected path, and the repository that an agent works on does not contain it.
- **It covers only the failure of a test that `main` has,** by its exact name. If the test is missing or skipped, the gate fails as before.

## Consequences

- **A new gate** is a type for its result, a check in the registry of [internal/gates](../../internal/gates/README.md#add-a-gate), and a definition.
- **The approver always reads first that no gate says whether the change is right.**
- **A weak rule is valid.** `pass: "true"` compiles. Definitions are protected paths, so the owner sees such a change.
- **The tests of a project run three times in a good try.** For market-radar, that is about 22 minutes, estimated and not measured.
- **A new test must work with the old code.** If it calls a new function in Go, its whole package does not compile there. The agent is told.
- **An agent can break what a listed test covers** without being stopped. The entries have no end date, so the list should stay short.
- **A determined liar can still win** with code in the product that notices a test run. It is visible in the difference ([how a liar is caught](../../internal/gates/README.md#how-a-liar-is-caught)).

## Alternatives considered

- **Rules in Go.** No dependency. But each threshold needs a release, and an evaluation cannot compare two rules side by side.
- **Rego (Open Policy Agent).** Stronger, with its own tests and modules. It is a language to learn for rules of one line, and has no types of ours to check against.
- **Only build, tests, lint and secret scan.** A third of the time. It misses a weakened test, and a fix whose test proves nothing.
- **Run only the changed test files in the last gates.** Saves most of the time, but needs a second command for each kind of test in every specification. The first thing to do if the time hurts.
- **One try, or more than three.** With one, a linter error would end a good run. An agent that failed three times mostly repeats itself, and a person can start a new run.
- **The quarantine list in the judged repository.** Its developers could keep it, but an agent could excuse its own failure.
- **Leave out listed tests, or repeat a failed one.** Both hide a defect that shows only sometimes.

## Revisit trigger

- A gate needs the results of another gate in its rule.
- A try takes more than 30 minutes, or the third try almost never helps.
- A defect gets through that a gate should have caught.
- A quarantine list has more than ten tests or an entry older than three months.
