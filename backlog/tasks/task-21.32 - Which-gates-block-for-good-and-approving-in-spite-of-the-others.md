---
id: TASK-21.32
title: Which gates block for good, and approving in spite of the others
status: Done
assignee:
  - '@claude'
created_date: '2026-12-25T10:30:19Z'
updated_date: '2026-12-25T14:04:36Z'
field_updated_at:
  status: '2026-12-25T14:04:36.703Z'
  assignee: '2026-12-25T10:42:12.853Z'
  content: '2026-12-25T14:04:36.703Z'
labels:
  - gates
  - phase-2
milestone: m-2
dependencies:
  - TASK-21.27
references:
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - >-
    docs/adr/0042-a-person-can-approve-any-file-and-confirms-what-the-page-did-not-show.md
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
  - docs/threat-model.md
  - https://github.com/mstarch-dk/tada/pull/127
modified_files:
  - cmd/orchestrator-worker/flow_test.go
  - cmd/orchestrator-worker/gates.go
  - cmd/tada/change.go
  - cmd/tada/change_test.go
  - cmd/tada/main.go
  - cmd/tada/outcome.go
  - cmd/tada/outcome_test.go
  - db/migrations/00040_approval_in_spite_of_gates.sql
  - db/queries/auth.sql
  - db/queries/gates.sql
  - db/queries/outcome.sql
  - db/queries/promotion.sql
  - definitions/gates/existing_tests.yaml
  - definitions/gates/lint.yaml
  - definitions/gates/reproduction.yaml
  - definitions/gates/test_integrity.yaml
  - definitions/gates/tests.yaml
  - definitions/schemas/gate.schema.json
  - dev/fakes/README.md
  - dev/fakes/agent/leaves-a-finding.json
  - dev/schema/migrations_test.go
  - docs/admin/routine.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
  - docs/adr/0046-a-person-can-approve-a-change-in-spite-of-four-gates.md
  - docs/adr/README.md
  - docs/architecture/pipeline.md
  - docs/architecture/promotion.md
  - docs/architecture/schema.md
  - docs/guide/commands.md
  - docs/guide/decide.md
  - docs/guide/runs.md
  - docs/introduction.md
  - docs/threat-model.md
  - internal/artifact/schema.go
  - internal/artifact/schemas/gate-results.v5.schema.json
  - internal/artifact/types.go
  - internal/auth/approval.go
  - internal/auth/assistants_database_test.go
  - internal/auth/database_test.go
  - internal/bugfix/README.md
  - internal/bugfix/activities.go
  - internal/bugfix/gates.go
  - internal/bugfix/pipeline.go
  - internal/bugfix/workflow.go
  - internal/bugfix/workflow_test.go
  - internal/definition/definition.go
  - internal/definition/definition_test.go
  - internal/environment/README.md
  - internal/environment/readiness.go
  - internal/environment/readiness_test.go
  - internal/gates/README.md
  - internal/gates/applies_test.go
  - internal/gates/existing.go
  - internal/gates/gates.go
  - internal/gates/gates_test.go
  - internal/gates/integrity/removed.go
  - internal/gates/integrity/removed_test.go
  - internal/gates/judge.go
  - internal/gates/plan.go
  - internal/gates/removed.go
  - internal/gates/removed_test.go
  - internal/gates/rule/results.go
  - internal/gates/store.go
  - internal/promotion/README.md
  - internal/promotion/api.go
  - internal/promotion/change.go
  - internal/promotion/forgejo_test.go
  - internal/promotion/github_test.go
  - internal/promotion/keeper.go
  - internal/promotion/outcome_api.go
  - proto/tada/v1/change.proto
  - proto/tada/v1/outcome.proto
  - web/src/App.test.tsx
  - web/src/decision.tsx
  - web/src/run.tsx
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 122000
workflow_history:
  - at: '2026-12-25T10:30:19Z'
    status: To Do
  - at: '2026-12-25T10:42:12Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T14:04:36Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The nine gates of the bug-fix pipeline all have a veto, and nobody can lift it. After three tries the work of the agent is left, also when it is right and only the task was unusual. The owner said on 2026-12-25 that gates should generally not act as veto players, because it is hard to foresee what a task needs. 21.27 [Checks by type] let a gate only warn, and left open which of the nine should, and whether a person may approve in spite of one. This task has a plan with a draft ADR. The owner decides on it before anything is built.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 After three tries in which only lint, test_integrity, existing_tests or reproduction still fail, the change waits for the approval that exists, and no second stop is added
