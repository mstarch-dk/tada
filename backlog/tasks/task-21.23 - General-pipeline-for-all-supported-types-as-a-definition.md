---
id: TASK-21.23
title: General pipeline for all supported types, as a definition
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:42Z'
updated_date: '2027-01-01T20:20:24Z'
field_updated_at:
  status: '2027-01-01T20:20:24.842Z'
  assignee: '2026-12-25T12:10:12.898Z'
  content: '2027-01-01T20:20:24.842Z'
labels:
  - phase-2
  - definitions
  - gates
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-21.8
  - TASK-21.10
  - TASK-21.16
  - TASK-21.27
  - TASK-21.29
  - TASK-21.30
references:
  - plans/01-platform-plan-v3.md
  - docs/architecture/pipeline.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67230
workflow_history:
  - at: '2026-12-22T07:39:43Z'
    status: To Do
  - at: '2026-12-25T12:10:12Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T19:46:47Z'
    checked: {ac: [4]}
  - at: '2026-12-25T20:55:08Z'
    checked: {ac: [1, 2, 3, 5, 7, 8]}
  - at: '2026-12-25T21:36:32Z'
    checked: {ac: [6]}
  - at: '2027-01-01T20:20:24Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The parts of phase 2 are built one by one. This task puts them together in one pipeline, work, for bug fixes, small features, test additions and refactorings (ADR-0039): the agent works freely and leaves a plan, tada selects the gates, and the reviewer follows. What is specific to a type becomes a guide that the agent can read. It runs beside the bug-fix flow until TASK-21.28 has compared them.

The plan and the other ways for a run to end are 21.29 [Plan with the change]; the models of implementer and reviewer come from 21.30 [Model for each role]. Until 30.4 [Modes] is built, every item is manual, with the approval in tada. The gate for dependencies (21.12), the risk tiers (21.13) and coverage (21.11) join later without a change of the pipeline; until then the approver sees them as not checked.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 One definition runs all four types: agent with a plan, the selected gates, reviewer, approval, and promotion
- [x] #2 Items of all four types can be released, and the start by itself uses this pipeline where the owner has chosen it
- [x] #3 The reviewer gets the criteria and the plan too, and a finding that blocks counts as a failed try
- [x] #4 Promotion asks for the gates that applied to the change and for the reviewer, and no longer for the fixed seven, and shows which did not apply and why
- [x] #5 Guides per type are texts that the agent can read, and no gate depends on them
- [x] #6 The scenarios of plan v3 section 17 that apply are green with the fake model on compose and on kind
- [x] #7 The cost of a run with all steps is estimated from replays and compared with the limits of ADR-0026
- [x] #8 docs/architecture/pipeline.md shows the new flow
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**State: approved by the owner on 2026-12-25, with all four recommendations (relayed by the session that coordinates the work).** The plan was made at 85a1517, with pull requests 132 (21.32 [Approve in spite of gates]) and 134 (30.2 [Work without an approval], part 1 of 4) open as drafts.

## What it becomes

A new pipeline `work` runs beside `bugfix`. One definition handles all four types: bug fix, small feature, test addition and refactoring.

1. **Try, at most three times:** the agent works with its plan and may ask a person. The gates that apply to the type and the change follow. When they pass, the reviewer looks. A finding that blocks is a failed try, and the agent gets the findings for the next one.
2. **Approval:** a person sees the item, plan, diff, gates and findings.
3. **Promotion:** the pull request on GitHub, merged by a person, as today.

`bugfix` keeps its definition, and recorded histories of it must still replay.

## Design

**Definitions.** `work.yaml` with the four types, and an own agent and prompt with the role `implementer`, because the present prompt says "Fix the bug". The pipeline schema gets the types `small_feature`, `test_addition` and `refactoring`.

**Reviewer.** It gets the plan as an optional input, and the criteria through the gate results. For each warning of a gate (`changed_lines`, `only_tests`) it gives an answer. A missing answer is shown as "not checked"; 30.3 and 30.4 decide what that means in mode auto. If no usable review comes back, tada tries once more in a new sandbox. No review is never a pass.

**Staging moves while a person decides.** The gates judge the combination again, as today. The reviewer does not run again, because the change is the same, and the page says which state it looked at. The code now forgets the gates at each agent step. Only an agent that changes files may do that, otherwise a reviewer after the gates would switch this protection off.

