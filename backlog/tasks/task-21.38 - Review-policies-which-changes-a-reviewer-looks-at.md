---
id: TASK-21.38
title: 'Review policies: which changes a reviewer looks at'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T16:39:35Z'
updated_date: '2026-12-29T20:01:37Z'
field_updated_at:
  content: '2026-12-29T20:01:37.645Z'
  status: '2026-12-29T20:01:37.645Z'
labels: []
dependencies: []
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 160000
workflow_history:
  - at: '2026-12-29T16:39:35Z'
    status: In Progress
  - at: '2026-12-29T18:04:08Z'
    checked: {ac: [1]}
  - at: '2026-12-29T19:39:36Z'
    checked: {ac: [2, 3, 4, 5, 6, 7]}
  - at: '2026-12-29T20:01:37Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner decided on 2026-12-29 (TASK-21.24): Mistral may do real runs on market-radar, and Claude does not review each one. Whether Claude or another model reviews a change should follow configurable review policies, on the level of the repository or its backlog, the type of the task and its attributes, and an operator can always overrule them for a task: before the work, when they see the plan, or after it. Stable legacy code may have a review as the default; an experiment may be a testing bed without the effort and the cost. Today the pipeline work always has the reviewer, and tada refuses a change without one. Real runs on market-radar wait for this task. TASK-21.39 asks for a review after the work, and TASK-21.37 takes the review of an operator's own assistant.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has accepted the new texts of ADR-0037, 0039, 0040, 0043, 0045 and 0046
- [x] #2 A repository has a default review policy, and rules for a type of work and for a label, on the pages and on the command line
- [x] #3 A person can overrule the policy for one task, in both directions: before the work, with the plan and while it works; an assistant can only make it stricter
- [x] #4 The plan and the change say which policy counts and where it comes from, and the page, the command line, MCP and the pull request say when nobody reviewed a change
- [x] #5 A run whose policy is never needs no model for the reviewer, and works at the data level eu
- [x] #6 Without a review that passed, a change of an existing test or an open warning waits for a person in every mode
- [x] #7 A review that was due and is missing is never shown as passed, and only a signed definition can make the review optional
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**State: second proposal, after the owner's change of 2026-12-29. Nothing is built, and no ADR is changed, before the owner has accepted the texts below.**

### The policy

| Value | tada's reviewer looks at a change |
| --- | --- |
| `never` | Only if a person asks for it |
| `high_risk` | If its risk tier is high. tada measures the tier after the gates, so no agent chooses it |
| `always` | Each time, as today |

Where it comes from, the first that says something:

1. **The task itself.** A person's choice there wins over everything, in both directions.
2. **Rules of the repository,** for a type of work (such as `refactoring`) or a label (such as `legacy`). If several match, the strictest counts.
3. **The default of the repository.** `never` until somebody sets another one.

Example: a legacy product has the default `always` and a rule `never` for `test_addition`. An experiment has the default `never` and a rule `always` for the label `payment`.

On a task, a person can also choose **`by_hand`**: tada's reviewer does not work, and the change waits for the person in every mode, who looks at it with their own assistant. 21.37 stores what that assistant found.

### When a person can choose

| Moment | Where |
| --- | --- |
| Before the work | On the item, at its release, or with `tada run -review` |
| With the plan | The plan shows the policy and where it comes from, and the person can change it with their yes. In the modes `plan` and `manual` |
| While it works | On the page of the item. It counts from the end of the gates |
| After the work | 21.39 [Ask about a finished change] |

- **It works like the mode** (`internal/backlog/mode.go`): the run keeps the policy that it began with, a change of the repository's rules touches no run that works, and the audit log has each change.
- **An assistant can only make it stricter,** through MCP too: `never`, `high_risk`, `always`. A label counts as it was when a person released the item, so an assistant cannot remove a review by changing a label.
- **The model of the reviewer** is the one that is set for the repository (`tada models set reviewer`), Claude or another. It must be of another family than the implementer (ADR-0043). It is checked when a review can happen: at the start, and when somebody asks for one. With `never`, the run needs none, so market-radar can stay at the level `eu`.

### What a change without a review means

- In a repository without the permission to work unattended, it waits for an approval, as every change today. Both products are like this now.
- With that permission, it can become a pull request by itself. The owner merges it on GitHub, and the pull request says that nobody has reviewed it.
- **It always waits for a person** if it changes an existing test, or if a gate warned. Today the reviewer answers for these two.

### Steps

