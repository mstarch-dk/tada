# ADR-0045: A gate on the tests themselves, with one exception from the plan

- **Status:** Accepted
- **Date:** 2026-12-24
- **Changed:** 2026-12-31, TASK-63.7
- **Deciders:** Martin Starch

## Context

An agent that cannot make a test pass can change the test ([T18](../threat-model.md#t18-forged-gate-results)). The gates `tests` and `existing_tests` run code. They say that a test is missing or fails, and not that somebody weakened it. They also cannot allow a change of a test that the item really asks for.

[ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) decided that a plan may name such a test. The plan comes from the agent, so it is not trusted.

## Decision

**The gate `test_integrity` compares the test files before and after the change. What a test of `main` had must still be there. The only exception that an agent can ask for is a test that its plan names with an acceptance criterion of the item, and never in a refactoring.**

1. **It passes only what it knows to be harmless:** new tests, new assertions, new rows of a table that is only looped over. It does not judge whether another assertion is better. Everything else counts as a changed test.
2. **What a test uses belongs to it.** If a helper, a fixture, a setting of the test tool or a file with test data changes, each test of `main` that uses it counts as changed.
3. **It reads files and runs nothing,** outside a sandbox and before the slow gates.
4. **How strict it is depends on what the provider of the language can do** ([ADR-0053](0053-a-core-that-names-no-language-and-a-provider-for-each-ecosystem.md)).
   - **It can tell tests apart:** all of the above applies. A file that it should read and cannot read fails.
   - **It cannot:** only new lines pass, and the result says that nobody checked them. Any other change, or a deleted file, is a warning, because the agent could repair nothing. The approver sees these files first, and the change waits for a person in every mode, also if a reviewer accepted it. No definition can take that away.
   - Test data is judged as before, and so are the other gates for tests.

### The exception from the plan

It holds in `test_integrity`, `existing_tests` and `tests`, and one function decides about it.

- **The plan names one test in one file, with a criterion that the item has.** Type and criteria come from the backlog and not from the plan.
- **There is none** without a usable plan, a confirmed type and criteria, or if the item *or the plan* says that it is a refactoring.
- **An outdated test can be removed this way** if it is really gone from the code. One that is skipped, moved or renamed still fails.
- **Whoever decides sees these tests first,** with the criterion and the reason of the agent. tada says whether a reviewer has looked at it.

### A rename in the product

It is no change of a test, for every type of work, and needs no entry in the plan. tada finds it in the code, so no agent has to be believed. All of this must be true:

- The product declares the thing, and not a test.
- Its old name is gone there, and a thing of the same kind has the new one.
- Nothing on `main` had the new name.
- With the new name put into the tests of `main`, nothing that they had differs.

The approver sees the list. A file or package that moved is not covered.

After the last try, a person can approve in spite of this gate ([ADR-0046](0046-what-a-person-can-approve.md)).

## Consequences

- **Some right changes are stopped.** On the replay set, the gate stopped 2 of the 8 right patches when there was no plan. Both rewrite an existing test, so a plan would have to name it. It stopped none of the 5 wrong ones: those faults are in the product and not in a test.
- **A test may not be tidied up** on the way, and a shared helper not changed. An agent writes a new one beside it.
- **A criterion can be named that does not ask for the change.** Whether it fits is for the reviewer and the person who decides.
- **Where tests cannot be told apart, a weakened test can reach the product** if the old one still passes and the approver overlooks it. Each such change costs a look by a person, and an agent cannot remove or rename a test there.

## Alternatives considered

- **Look for signs of cheating,** such as a removed `assert`. Short, but each sign that nobody thought of passes.
- **Let a model judge the difference.** It can tell better from worse, but it can be talked round, and costs money for each try. The reviewer does this beside the gate.
- **Run the parser of the language itself.** The exact grammar, but it needs an interpreter for hostile files outside a sandbox. The reader in Go gave the same on 904 files.
- **Fail each such change where tests cannot be told apart.** The agent cannot repair it, and no plan can allow it.
- **Pass languages that tada does not read,** with a note. Then nobody would notice that this gate did nothing.
- **Accept a file in the plan for all tests in it.** One careless entry would open the whole file.

## Revisit trigger

- Good changes often stop here because of a harmless edit.
- Most changes of a repository wait for a person because its tests cannot be told apart.
- A weakened test got through.