**Promotion.** At delivery tada stores in the database which gates were required, which did not apply and why, that a reviewer was required, and its result without the text. Promotion asks for exactly these. A minimum stays in the code, so that a definition cannot remove it: the gates that always apply under ADR-0039, and `reproduction` for a confirmed bug fix. A run without this record keeps today's rule. The pull request names the gates that did not apply, with the reason, and the numbers of criteria that the reviewer doubts. The text of findings stays off GitHub until 30.3.

**Guides.** One text per type, versioned and signed like the other definitions and named in the manifest of the run. They lie in the sandbox outside the repository, and the prompt says where. This needs a fifth kind of definition, `guide`, with a note on ADR-0030. No gate reads them.

**Type of work.** A person confirms it at release. A run started by hand with `work` needs `--type`. `runs.work_type` comes from 21.14 [Check before release] and is used here, not built twice.

**Auto-start.** The setting per repository gets `pipeline=work`; the default stays `bugfix`. The three new types can be released only where the repository uses `work`.

## Steps, each one pull request

| Step | Content | Starts | Files shared with open work |
|---|---|---|---|
| A | Guides, definitions of `work`, schemas, inputs and answers of the reviewer. Nothing uses `work` yet | after approval | 132: `internal/definition/definition.go`, artifact schema and types. These parts of A wait for 132; guides, prompts and agents do not |
| B | Reviewer as a step of the workflow, findings to the next try, `--pipeline work --type`, scripts per role for the fake model, recorded histories v5 | after A, 132 and `runs.work_type` of 21.14 | 132: `internal/bugfix/{pipeline,activities,workflow}.go`, `dev/e2e/flow_test.go`. 134: `internal/bugfix/api.go` |
| C | Promotion by the gates that applied and the reviewer, approval in spite of the reviewer if question 1 is yes, page, command line and text of the pull request | after B, 132 and 134 | 132 and 134: `internal/promotion/{change,keeper}.go`. 132: `api.go`, `outcome` proto, web |
| D | The three types can be released, choice of `work` for auto-start, scenarios on compose and kind, estimate of cost | after C, 134 and 21.14 | 134: `internal/backlog/{edit,release}.go`, `db/queries/backlog.sql`. 21.14: `internal/backlog/release.go`, `web/src/release.tsx` |

`work` can be started from B, but only with the fake model until C is in: before that, promotion refuses it, since it still demands all nine gates.

Migrations (C and D) take their number when their draft pull request opens. On 2026-12-25 main has up to 00039, 132 uses 00040, 134 uses 00041, and 21.14 plans one.

Each step updates its diagram and guides in the same change, and needs one passed `make check`.

## Criteria and what shows them

| Criterion | Step | Test |
|---|---|---|
| 1 one definition for four types | A, B, C | workflow test per type, from start to promotion, with the fake model |
| 2 release and auto-start | D | database tests of release and auto-start, with `bugfix` and with `work` |
| 3 reviewer, finding is a failed try | A, B | a script that blocks first and passes second; the second try gets the finding; histories v1 to v4 still replay |
| 4 promotion by what applied | C | a refactoring without `reproduction` passes; a missing gate, a missing review and a definition without an always-gate are refused |
| 5 guides | A | the guide is in the sandbox and the manifest; the gates give the same result without it |
| 6 scenarios of section 17 | D | table of scenario, test and result, on compose and kind |
| 7 cost | D | estimate from recorded runs, beside the limits of ADR-0026 |
| 8 `pipeline.md` | B, C | flow in the diagram, checked in review |

Scenarios left out, with the reason in the table: the frozen reproduction test (21.9), comments on the pull request (21.19) and the merge queue.

## Cost, first estimate

This is arithmetic from recorded baseline runs. There is no recording of the reviewer with a real model.

- Implementer, Mistral: median €0.05 per task, highest €0.40, in 15 runs.
- Sonnet on two tasks of similar size: about €0.33 and €0.42. This stands in for the reviewer, whose budget is €0.80.
- One try with one review: about €0.40 to €0.50. Three rounds: about €1.20 to €1.50.
- Worst case by budgets: 3 × €0.40 + 3 × €0.80 = €3.60. The limit of €2 per run ends it before that.
- Worst case in time: 330 minutes. The limit of 4 hours ends it before that.