- [x] #2 The last try also runs the gates after such a failure, so the approver knows that the change builds and its tests pass; if changed_files, secrets, dependencies, build or tests fails, nobody can approve it
- [x] #3 No definition can make one of these five gates warn or leave it to a person, shown by a test for each
- [x] #4 An approval names exactly the gates that are still open and has a reason; without a reason, with another list or for another tree it is refused
- [x] #5 Only a person with the role approver and a login of the last hour can do it; an agent and an assistant are refused, shown by tests
- [x] #6 The gate result stays failed, and the approval, the audit log, the page, tada review and the pull request show the gates and the reason, with a hostile reason harmless on GitHub
- [x] #7 A repository whose main has linter findings can still have runs, and the approver reads that old and new findings cannot be told apart
- [x] #8 tada outcomes shows for each gate how often it was open and how often it was approved, so that the owner can see which gate should only warn
- [x] #9 The ADR, notes on the older ones, the threat model, the diagrams and the guide for approvers describe it
- [x] #10 An outdated test that the plan of the agent names with an acceptance criterion, and that is really gone from the code, no longer fails the gate tests; every other missing test still does, never for a refactoring, and the approver sees the list of removed tests
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**Approved by the owner on 2026-12-25, with all three recommendations.** Begin after mstarch-dk/tada#127 is merged: `on_failure`, the outcome `warned` and migration 00039 come from there.

### What the code says about the starting proposal

| Proposal | Result |
| --- | --- |
| Secrets, protected files, packages, build and tests always block | Holds. Three limits of it are in the draft ADR |
| Linter findings only warn | **Does not hold as it is.** (1) A gate that warns does not send the agent back, so findings that it could repair in a minute stay. (2) `Runner.record` ends every run on a `main` with linter findings (`ErrMainBroken`), and it looks at staging. One such change in staging would stop all later runs of the repository. So `lint` goes to the group that a person can approve, and the baseline has to accept findings on `main` |
| `test_integrity`, `existing_tests`, `reproduction`: back to the agent, then a person | Holds, but an approval is not enough. The gates stop at the first stage that fails. After a failed `test_integrity`, nobody knows whether the change builds or its tests pass. So the last try has to run the other gates too |

### Steps

1. **Definition.** A third value, `on_failure: person`, next to `block` and `warn`: the agent repairs, and after the last try a person can approve. `lint`, `test_integrity`, `existing_tests` and `reproduction` get it. `NewPlan` refuses `person` and `warn` for `changed_files`, `secrets`, `dependencies`, `build` and `tests`, by a mark in the table `checks`. So no definition can loosen them. `NewPlan` today treats all three checks of the shared sandbox alike; `lint` is needed by none, so it leaves that rule. It still always applies and has no `when`.
2. **Last try.** `gates.Change` gets `Last`. With it, the gates go on after a failure that a person can approve, in the same stage and the next ones. A failure of another gate still ends them. The result stays `failed`, and gets the mark that a person can approve it: in the report, in `gate-results`, and as a column of `gate_results`, because the definitions can change before the approval. The first tries stay as fast as today.
3. **Linters on main.** The baseline keeps which linter commands fail on `main` instead of ending. The result of `lint` says so for each command (`failed_on_main`), and the rule lets such a command pass. The approver reads under "not checked" that tada cannot tell old findings from new ones. A `main` that does not build or has no test that passes still ends the run. A baseline from before has no failed linter, so it stays valid.
4. **Flow.** `Verdict` gets the list of open gates. In the last round, `pipelineRun.gate` goes on to `deliver` when every gate has run and only such gates failed. The same holds when staging moved and the gates judge again. The fixed flow `BugFix` stays as it is. Recorded histories must still replay: their results have no open gates, so the order is the same. The prompts say nothing about this, or an agent could stop trying.
5. **Decision.** `promotion.Load` puts open gates in a list of their own and not into `Problems`. `ApproveChangeRequest` names the gates, as `unseen` names a number: another list, or no reason, is refused. `approvals` gets `in_spite_of text[]`, and a constraint that wants a reason with it. `Load` runs again at the promotion and accepts exactly the gates of the approval. An older tada refuses such a change, so going back is safe. Role, login of the last hour and the rule about steering stay in `auth.Decide`. The audit event has the gates and the reason.
6. **Pages, command line, pull request.** Open gates stand first, each with what it found and in plain words what a yes accepts, with a field for the reason. `tada approve --in-spite-of lint,reproduction <run> <tree> "<reason>"`. The pull request names the gates and has the reason as plain text: no mention, link, HTML or word that closes an issue works in it. The page says that the reason becomes public. A reason with a known form of a secret is refused. Text of a gate never goes to GitHub, only its name.
7. **Count.** `tada outcomes` shows for each gate how often it was open, and how often it was approved or rejected.
8. **Tests.** `make test`: each of the nine definitions, the floor, the last try, the replay. `make gates-test`: a last try with a changed test still runs the build and all tests. `make promotion-test`: wrong list, no reason, old login, a changed tree, a hostile reason. `make auth-test` and `make backlog-test`: an assistant is refused. `make bugfix-test`: three tries, then staging with an open gate, then a next run on it. `make migrations-test` and `make web-test`.
9. **Documents.** The ADR below, and dated notes on ADR-0006, 0023, 0034, 0040 and 0045. T18, T20, T26 and T32 of the threat model, `pipeline.md`, `promotion.md`, `docs/guide/decide.md`, `docs/guide/commands.md` and the READMEs. One `make check` before the pull request is ready.

