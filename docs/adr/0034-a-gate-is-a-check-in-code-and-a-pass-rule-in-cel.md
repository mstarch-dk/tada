# ADR-0034: A gate is a check in code and a pass rule in CEL

- **Status:** Proposed
- **Date:** 2026-12-22
- **Deciders:** Martin Starch, by merging it

## Context

The seven gates of [ADR-0023](0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md) were fixed code, and phase 2 adds at least four more. [Plan v3, section 6.1](../../plans/01-platform-plan-v3.md#61-verification-hierarchy-and-gate-set) wants typed results, stored evidence and rules in CEL. It also wants the failure of a test that is known to be unstable to differ from a real one, with a list per repository. [ADR-0030](0030-a-small-definition-language-of-four-kinds-and-seven-steps.md) left both to TASK-21.7 [Gates as definitions].

The seven gates must decide as before.

## Decision

**A check in Go finds facts and gives a typed result. A gate definition names the check and has one expression in CEL, `pass`, that decides from this result alone. A person can list unstable tests of a repository; when one fails, the gate ends as `quarantined`, which lets the change go on and which the approver sees.**

```yaml
check: secrets
pass: result.complete && size(result.found) == 0
```

1. **The rule decides, the check explains.** The check also gives the words for what it found. They never change the outcome. If a rule allows something that the check complains about, the approver reads it under "not checked".
2. **A wrong rule is found when it is loaded.** It is compiled against the type of the result, so an unknown field, a wrong type or an answer that is not true or false refuses the definitions, with file and line. A rule that fails while it runs, such as by dividing by zero, is an error of tada and not of the change.
3. **A rule sees no output of a command.** An agent could write there what the rule looks for. Names of files and tests are visible.
4. **The evidence is enough to decide again.** The report keeps the rule and the typed result of each gate, next to commands, tree hash and what was not checked.
5. **A pipeline chooses the gates and their stages.** A check says which others must have passed in an earlier stage. `build`, `lint` and `tests` share a sandbox and so a stage.

### Quarantine

| Question | Answer |
| --- | --- |
| Where is the list? | [definitions/quarantine](../../definitions/quarantine/README.md), one file for each repository, in tada's own repository |
| Who changes it? | A person, with a reviewed pull request. It is a protected path, and the repository that an agent works on does not contain it |
| What does it cover? | The failure of a test that `main` has, by its exact name |
| What not? | A listed test that is missing or skipped, and a new test with a listed name. Both fail as before |
| Who sees it? | The approver, with name and reason, in `tada review`. The pull request says which gates it was, without names of tests |

That a quarantined failure is marked is code and not a part of the rule, so no definition can hide it.

*Note 2026-12-25: a gate definition can have a second expression, `when`, that says whether the gate applies ([ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). It is compiled like `pass`, but sees the work and numbers of changed paths, and no result. A name in it that is no type of work refuses the definitions. A check that others need, or that shares a sandbox, always applies and can have none.*

*Note 2026-12-25, decided by the owner: a definition can also have `on_failure: warn`. The change then goes on although it does not meet the rule. The gate ends as `warned`, and the reviewer and the approver see it. It is for rules of thumb, about which a tool cannot know what a task needs. Without the field, a gate blocks as before. A check that others need, or that shares a sandbox, can only block. A third value, `person`, blocks until the last try, and then a person can approve in spite of the gate. `changed_files`, `secrets`, `dependencies`, `build` and `tests` can only block ([ADR-0046](0046-a-person-can-approve-a-change-in-spite-of-four-gates.md)).*

## Consequences

- **A new gate** is a type for its result, a check in the registry of [internal/gates](../../internal/gates/README.md#add-a-gate), and a definition. This is how 21.8 [Test integrity], 21.11 [Coverage], 21.12 [Dependencies] and 21.16 [Traceability] plug in. Their thresholds can be in the rule.
- **A weak rule is valid.** `pass: "true"` compiles. Definitions are protected paths, so the owner sees such a change.
- **An agent can break what a listed test covers** without being stopped. The approver is told that the test may have found a real defect. So the list should stay short.
- **A listed test has no end date.** Each entry has a reason and the day it was added. Nobody is reminded.
- **A change of the list needs a new version of tada** until TASK-21.4 [platform-config] delivers definitions.
- Gate definitions now need `pass`. `language` stays 1, because no definition exists outside this repository.
- `gate_results` allows the outcome `quarantined` (migration 00017), and so does version 2 of the schema of the artifact `gate-results`.
- **New dependency:** `cel.dev/cel-go`, the new name of `github.com/google/cel-go`, with `cel.dev/expr`, `antlr4-go/antlr` and `golang.org/x/exp`. It is in every service that uses the gates or their outcomes.
- Changed diagram: [pipeline.md](../architecture/pipeline.md).

## Alternatives considered

- **Rules in Go.** No dependency. But each change of a threshold needs a release, and an evaluation cannot compare two rules side by side.
- **Rego (Open Policy Agent).** Stronger, with its own tests and modules. It is a language of its own to learn for expressions of one line, and has no types of ours to check against.
- **Several rules for each gate, each with its message.** The texts would be in the definition too. They need lists of names, cut and made safe to show, which is code.
- **The list in the repository that is judged.** Close to the tests, and its developers could keep it. An agent could then excuse its own failure, and the list of protected paths would be all that stops it.
- **The list in the database, with a command.** Quicker to change, and it needs a role, an audit event and a screen. Definitions have review and history already.
- **Leave out listed tests.** Then nobody learns that one failed.
- **Repeat a failed test.** Rejected in ADR-0023 already: it hides a defect that shows only sometimes.

## Revisit trigger

- A gate needs the results of another gate in its rule.
- A list has more than ten tests, or an entry is older than three months.
- The list has to change more often than tada is released.