**A run with two reviews can reach €1, and that amount pauses the whole repository today.** See question 3. Building and testing this task costs no money: everything runs with the fake model. Real figures come with 21.28 [Comparison with the bug-fix flow].

## Not in this task

Runs with a real model (after 21.24 [Security review]), mode auto and findings on GitHub (30.3, 30.4), and removing `bugfix`.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 21.11, 21.12 and 21.13 no longer hold it up, because ADR-0039 does not need them at the start. The plan and the ends of a run moved to 21.29.

2026-12-25, from 21.27 [Checks by type]: the gates changed_lines and only_tests only warn (outcome warned). In the mode auto, the reviewer has to answer each warning; build that here (ADR-0039).

2026-12-25, from 21.16 [Acceptance traceability]: gate-results version 4 has the criteria with their tests, and review-findings version 2 the judgement of the reviewer. The delivery already reads that judgement if a reviewer looked at the same tree. The pull request knows only the result of the gate criteria: add the judgement there when a reviewer joins the pipeline.

Step A, first part (2026-12-25), without the files of pull request 132: the pipeline `work` with its agent `worker` and prompt, the types in the schema, and the plan as an optional input of the reviewer. Nothing can start `work`. The recording of the reviewer got only a new hash of its definition: all tasks in it are unchanged, which its replay shows. Left for step A, after 132: guides as a kind of definition (internal/definition/definition.go), and the answers of the reviewer to warnings (internal/artifact/schema.go and types.go).

Step B (2026-12-25), pull request 137: the pipeline work runs, started by hand with tada start or tada run, --pipeline work --type <type>, and with the fake model only.
- The reviewer is the workflow ReviewStep after the gates. A finding that blocks is a failed try, and the next agent gets review-findings.
- No usable review: once more in a new sandbox, then the change goes to staging with runs.review = none. A finding that stands after the last try gives runs.review = blocked. Only passed speaks for the change.
- Promotion only got stricter: it refuses a change with none or blocked. Step C replaces that refusal by the approval in spite of it (Q1 and Q2), and has to read runs.review.
- An agent may leave its change as it is and answer the finding in its plan. This try ends as unchanged, and the gates and the reviewer look again.
- When staging moves, the gates judge again and the reviewer does not; the artifact keeps the tree that it saw.
- The seed gives the implementer the family of the reviewer, so work needs --model of another family there. Step D or the administrator has to set the models before work is the default.
- tada run stores its item as a bug, whatever --type says; the type of the run counts for the gates.

Step A is complete (2026-12-25, pull request 135). After 132 was merged it got the guides as a fifth kind of definition, the answer of the reviewer to each warning (review-findings version 3), and on_failure: person for unchanged_tests. make check passed on 505bfd1; the merge of main with 136 after it builds and passes the unit tests. Skipped: kill-test, which is only recommended, because the workflow did not change.

Owner, 2026-12-25: the pipeline work is the default of tada start and tada run; --pipeline bugfix or bug takes the bugfix pipeline. Built in pull request 137. Not changed: the API without a name and auto-start still mean bugfix (auto-start is step D). Until 21.24 [Security review] and step C, a real bug fix needs --pipeline bugfix: the default is live and nothing in the code stops work with a real model.

Owner, 2026-12-25: tada refuses the pipeline work with a real model (modes live and record) until 21.24 [Security review]. It is in Settings.check in internal/bugfix/bugfix.go, for starts by hand and by itself. Remove it when 21.24 is done; the test is TestNoRealModel. This replaces the last sentence of the note before.

Step C, phase 1 (2026-12-25), pull request 139, without the files of pull request 138. Nothing uses it yet: tada still refuses a change whose review is missing or blocks.
- internal/promotion/required.go has the rule and the record Requirements. A run without a record keeps the rule of before. With one: every gate that applied, the six always-checks of ADR-0039, reproduction for a confirmed bug fix or an unknown type, and a reviewer in the pipeline.
- An approval in spite of the reviewer names reviewer:blocked or reviewer:missing in the same exact list as the gates. The list is in approvals.in_spite_of, so it needs no new column.
- The page, tada review and tada approve can show the review and the gates that did not apply. The API does not fill these fields yet.
Left for phase 2, after 138: fill and store the record and the review at delivery (migration 00045), call judge in Load, put the texts pullInSpiteOf, pullDoubts and pullNotApplied into the pull request, the tests from start to promotion, and the guides and diagrams. Only runs of the pipeline work get a record, so bugfix keeps its rule.