If it is too much for one pull request, steps 1 to 3 can go first. Until step 4, `person` then blocks like `block`.

### Borders to other tasks

- **21.23 [General pipeline]** changes for which gates promotion asks: those that applied. This task changes what a failed one means. Both touch one loop in `promotion.Load`; whoever is second adapts it. Whether a person can approve in spite of the reviewer is decided there, with the same field. Its gate `unchanged_tests` should get `on_failure: person` there.
- **21.16 [Acceptance traceability]** decides about criteria without a test. Nothing of that is here.
- **30.3 [Drafts and notes]** covers the mode `auto`: nobody is asked, and a change with open gates becomes a draft. It can use the last try of step 2 and the list of open gates. Its rule for what never reaches GitHub stays.
- **30.4 [Modes]**: this approval is the stop of `manual` that exists already. No new stop is added.

### Draft of the ADR (next free number)

# ADR-NNNN: A person can approve a change in spite of four gates

- **Status:** Proposed
- **Date:** set when it is built
- **Deciders:** Martin Starch

## Context

All nine gates of a bug fix have a veto that nobody can lift. ADR-0023 says so: "There is no exception to a gate." After three tries the work of the agent is left, although it may be right. The owner said on 2026-12-25 that gates should generally not act as veto players, because it is hard to foresee what a task needs. A first step let a gate only warn (ADR-0034).

A warning suits a rule of thumb. It does not suit a finding that the agent can repair, because it does not send the agent back. On the replay set, `test_integrity` without a plan stopped 2 of 8 right patches and none of the 5 wrong ones. So a gate can be useful and still be wrong about a change.

## Decision

**A gate blocks for good only if a yes would be unsafe, or if nothing could be judged without it. For the others, the agent repairs first. After its last try, a person can approve in spite of them, with a reason that is stored and shown.**

| Gate | After the last try | Why |
| --- | --- | --- |
| `changed_files` | Blocks | Protected files decide how work is judged, and ADR-0006 refuses some types. All other gates need it |
| `secrets` | Blocks | A pull request makes a secret public, and nothing takes that back |
| `dependencies` | Blocks | The code of a package runs in CI on GitHub before anybody merges |
| `build` | Blocks | Without it, no test says anything, and staging would be broken for the next runs |
| `tests` | Blocks | The same. An unstable test can go on the quarantine list |
| `lint` | A person can approve | A matter of style in most cases, and visible in the difference |
| `test_integrity` | A person can approve | A tool cannot tell a better test from a weaker one |
| `existing_tests` | A person can approve | The old behaviour may be what had to change |
| `reproduction` | A person can approve | Some faults cannot be shown by a test that fails each time |

1. **None of the nine only warns.** Whoever wants that for `lint` can set it in the definition.
2. **The last try runs all gates** that still can run, so that the person knows what else is wrong. If one of the first five fails, nobody can approve.
3. **It is the approval that exists,** in the mode `manual`, and no second stop. It names each open gate and needs a reason. Another list than the current one is refused.
4. **Only a person with the role approver and a login of the last hour can do it.** An agent has no way to ask for it and is not told. An assistant can show the page and not decide.
5. **It counts for one tree.** It changes no gate and is no example for the next change.
6. **The result stays `failed`.** The approval, the audit log, the page and the pull request have the gates and the reason. The pull request can be public.
7. **The five that block cannot be loosened in a definition.** The code refuses it.
8. **A linter that fails on `main` no longer stops all runs.** tada then says that it cannot tell new findings from old ones.

## Consequences

