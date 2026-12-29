---
id: TASK-21.38
title: Review in the general pipeline only when a person asks for it
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-29T16:39:35Z'
updated_date: '2026-12-29T16:39:51Z'
field_updated_at:
  content: '2026-12-29T16:39:51.574Z'
labels: []
dependencies: []
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 160000
workflow_history:
  - at: '2026-12-29T16:39:35Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner decided on 2026-12-29 in TASK-21.24: "mistral may do real runs on market-radar. they should not be reviewed every time by claude. rather, review should be an opt-in feature to be applied via MCP controls and via operator agent when so desired". Today the pipeline work always has the reviewer, and tada refuses a change without one. Real runs on market-radar wait for this task. TASK-21.39 asks for a review of a finished change, and TASK-21.37 takes the review of an operator's own assistant.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has accepted the new texts of ADR-0037, 0039, 0040, 0043, 0045 and 0046
- [ ] #2 A run of the pipeline work without a review needs no model for the reviewer, and works at the data level eu
- [ ] #3 Without a review that passed, a change waits for a person in every mode, and changed existing tests stand first
- [ ] #4 A review that was asked for counts as today, and a missing one is never shown as passed
- [ ] #5 Only a signed definition can make the review optional, and an assistant can neither ask for it at the start nor remove it
- [ ] #6 The page, the command line, MCP and the pull request say when nobody reviewed a change
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**State: proposal. Nothing is built, and no ADR is changed, before the owner has accepted the texts below.**

### How it works

- A person who starts a run or releases an item can ask for the review: `tada run -review`, `tada item release -review`, and a box on the pages. Not asked is the default. An assistant cannot set or remove it.
- Without it, the pipeline `work` goes from the gates to the approval. The run needs no model for the role `reviewer`, so its data level and its family are not checked. market-radar can stay at the level `eu`, and Anthropic does not see its code.
- With it, everything is as today: findings that block send the change back, and a high tier asks for a second review.

### What replaces the reviewer when nobody asked for it

| Today the reviewer | Without a review |
| --- | --- |
| Judges whether an item really demands the change of an existing test | The change waits for a person in every mode, and these tests stand first |
| Answers the warnings of gates | The change waits for a person, as today when a warning has no answer |
| Is a look before a pull request without an approval | The change waits for a person. Only a change with a review that passed can go without an approval |
| Doubts whether a test shows its criterion | Nobody does. The page says so |

### Steps

1. **Definition:** a step of an agent can have `optional: true`, and only for an agent whose only output is `review-findings`. `review` and `review-again` in `work.yaml` get it. So the signature of the owner covers that a review can be left out, and a run on version 2 still requires it.
2. **Run:** `RunSettings.review`, stored with the run and with the release. `choose` and `fits` skip the agents of an optional step that was not asked for. A follow-up takes the setting of its run.
3. **Workflow:** the interpreter skips the step. Histories from before must still replay, with a recorded one as the test.
4. **Promotion:** `Requirements` says whether a review was asked for. `judge` no longer refuses a change without one if the definition allows it, and still refuses one whose pipeline has no reviewer at all. A review that was asked for and is missing stays `reviewer:missing`. `NeedsPerson` gets the rows of the table above.
5. **What people read:** the page of the change, `tada review`, `read_change` of MCP and the pull request say "No review was asked for". The page of a change with a high tier recommends one.
6. **Documents:** the ADRs below, threat model (T17, T18, T26), security review, docs/guide/runs.md, decide.md and commands.md, docs/architecture/pipeline.md and overview.md, definitions/README.md.
7. **Tests:** unit tests of `judge`; TestWork and TestMaliciousWork with and without a review; a run at the level `eu` without a review; a definition with `optional` on another agent is refused. `kill-test` too: it has not passed since TASK-21.34.
8. **On the pilot, each with the owner's yes:** update, the owner signs version 3, then `tada repositories real-model` opens market-radar. The first run is one small bug in the mode `manual`.

### Texts of the ADRs, to accept

**ADR-0037** (the independent reviewer)
- Context, last sentence of the first paragraph: "So a reviewer of another family of models can look at a change after the gates, when a person asks for it (ADR-0039)."
- New point 8: "**A review is asked for, and never automatic.** A person asks for it at the start of a run or at the release of an item. Without it, no second provider sees the code."
- Consequences, new: "**Most changes have no independent look before the person who approves.** In the baseline, 3 of 12 changes were wrong although all tests passed. The page says when nobody reviewed."
- Revisit trigger, new: "A wrong change is merged that had no review."

**ADR-0039** (one general pipeline)
- Diagram: `gates -- "passed, review asked for" --> review`, and new `gates -- "passed" --> approve`.
- Table of the checks: "Independent reviewer, with the item, the criteria and the plan | When a person asked for it, after the gates". Last row: "They warn. The reviewer answers each warning, and without a review a person does".
- Point 3: "**The code has a minimum that no definition can loosen:** the gates in the first row except `test_integrity`, and `reproduction` for a bug fix. If one of them was not part of the run, nobody can approve the change. A review that was asked for belongs to it too. (…)"
- Point 4: "(…) The plan names the test and the criterion. The approver sees it first, and a reviewer judges it if one was asked for. **Without a review that passed, such a change always waits for a person, in every mode.** A refactoring has no such exception. This is the only place where the word of an agent loosens a check."
- Point 7: "A tier can ask for a second review **if there is a first one**, and recommends one if there is none. (…)"
- Consequences: "**The same agent writes the tests and the code.** Without a review, the person who approves is the only check against a shared misunderstanding."

**ADR-0040** (unattended)
- Table of the modes, `auto`: "Never, if a review passed. Otherwise once, for the approval at the end".
- Point 3: "**The mode never changes the checks.** Gates are the same in all three, and so is the reviewer if one was asked for."
- Table of the notes, "An existing test has to change": "Allowed if the plan names the test and the criterion. Noted first. Without a review it waits for a person".

**ADR-0045** (tests)
- "**Whoever decides sees these tests first,** with the criterion and the reason of the agent. tada says whether a reviewer has looked at it."

**ADR-0046** (what a person can approve)
- Row: "The reviewer blocks, or a review that was asked for is missing". New sentence below: "A change for which nobody asked for a review needs no reason. The page and the pull request say that nobody reviewed it."

**ADR-0043** (models)
- Point 4: "**The start checks the rule about families** for the agents that the run will use (…)"
<!-- SECTION:PLAN:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T16:39:51Z by @claude

> Do you accept the new texts of the ADRs in the plan? The three rules that matter: a review only when a person asks for it at the start or the release; without a review that passed, a change waits for you in every mode; a changed existing test is shown first.
<!-- SECTION:QUESTIONS:END -->