1. **Definition:** `optional: true` for a step whose agent only leaves `review-findings`; `review` and `review-again` get it. The owner's signature covers that a review can be left out, and a run on version 2 still requires it.
2. **Database and backlog:** the default and the rules in the settings of the backlog, the choice on the item, the policy of a run. Import and export keep them.
3. **Run:** one function gives the policy and its source. The interpreter skips the step if none is due. Old histories still replay.
4. **Promotion:** `Requirements` says whether a review was due and why. A due review that is missing stays `reviewer:missing` and never counts as passed. A pipeline without a reviewer at all is still refused.
5. **Pages, command line, MCP:** settings of the repository, item, release, plan, change; `tada item settings`, `tada item edit`, `tada run`. The page of a change with a high tier and no review recommends one.
6. **Documents:** the ADRs below, threat model (T17, T18, T26), security review, docs/admin, docs/guide, docs/architecture, definitions/README.md.
7. **Tests:** a table of all levels; an assistant cannot loosen; changes with a test altered or a warning; TestWork and TestMaliciousWork with and without a review; a run at `eu` without one; `kill-test`, which has not passed since TASK-21.34.
8. **On the pilot, each with the owner's yes:** update, signature on version 3, `tada repositories real-model` for market-radar. The first run is one small bug in the mode `manual`.

### Texts of the ADRs, to accept

**ADR-0039** (one general pipeline)
- New section after "What tada decides": "### When a reviewer looks. **A review policy decides, and a person can overrule it for each item.** The values are `never`, `high_risk` and `always`. The choice on the item comes first, then the rules of the repository for a type of work or a label, of which the strictest counts, then its default. A person can change it before, during and after the work. An assistant can only make it stricter. An agent of tada has no say, and is not told. A stable product can have each change reviewed, and an experiment none."
- Diagram: `gates -- "passed, review due" --> review`, and new `gates -- "passed" --> approve`.
- Table of the checks: "Independent reviewer, with the item, the criteria and the plan | If the policy asks for it, after the gates". Last row: "They warn. The reviewer answers each warning, and without a review a person does".
- Point 3: "**The code has a minimum that no definition can loosen:** the gates in the first row except `test_integrity`, a review that is due, and `reproduction` for a bug fix. (…)"
- Point 4: "(…) The plan names the test and the criterion. The approver sees it first, and the reviewer judges it if there is one. **Without a review that passed, such a change waits for a person in every mode.** A refactoring has no such exception. This is the only place where the word of an agent loosens a check."
- Point 7: "(…) A tier can ask for a review, if the policy says so, and for a second one after the first. (…)"
- Consequences: "**The same agent writes the tests and the code.** Without a review, the person who approves or merges is the only check against a shared misunderstanding."

**ADR-0037** (the independent reviewer)
- Context: "So a reviewer of another family of models can look at a change after the gates. The review policy of ADR-0039 says when."
- Consequences, new: "**A change without a review has no independent look before a person's.** In the baseline, 3 of 12 changes were wrong although all tests passed. The page and the pull request say when nobody reviewed."
- Revisit trigger, new: "A wrong change is merged that had no review."

**ADR-0040** (unattended)
- Point 3: "**The mode never changes the checks.** Gates are the same in all three. Whether a reviewer looks depends on the review policy and not on the mode (ADR-0039)."
- Table of the notes: "An existing test has to change | Allowed if the plan names the test and the criterion. Noted first. Without a review that passed, the change waits for a person".

**ADR-0043** (models), point 4: "**The start checks the rule about families** for the agents that the run can use, and asking for a review later checks it again (…)"

**ADR-0045** (tests): "**Whoever decides sees these tests first,** with the criterion and the reason of the agent. tada says whether a reviewer has looked at it."

**ADR-0046** (what a person can approve): row "The reviewer blocks, or a review that was due is missing". New sentence: "A change for which no review was due needs no reason. The page and the pull request say that nobody reviewed it."
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built in PR 213. The full check found that migration 63 gave the worker a right it does not use; taken out. TestNotReviewed added: by_hand, an altered test or a warning stops the way without an approval. The owner also accepted a sentence about by_hand in ADR-0039. The task is Done when the PR is merged. For real use the owner must still sign version 3 of the definitions.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Review policies per repository, type of work and label, which a person can overrule for each item and run. Merged with PR 213. In use after the update of the pilot and the owner's signature on version 3 of the definitions.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T16:39:51Z by @claude

> Do you accept the new texts of the ADRs in the plan? The three rules that matter: a review only when a person asks for it at the start or the release; without a review that passed, a change waits for you in every mode; a changed existing test is shown first.

Answered 2026-12-29T18:01:00Z by @mstarch-dk

> No, changed by the owner on 2026-12-29: "there should be configurable 'review policies' that can always be overridden by the operator on a task level", from the settings of the repository or backlog, the type and the attributes of a task; and the operator can activate a review by tada, or review by hand with their own agent, earlier, upon seeing the plan, or after the work.

### Q2

Asked 2026-12-29T18:01:01Z by @claude

> Do you accept the second plan and its texts of the ADRs? New in it, besides the policies: where you allow a repository to work without an approval, a change without a review can become a pull request by itself, unless it changes an existing test or a gate warned. Your merge on GitHub is then the first look at it.

Answered 2026-12-29T18:04:07Z by @mstarch-dk

> Yes, accepted by the owner on 2026-12-29 ("Accept, build it").
<!-- SECTION:QUESTIONS:END -->