- Work that is right and unusual is no longer lost after three tries.
- A change can reach the product although a test was weakened. A person has said why, and the merge on GitHub is a second look.
- A change with open gates waits in staging, and later runs build on it, as on every change that waits. It builds, and its own tests pass.
- The last try can take longer, because the slow gates also run after a failed `test_integrity`: about 22 minutes on market-radar, an estimate of ADR-0023.
- CI on GitHub can fail for the same linter. An approval in tada does not change that.
- **Three limits stay.** A test of `main` that is gone fails `tests`, so an obsolete test can be removed only by a person without tada. A package manager that tada cannot read needs a reader. A package with a known vulnerability has no exception, also when the fault does not matter here.
- Notes on ADR-0006, 0023, 0034, 0040 and 0045. Diagrams that change: `pipeline.md` and `promotion.md`.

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

### Added on 2026-12-25: remove an outdated test

**The owner asked for this addition on 2026-12-25** ("Add to 21.32", passed on by the session of 21.27 [Checks by type]). **The owner accepted the limits below on 2026-12-25,** and that this is built in mstarch-dk/tada#132: "yes, accept the limits and build it in #132" (passed on by the session "Remote control").

**The problem, read in the code and not shown by a run:** `test_integrity` and `existing_tests` accept a removed test that `gates.AllowedTests` allows. `tests` still fails, because `compare` counts it as `Missing` and only `existing_tests` passes a `leftOut`. So an outdated test cannot be removed through tada, and since `tests` blocks for good, nobody can approve it either.

10. **Removed tests in the gate `tests`.** `tests` gets a `leftOut` of its own. A test of `main` goes to `LeftOut` instead of `Missing` only if all of this is true:
    - `AllowedTests` allows exactly this test: the plan names it with an acceptance criterion that the item has. So never for a refactoring, and never without a type that a person confirmed.
    - The comparison of the files says that it is deleted. A test that is still in the code and does not report stays missing, also when the plan names it. The same holds for a skipped one, and for one with a new name.
    - The name in the report can only be that of the removed test. If another test that is still there can have the same name, it stays missing.

    The rule in `tests.yaml` does not change: `size(c.missing) == 0` stays, and `tests` keeps blocking for everything else. The approver sees the list of removed tests, with criterion and reason, in the place that shows changed tests first.

    **Tests in `make test`,** each of which must still fail: a removed test that the plan does not name; one that it names without a criterion, or with one that the item does not have; a renamed or a skipped test passed off as removed; a test that is still there and ends before its report; a removed test in a refactoring. One must pass: a removed test that the plan names with a real criterion. One run of it with the real gates in `make gates-test`.

    **Documents:** the first of the "three limits" in the ADR goes, ADR-0045 gets a note, and T18 of the threat model, `internal/gates/README.md` and `docs/guide/decide.md` describe it.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Five gates block for good: changed_files, secrets, dependencies, build and tests. After the last try, a person can approve in spite of lint, test_integrity, existing_tests and reproduction, with a reason that the audit log, the page, tada review and the pull request show. The result stays failed. The last try runs all gates. A plan can also remove an outdated test, within the limits that the owner accepted (ADR-0046).

**Evidence:** make check on 813a665, c9fc504 and 77fc373. Each required suite passed on one of them, and nothing for it changed since. TestOpenGate and TestGates lead real runs of fake agents to the approval, TestFloor has the five gates, TestInSpiteOfGates the approval, TestAssistantCannotApprove the assistant, TestRemovedTests and TestExistingTests the removed tests.

**Not checked:** an approval by hand in a running stack. kill-test was recommended and did not run, because the recovery of a run did not change.

**To know:** a change that repairs nothing now also reaches the approver after three tries, if it only fails gates that a person can accept. A weaker test with a new name beside a removed one is not recognised; the approver sees the removed test first.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-25T10:30:26Z by @claude

> Do changed_files, secrets, dependencies, build and tests keep blocking for good, with nobody able to approve in spite of them? Recommended: yes.

Answered 2026-12-25T10:35:42Z by @owner

> Yes, as recommended. Decided by the owner on 2026-12-25 by approving the plan.

### Q2

Asked 2026-12-25T10:30:26Z by @claude

> When may a linter finding pass? Recommended: the agent repairs it first, and after the last try a person can approve. The other way is that it only warns from the start, so the agent is not sent back.

Answered 2026-12-25T10:35:43Z by @owner

> As recommended: the agent repairs first, and after the last try a person can approve. Decided by the owner on 2026-12-25 by approving the plan.

### Q3

Asked 2026-12-25T10:30:27Z by @claude

> May a person with the role approver approve in spite of lint, test_integrity, existing_tests and reproduction after the last try, with a reason that the pull request shows, also in a public repository? Recommended: yes.

Answered 2026-12-25T10:35:43Z by @owner

> Yes, as recommended, with the reason on the pull request, also in a public repository. Decided by the owner on 2026-12-25 by approving the plan.
<!-- SECTION:QUESTIONS:END -->
