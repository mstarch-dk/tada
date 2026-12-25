# ADR-0046: A person can approve a change in spite of four gates

- **Status:** Proposed
- **Date:** 2026-12-25
- **Deciders:** Martin Starch, who chose the three main points in the plan of 21.32 [Approving in spite of a gate]

## Context

All nine gates of a bug fix had a veto that nobody could lift. [ADR-0023](0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md) said so: "There is no exception to a gate." After three tries the work of the agent was left, although it may be right. The owner said on 2026-12-25 that gates should generally not act as veto players, because it is hard to foresee what a task needs. A first step let a gate only warn ([ADR-0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md)).

A warning suits a rule of thumb. It does not suit a finding that the agent can repair, because it does not send the agent back. On the replay set, `test_integrity` without a plan stopped 2 of 8 right patches and none of the 5 wrong ones. So a gate can be useful and still be wrong about a change.

## Decision

**A gate blocks for good only if a yes would be unsafe, or if nothing could be judged without it. For the others, the agent repairs first. After its last try, a person can approve in spite of them, with a reason that is stored and shown.**

| Gate | After the last try | Why |
| --- | --- | --- |
| `changed_files` | Blocks | Protected files decide how work is judged, and [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md) refuses some types. All other gates need it |
| `secrets` | Blocks | A pull request makes a secret public, and nothing takes that back |
| `dependencies` | Blocks | The code of a package runs in CI on GitHub before anybody merges |
| `build` | Blocks | Without it, no test says anything, and staging would be broken for the next runs |
| `tests` | Blocks | The same. An unstable test can go on the quarantine list |
| `lint` | A person can approve | A matter of style in most cases, and visible in the difference |
| `test_integrity` | A person can approve | A tool cannot tell a better test from a weaker one |
| `existing_tests` | A person can approve | The old behaviour may be what had to change |
| `reproduction` | A person can approve | Some faults cannot be shown by a test that fails each time |

*Note 2026-12-25, 21.23 [General pipeline]: `unchanged_tests`, which is only for a refactoring, is a fifth gate that a person can accept, for the reason of `test_integrity`. The list of those that block for good is the same.*

*Note 2026-12-25, decided by the owner for 21.23 [General pipeline]: a person can also approve in spite of a finding of the reviewer that blocks, or when no reviewer has looked, by the rules below. The approval names `reviewer:blocked` or `reviewer:missing` in the same list. The pull request says so without the text of the finding.*

1. **None of the nine only warns.** Whoever wants that for `lint` can set it in the definition.
2. **The last try runs all gates** that still can run, so that the person knows what else is wrong. The same holds when the gates judge again because staging moved, as the agent does not work after that. If one of the first five fails, nobody can approve.
3. **It is the approval that exists,** in the mode `manual` of [ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md), and no second stop. It names each open gate and needs a reason. Another list than the current one is refused.
4. **Only a person with the role approver and a login of the last hour can do it.** An agent has no way to ask for it and is not told. An assistant can show the page and not decide.
5. **It counts for one tree.** It changes no gate and is no example for the next change.
6. **The result stays `failed`.** The approval, the audit log, the page and the pull request have the gates and the reason. The pull request can be public, so tada refuses a reason with a known form of a secret, and writes it as plain text that mentions nobody and closes nothing.
7. **The five that block cannot be loosened in a definition.** The code refuses it.
8. **An outdated test can be removed,** although `tests` blocks for good. A test of `main` need not report if all of this is true. The owner accepted these limits on 2026-12-25:
   - The plan names exactly this test, by the rule of [ADR-0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md): with an acceptance criterion that the item has, and never in a refactoring.
   - The test is gone from the code. One that is skipped, has a new name, moved, or is there and does not report still fails.
   - No other test can have its name in the report.
9. **A linter that fails on `main` no longer stops all runs.** tada then says that it cannot tell new findings from old ones.

## Consequences

- Work that is right and unusual is no longer lost after three tries.
- A change can reach the product although a test was weakened. A person has said why, and the merge on GitHub is a second look.
- A change with open gates waits in staging, and later runs build on it, as on every change that waits. It builds, and its own tests pass.
- The last try can take longer, because the slow gates also run after a failed `test_integrity`: about 22 minutes on market-radar, an estimate of ADR-0023.
- CI on GitHub can fail for the same linter. An approval in tada does not change that.
- **Two limits stay.** A package manager that tada cannot read needs a reader. A package with a known vulnerability has no exception, also when the fault does not matter here.
- **A removed test can have shown something that still matters.** Nobody checks whether the criterion asks for its removal. The approver sees it first, with the criterion and the reason of the agent.
- **A test with a new name and another content** looks like a removed one and a new one. tada finds a new name only if the test still does all that it did.
- **The last test of a command cannot be removed** where its tool calls it an error to have none, as pytest does.
- `tada outcomes` counts for each gate how often it was open, approved and rejected.
- Changed diagrams: [pipeline.md](../architecture/pipeline.md) and [promotion.md](../architecture/promotion.md).

## Alternatives considered

- **These four gates only warn.** The least to build, and no reason is needed. But the agent would not repair what it can, and a weakened test would go on like a long change.
- **A person can approve in spite of every gate.** The simplest rule. But one careless click could publish a secret or let an agent change its own checks.
- **A new outcome, such as `overridden`.** The results would then depend on a later decision. They are facts about a tree, and services cannot change them.
- **A list of exceptions for each repository.** Good for something that repeats, as the quarantine list is. Here each case is another one.
- **Wait before staging for a yes, and approve again later.** Two stops for one change.
- **A model decides about the exception.** It can be talked round (T01), and it would judge its own kind of work.

## Revisit trigger

- A gate was approved in more than half of at least ten cases in which it was open. Then it should only warn, or its rule is wrong.
- A change that was approved in spite of a gate is reverted for the reason that the gate gave.
- People often take over work that one of the five blocking gates stopped, and it was right.
