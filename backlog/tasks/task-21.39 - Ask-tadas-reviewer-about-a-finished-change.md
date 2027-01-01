---
id: TASK-21.39
title: Ask tada's reviewer about a finished change
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T16:39:35Z'
updated_date: '2027-01-01T17:35:17Z'
field_updated_at:
  status: '2027-01-01T17:35:17.054Z'
  assignee: '2027-01-01T13:41:50.295Z'
  content: '2027-01-01T16:43:00.638Z'
labels: []
dependencies:
  - TASK-21.38
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 161000
workflow_history:
  - at: '2026-12-29T16:39:37Z'
    status: To Do
  - at: '2027-01-01T13:41:50Z'
    from: To Do
    status: In Progress
  - at: '2027-01-01T14:17:44Z'
    checked: {ac: [1]}
  - at: '2027-01-01T16:43:00Z'
    checked: {ac: [2, 3, 4, 5, 6, 7]}
  - at: '2027-01-01T17:35:17Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Part of the opt-in review that the owner decided on 2026-12-29 (TASK-21.24): when a change waits for a decision, a person can still let the reviewer of tada look at it, with a click on the page of the run or with tada review --ask. Findings that need rework go back to the worker. Decided by the owner on 2027-01-01: an assistant triggers no review by default, and a setting on the installation, the repository or the item can allow it. The reviewer is the agent of ADR-0037 in its own sandbox. A review costs up to 0.80 EUR and sends the code to the provider of the reviewer, so the data level must allow it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has accepted the changes of ADR-0039 and ADR-0050
- [x] #2 A person can start a review round for a change that waits, on the page and on the command line, and sees the highest price first
- [x] #3 A setting on the installation, the repository, the type of work and the item says whether an assistant may ask for a review; without one it may not, and only a person changes it
- [x] #4 A finding that blocks goes to the worker, and the change that comes out waits for a person in every mode
- [x] #5 A review counts only for the tree that it saw, one change gets at most two rounds, and a round that fails leaves the old change as it was
- [x] #6 The data level and the family of the model are checked before anything is sent
- [x] #7 The audit log says who asked, and whether it was an assistant
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**State: third proposal, after two answers of the owner on 2027-01-01. Nothing is built, and no ADR is changed, before the owner has accepted the texts below.**

### A review round

1. A change waits for a decision. An operator clicks *Let a reviewer look* on the page of the run, or runs `tada review --ask <run id>`. Both first say the model, its provider and the highest price. An assistant can do it through MCP only where the setting below allows it. An agent of tada never can.
2. The round is a new run on the same item. It begins with the change as it stands, as if a person had handed it back after a takeover: the gates judge it, and then the reviewer looks.
3. **Nothing blocks:** the change waits for the person again, now with the review.
4. **A finding blocks:** the findings go to the worker, as in every run with a reviewer. It repairs what is right, or says why a finding is wrong. Gates and reviewer look again, at most three tries in all. Then the change waits for the person.
5. The old change stays until the round has delivered one, and is then replaced. If the round fails, the old one still waits. If a person decides about the old one first, the round stops.

### Who may ask for a review

| Value | Who can ask |
| --- | --- |
| `person` | Only a person. The value of a new installation |
| `assistant` | Also the assistant of a person, through MCP or the command line |

- **The first that is set counts:** the item, the rule of the repository for its type of work (such as `refactoring`), the default of the repository, the installation. An admin sets the last three, and an operator the item. Only people change it.
- **It covers both ways of asking:** a review round for a change that waits, and a stricter review policy before or during the work (`ask_for_review`, 21.38 [Review policies]). So after the update, assistants can do neither until somebody allows it.
- **The type is the one that a person confirmed** at the release or the start, because an assistant can change the type of an item. Before that, an assistant may ask only if the setting allows it for every type. There are no rules for labels, which an assistant can change at any time.
- It counts at the moment of asking. `api` checks it, and the answer to a refused assistant says who can change it.
- It does not decide which changes get a review: that stays with the review policy. The worker in the sandbox has no say in either.
- With `assistant`, the same limits hold: two rounds for one change, the cost of a run, and the limit of the day.

### Rules