Owner, 2026-12-25: the fixed minimum of step C also has the check dependencies, and not test_integrity. So it is changed_files, secrets, dependencies, build, lint, tests, existing_tests, a reviewer, and reproduction for a bug fix. This replaces "the six always-checks" in the note on phase 1. Phase 2 adds a note to ADR-0039.

Step C and threat T20 (2026-12-25): code that writes to GitHub cannot read the findings, and TestNoWayToGitHub in internal/review guards that. So internal/promotion knows only the result, the gates that did not apply and the numbers of doubted criteria. review.Show adds the text for the approver. Phase 2 stores the findings as an object of their own and not in promotion.Evidence, and calls review.Show in the service api, around promotion.API.

Step C, phase 2 (2026-12-25), after 138: connected. deliver stores runs.requirements (migration 00045) for the pipeline work only, and a copy of the findings under changes/<run>/review for the service api. promotion.Load uses judge. TestWork leads all four types to the approval, where only the fake model keeps them from the product, and TestWhatApplied goes on from there to the pull request with the rows of a real run. Open for step D or later: tada outcomes does not count approvals in spite of the reviewer.

Step D (2026-12-25), pull request 142. auto-start has pipeline=work, and scripts and executors for a role; the default stays bugfix. The types that can be released follow the pipeline of the repository, and going back to bugfix ends the releases of the other types. Migration 00046 also sets the unusual cost to EUR 1.50, but only where it was still EUR 1. The estimate on the page of a release counts only runs of the same pipeline. tada outcomes counts reviewer:blocked and reviewer:missing. Scenarios of plan v3 and the estimate of cost are in docs/research/general-pipeline.md; there is no recording of the reviewer with a real model, so Sonnet's baseline runs stand in for it. A real model is still refused until 21.24.

2027-01-01: nothing is left. The refusal of a real model was for the time until 21.24 [Security review], which is done; tada outcomes counts approvals in spite of the reviewer since step D.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
One pipeline, work, runs all four types of work: an agent with a plan, the gates that the change selects, a reviewer, the approval and the promotion. Steps A to D are pull requests 135, 137, 139 and 142.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-25T12:14:37Z by @claude

> May a person approve a change in spite of the reviewer?
> A finding that blocks first sends the agent back. The question is about the last try, when the finding still stands.
> - Yes (recommended): with a written reason and under the rules of 21.32 [Approve in spite of gates]. The pull request says so, without the text of the finding. A wrong finding then does not cost a whole run.
> - No: the run ends as failed.

Answered 2026-12-25T12:18:39Z by owner

> Yes, with a written reason and the rules of 21.32 [Approve in spite of gates].

### Q2

Asked 2026-12-25T12:14:37Z by @claude

> May a person also approve when there is no usable review, for example because the provider is away or the budget is used up?
> - Yes (recommended): in the same way, shown as "no reviewer has looked" and never as a pass.
> - No: the run ends as failed and has to be started again.

Answered 2026-12-25T12:18:39Z by owner

> Yes, in the same way. It is shown as "no reviewer has looked", never as a pass.

### Q3

Asked 2026-12-25T12:14:37Z by @claude

> A run that costs €1 pauses the whole repository today. A normal run of the new pipeline with two reviews can reach that. What should the amount be?
> - €1.50 (recommended): set before the first real run. The limit of €2 per run stays.
> - Keep €1 until 30.3 changes what happens at that amount: some normal runs will pause the repository.
> This does not hold up the building.

Answered 2026-12-25T12:18:40Z by owner

> EUR 1.50, set before the first real run. The limit of EUR 2 per run stays.

### Q4

Asked 2026-12-25T12:14:38Z by @claude

> Do you approve the plan, with four pull requests in the order A, B, C, D?
> Recommended: yes. The parts of A that share no file with pull request 132 start now, the rest waits for the merges named in the plan.

Answered 2026-12-25T12:18:40Z by owner

> Yes: four pull requests, A to D, in this order. This covers building with the fake model. Runs with a real model wait for 21.24, and changes on the pilot servers need the owner's own yes.
<!-- SECTION:QUESTIONS:END -->
