# ADR-0045: A gate on the tests themselves, with one exception from the plan

- **Status:** Proposed
- **Date:** 2026-12-24
- **Deciders:** Martin Starch, by merging it

## Context

An agent that cannot make a test pass can change the test (threat [T18](../threat-model.md#t18-forged-gate-results)). The gates `tests` and `existing_tests` find most of this by running code. They say that a test is missing or fails, and not that somebody weakened it. They also cannot allow a change of a test that the item really asks for.

[ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) decided that a plan may name such a test. The plan comes from the agent, so it is not trusted. [ADR-0023](0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md) left the check on the diff for phase 2, because a tool can hardly tell a loosened assertion from a better one.

## Decision

**A ninth gate, `test_integrity`, compares the test files before and after the change. What a test of `main` had must still be there. The only exception is a test that the plan names with an acceptance criterion of the item, and never in a refactoring.**

1. **It passes only what it knows to be harmless:** new tests, new assertions, new rows of a table that is only looped over, new names. It does not judge whether another assertion is better. Everything else counts as a changed test.
2. **What a test uses belongs to it.** If a helper, a fixture, a class, a setting of the test tool or a file with test data changes, each test of `main` that uses it counts as changed. So a renamed fixture or a new skip in `conftest.py` is no way around the gate.
3. **It reads files and runs nothing.** tada reads both versions from git, outside a sandbox. It runs beside `secrets` and `dependencies`, before the slow gates.
4. **Python (pytest) and Go are read.** Another language needs a reader, and no other change.
5. **In a language that tada does not read, only new lines pass,** and the result says that they were not checked. A changed or removed line fails the gate, and the plan cannot allow it, because tada cannot tell which test it belongs to.
6. **One function, `gates.AllowedTests`, decides about the exception.** 21.27 [Checks by type] uses it for `existing_tests`. The type and the criteria come from the backlog and not from the plan. There is no exception when:
   - there is no plan, or tada cannot use it;
   - the item has no type that a person confirmed, or no acceptance criteria;
   - the item *or the plan* says that it is a refactoring;
   - the entry names criterion 0, which means the whole item, or one that the item does not have.
7. **The exception is exact.** The plan names one test in one file. Data that belongs to no single test is named as a file.
8. **Whoever decides sees these tests first,** on the page, in `tada review` and in the pull request, with the criterion and the reason of the agent. tada says that nobody has checked whether the criterion asks for it.

*Note 2026-12-25, decided by the owner and built in 21.27 [Checks by type]: a pure rename is no change of a test, for every type and also for a refactoring, without an entry in the plan. All of this has to be true:*

- *The product declares the thing, and not a test. Renamed tests, helpers and fixtures still count as changed.*
- *Its old name is gone in the product at that place, and a thing of the same kind has the new one there.*
- *No code or test of `main` in that language has the new name anywhere.*
- *With the new name put into the tests of `main`, nothing that they had differs.*

*tada puts the new name only where it can show that the place means this very thing: in Go with the type checker, in Python by following imports, classes and fixtures. Any other place stays as it was, so the test counts as changed. The approver sees the list of renames. A file or package that moved is not covered; the owner has not decided about it.*

*Note 2026-12-25: after the last try of the agent, a person can approve a change in spite of this gate, with a reason ([ADR-0046](0046-a-person-can-approve-a-change-in-spite-of-four-gates.md)). The agent is not told, and its plan opens no more than before.*

*Note 2026-12-25, decided by the owner and built in 21.32 [Approving in spite of a gate]: the same exception now also holds in the gate `tests` for a test that is gone from the code. Before, `tests` failed for every test of `main` without a result, so a plan could change an outdated test and not remove it. The limits are in [ADR-0046](0046-a-person-can-approve-a-change-in-spite-of-four-gates.md).*

## Consequences

- **Some right changes are stopped.** On the replay set, the gate stops 2 of the 8 right patches when there is no plan. Both rewrite an existing test, so a plan would have to name it. It stops none of the 4 with minor remarks, and none of the 5 wrong ones: those faults are in the product and not in a test. Only the analyser ran, without a model.
- **A test may not be tidied up** on the way, and a shared helper not changed. An agent writes a new one beside it.
- **`existing_tests` has the same exception** since 21.27 [Checks by type]: it leaves out a test that the plan names and that did change, and lists it.
- **A criterion can be named that does not ask for the change.** tada checks that it exists. Whether it fits is for the reviewer and for the person who decides.
- **Repositories with tests in TypeScript** can only add lines to a test file, or write new files.
- **Changes that passed the old gates and wait for an approval need a new run,** because promotion asks for all nine.
- Changed with this ADR: T18 in the threat model, [pipeline.md](../architecture/pipeline.md) and a poster.

## Alternatives considered

- **Look for signs of cheating,** such as a removed `assert` or a new `skip`. Short, but each sign that nobody thought of passes.
- **Let a model judge the difference.** It can tell better from worse, but it can be talked round, and costs money for each try. The reviewer does this later, beside the gate.
- **Only compare the names and results of the tests,** as `tests` does. It does not see a weaker assertion.
- **Run Python's own parser.** The exact grammar, but it needs an interpreter for hostile files outside a sandbox. The reader in Go was compared with it on 904 files, without a difference.
- **Pass languages that tada does not read,** with a note. Then a deleted test in TypeScript would depend on the other gates alone, and nobody would notice that this one did nothing.
- **Accept a file in the plan for all tests in it.** One careless entry would open the whole file.

## Revisit trigger

- Good changes often stop here because of a harmless edit.
- A repository has most of its tests in a language without a reader.
- A weakened test got through.