- **The result always waits for a person, in every mode.** A review that passes opens nothing.
- At most two rounds for one change. *A starting value.*
- It is a run with the limits of a run: at most €2 in all, of which €0.80 for each review, and within the limit of the day. `model-gateway` needs no exception, which the first proposal did.
- The model of the reviewer is the one that is set now. Its data level and family are checked before the run exists.
- Refused: the change is decided, went to GitHub or goes there by itself, its pipeline has no reviewer (`bugfix`), a round works already, or something is paused.
- The audit log says who asked, and whether it was an assistant. Each change of the setting is in it too.

### Steps

1. Migration: the setting on the installation, the repository with its rules for types, and the item; which run is a round of which one, its number, who asked and by which assistant.
2. `internal/pipeline`: start the round, begin at the change that is there, replace the old change, stop after a decision.
3. `internal/promotion`: always wait for a person; no approval of a change that was replaced.
4. API, the button on the page with the price, `tada review --ask`, MCP; the setting on the pages of the installation, the repository and the item, and with `tada item settings` and `tada item edit`; an `auth` action of its own for asking.
5. Guides, threat model (T26, T32), limits, architecture diagrams, CHANGELOG, and the accepted text of ADR-0039.
6. Tests: each refusal; an assistant with each value on each level, one that changes the type of an item first, and that it cannot change the setting; a pass, a repair, and a finding that stays; a decision during the round; a round that fails; the mode `auto` still waits; one round in a real sandbox with scripts.

### Texts of the ADRs, to accept

**ADR-0039**, under "When a reviewer looks":

- "An assistant can only make it stricter." becomes "An assistant can only make it stricter, and only where a setting lets it ask for reviews."
- New paragraph: "**A review can also be asked for when the change waits for a decision.** That starts a review round: a run that begins with this change, and in which the reviewer looks after the gates. A finding that blocks goes back to the agent, as in every run. The result always waits for a person, in every mode."
- New paragraph: "**A setting says who may ask:** only a person, or also their assistant. The choice on the item comes first, then the rule of the repository for its type of work, as a person confirmed it, then the default of the repository, then that of the installation. Without any, only a person may, because an assistant would tend to ask each time, to be safe. Only a person changes the setting."

**ADR-0050**, a new row in the table of point 1: "Ask for a review, where the setting of ADR-0039 allows it | Change that setting". "Start […] a run" stays in the right column, with "other than a review round" after it.

ADR-0037, 0038 and 0046 stay as they are.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-29: the owner wants to choose a review also after the work is done, so this belongs to the review policies of TASK-21.38 and comes directly after it.

Owner, 2027-01-01, after the answer to question 1: "there might be cases where assistant-triggered reviews are suitable. similar to auto/manual, this should be configurable via settings on the installation/repository/task".

Owner, 2027-01-01: the setting is also for a type of task.

Owner, 2027-01-01: the texts of ADR-0039 and ADR-0050 in the plan are accepted ("accept, build it").

Differences from the plan: the setting of an item has its own command, tada item askers, and not a flag of tada item edit. The setting of the installation is only on the page Limits. Assistants get a tool of their own, review_change. On the command line, the login of a person counts as the person; the token of an assistant, and everything through tada mcp, counts as an assistant. Also refused: the change of a follow-up, and a run that was a replay.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A person can let tada's reviewer look at a change that waits for a decision, on the page of the run or with tada review --ask, and sees the model, the provider and the highest price first. The round is a new run that begins with the change as it stands. Findings that block go to the agent, and the result always waits for a person. A round that fails leaves the old change, and a decision about the old change stops the round. At most two rounds for each change. Who may ask is a setting of the item, the type of work, the repository and the installation: only a person, unless a person allows assistants. It covers the stricter review policy too. Evidence: make check passed on 36df33a6, with TestReviewRound, TestAskers and TestAskForReview. Not done: kind-e2e and kill-test, and no look at the pages in a browser.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T16:39:53Z by @claude

> May your assistant ask tada's reviewer by itself, through MCP? Recommended: yes, for a change that already waits, at most two reviews for one tree, and within the daily limit on money. It can only add an opinion: it approves, changes and releases nothing. It does spend up to 0.80 EUR and send the code to Anthropic without your click. The other way: the assistant proposes it, and you confirm on the page.

Answered 2027-01-01T14:12:01Z by @mstarch-dk

> No, decided by the owner on 2027-01-01: no assistant triggers a review itself, because it "would then probably do that for most tasks as an assurance". A click of a person on the page of the run starts a review round, and its findings go to the worker "if/when rework is deemed necessary".
<!-- SECTION:QUESTIONS:END -->
