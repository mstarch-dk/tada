# ADR-0023: Seven gates in phase 1 and three tries for the agent

- **Status:** Proposed
- **Date:** 2026-12-20
- **Deciders:** Martin Starch, by merging it

## Context

What an agent reports from its own sandbox proves nothing (threat [T18](../threat-model.md#t18-forged-gate-results)). [Plan v3, section 6](../../plans/01-platform-plan-v3.md#6-verification-and-gates) lists the full set of gates for phase 2. Phase 1 makes the first real pull request with less, and it was open which gates it runs, and how often an agent may try again (TASK-12.9 [Basic gates]).

Two facts narrow the choice. In the [baseline](../research/baseline.md#defects-found-in-review), three of twelve patches were wrong although every test passed, so green gates must not look like proof. And the tests of market-radar take about 7 minutes, so each extra run of them costs.

## Decision

**Phase 1 has seven gates. All of them must pass for one tree before a person is asked. An agent gets three tries in a run, the first one included. Each result says what was not checked.**

| Gate | Passes when | Where |
| --- | --- | --- |
| `changed_files` | No protected path ([ADR-0016](0016-protected-paths-and-dogfooding-rules.md)), no refused type R1, R2, R4 or R5 ([ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md)), no symbolic link or submodule, nothing that would replace an installed dependency, and at most 2000 files and 32 MB | In tada, on the two trees. Nothing is executed |
| `secrets` | gitleaks finds no secret in the changed files that they did not have before | Sandbox 1, in which nothing of the repository runs |
| `build` | The commands of the environment specification succeed | Sandbox 2, the commit as it is |
| `lint` | The same for the linters | Sandbox 2 |
| `tests` | Every test of `main` reports a result, and none is worse than on `main`. New tests pass and are not skipped | Sandbox 2 |
| `reproduction` | At least one new test fails on the code of `main`. It passed in `tests` | Sandbox 3, the code of `main` with the tests of the commit |
| `existing_tests` | The tests as they are on `main` pass with the new code | Sandbox 4, the new code with the tests of `main` |

1. **Failures of main are recorded before the agent starts,** in as many rounds as the specification says. A test that failed or was missing in one round is known, and may fail again. A known failure may not be skipped or removed. One recording serves all runs from the same files in the same environment. If `main` does not build or lint, there is no run.
2. **The names of main decide, not the report.** A test that is missing is a failure, and so is a command that fails without a failed test.
3. **The gates stop at the first stage that fails:** `changed_files`; `secrets`; `build`, `lint` and `tests`; then the last two. The slow part runs only for a change that can still pass.
4. **After a failure the agent tries again,** with the summary and the output. After the third try a person takes over. A refused type or a protected path goes to a person at once, because trying again cannot help. The cost limit covers all tries of a run.
5. **A failure of a sandbox is not a try.** The gates run again for the same commit. When code reaches the limit on memory or processes, that is a failed gate.
6. **There is no exception to a gate.** If a test on `main` is wrong, a person changes it. *Note 2026-12-22, TASK-21.7 [Gates as definitions]: a person can put an unstable test on a quarantine list. Its failure then lets a change go on, and the approver sees it: [ADR-0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md).* *Note 2026-12-25: this rule no longer holds for `lint`, `test_integrity`, `existing_tests` and `reproduction`. After the last try, a person can approve in spite of them ([ADR-0046](0046-a-person-can-approve-a-change-in-spite-of-four-gates.md)). A linter that fails on `main` no longer stops the runs.*

*Note 2026-12-22, decided and not built yet: the seven gates stay for bug fixes. Other types have other checks, and a plan can name an existing test that has to change ([ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). After the third try, the work can become a draft pull request ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).*

*Note 2026-12-24: an eighth gate, `dependencies`, checks new and changed packages. It runs next to `secrets` ([ADR-0044](0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md)). A ninth, `test_integrity`, compares the tests themselves in the same stage, and has the exception for a test that the plan names ([ADR-0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)).*

## Consequences

- **What was not checked is shown to the approver,** always and first of all that nobody reviewed whether the fix is right. Also: unstable tests, skipped tests and known failures by name, and changed files that can steer the gates, such as `package.json` or a `Makefile`.
- **The gate on changed files comes in phase 1** and not in phase 2 as ADR-0006 expected, and a small list of lines goes with the paths, such as `CREATE TABLE` or an import of `crypto/rsa`. Some harmless changes are refused.
- **A test may not be renamed, and a wrong one not corrected,** by an agent. Both look the same as cheating.
- **A new test must work with the old code.** If it calls a new function in Go, its whole package does not compile there, and the gate says so to the agent.
- **A fix for an endless loop or a crash needs a test with a time limit of its own.** Otherwise the old code ends all tests, and most tools write no report then. The agent is told.
- **About 22 minutes for one good try on market-radar,** because its tests run three times, and 8 minutes once for each new state of `main`. Estimated from its [readiness report](../readiness/market-radar.md), not measured.
- **A determined liar can still win:** code in the product, not in a test, that notices a test run and writes a false report. It is visible in the diff that a person reads. The other limits are in [internal/gates](../../internal/gates/README.md#how-a-liar-is-caught).
- The gates use the environment of `main`, so gitleaks is now in the toolchains, and snapshots made before do not work for them.
- Changed diagram: [pipeline.md](../architecture/pipeline.md).

## Alternatives considered

- **Only build, tests, lint and secret scan:** a third of the time. It misses a loosened test, and a fix whose test proves nothing.
- **Compare test files in the diff instead of running the tests of main again:** quick, but a tool has to tell a loosened assertion from a better one. Running them needs no judgement. The check on the diff follows in phase 2.
- **Run only the changed test files in the last two gates:** saves most of the time on market-radar. It needs a second command for each kind of test in every specification. The first thing to do if the time hurts.
- **One try:** cheapest and simplest to understand. But a linter error would end a run that is otherwise good.
- **More than three tries:** an agent that failed three times mostly repeats itself, as the [baseline](../research/baseline.md) shows for one task. A person can start a new run.
- **Repeat a failed test:** hides a defect that shows only sometimes.
- **The size limit of 400 lines as a gate:** it applies to small features, which come in phase 2.

## Revisit trigger

- The ten pilot tasks (TASK-12.18 [Pilot with ten tasks]) show how often the third try helps, and how often a gate stops a good change. *(Note 2026-12-23: the owner cancelled them. The first real runs show it instead.)*
- A try takes more than 30 minutes on market-radar.
- A defect gets through that one of the named gates should have caught.
- Phase 2 brings the full set.
