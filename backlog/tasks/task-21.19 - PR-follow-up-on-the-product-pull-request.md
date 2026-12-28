---
id: TASK-21.19
title: PR follow-up on the product pull request
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:39Z'
updated_date: '2026-12-28T15:26:44Z'
field_updated_at:
  status: '2026-12-28T15:26:39.266Z'
  assignee: '2026-12-28T15:26:39.266Z'
  content: '2026-12-28T15:26:44.509Z'
labels:
  - phase-2
  - tools
  - pilot
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-12.20
  - TASK-30.2
references:
  - plans/01-platform-plan-v3.md
  - internal/promotion/README.md
  - docs/threat-model.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67190
workflow_history:
  - at: '2026-12-22T07:39:39Z'
    status: To Do
  - at: '2026-12-28T15:26:39Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
When CI of the product fails or a reviewer comments on a pull request, a person has to start over today. ADR-0040 makes the pull request the place where a person decides, so a comment there is an instruction to tada to improve it, and closing is the rejection. Several pull requests are open at once (30.2). On the pilot nothing may connect to integrations, so it polls instead of using webhooks. Comments are untrusted text (T01).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 integrations notices a failed check or a comment of somebody with write access on each open pull request of tada, without an inbound connection
- [ ] #2 Comments of others are ignored, and comment text reaches the agent only as data
- [ ] #3 An agent step answers and its change passes the gates and the reviewer again; in manual a person approves the new tree, otherwise the pull request is updated, and a commit by a person on the branch is never lost
- [ ] #4 A closed pull request ends the work on it, and is not opened again by tada
- [ ] #5 After the last try the pull request becomes a draft that says what failed, or the item goes to a person (30.3)
- [ ] #6 A repeated round does nothing twice, shown in make promotion-test
- [ ] #7 The threat model covers the comments, and after the owner's yes it runs on the pilot
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
One pull request, a draft from the first commit. Nothing is built before the owner's yes.

A. How it works
- integrations only notices and stores. It polls each open pull request of tada: comments (conversation, lines, reviews with a text) and the checks of the newest commit. It cannot start a run.
- The worker decides and starts a follow-up: a new run on the same item, from the head of the pull request, with its own tree, gates, review, cost limit and place among the runs. So stops, pauses, budgets and crashes work as for every run, and the first run stays as it ended.
- The definitions keep the control: bugfix and work get the step pr_followup after promote, with an agent, the gates and, in work, the reviewer. The follow-up run does the steps inside it. No workflow waits for GitHub (ADR-0032 point 6 stays).
- bugfix has no reviewer (ADR-0039), so there only the gates look again. work still refuses a real model until 21.24.

B. What starts a follow-up (criteria 1 and 2)
- A comment of a person whose write access GitHub confirms at that moment. Bots, tada itself and others are ignored, and their text is not stored.
- A check that failed on the newest commit, once all checks have ended, and only if it does not fail on main too.
- tada waits until five minutes pass without a new comment and answers all of them in one round. The first text that it reads counts; a later edit has no effect.
- The text is the input pr-feedback: marked as data, hidden characters removed, limited in size. The same holds for the output of checks.
- A pause and the limits of runs hold. The ten open changes do not count a follow-up twice.

C. The new change (criterion 3)
- It is one commit on top of the head that tada saw, pushed without force. If a person pushed meanwhile, the push fails, nothing is lost, and the next round begins from their commit.
- The gates judge everything since main, also the commits of a person. A protected file that a person changed therefore sends the item to a person.
- manual: the new tree waits for an approval in tada. auto and plan: the pull request is updated if the permission still counts; otherwise it waits for an approval.
- The new promotion takes over the number of the pull request, and the old one gets the status replaced. Reverts, scoreboard and night overview then count one pull request once.
- While a follow-up works or waits, tada does not bring this pull request up to date with main.
- tada writes one comment for each round: fixed words, and cleaned lines of the agent by the way of promotion.Notes.

D. The end (criteria 4 and 5)
- Merged or closed: the follow-up stops and its work is dropped. tada opens nothing again.
- At most five follow-ups for a pull request, each with three tries of the agent (starting values).
- After the last one, or if one fails: see question 2.

E. Tests (criterion 6) and documents
- make promotion-test: the same round twice, a stop after each step, a push of a person in between, a comment of a stranger, an edited comment, a closed pull request, the last round. A run with the fake model in make bugfix-test, also with a hostile comment. Answers of GitHub about checks are made up in unit tests, because the stand-in has only commit statuses.
- Threat model T01, T20, T22 and O23, guides for users and administrators, runbook of the GitHub App, diagrams, READMEs. Migration 00058.
- make check once, then ready for review.

F. Changes of ADRs, shown as text in the pull request before they count
- 0025: the read permissions of question 1. 0030 and 0032: how pr_followup runs. 0040: comments are built, and the rule after the last round.

Left out: the repair of a conflict with main (question 4), and running a failed check again, which would need a right to write.
The guard TestNothingMerges forbids every address with /reviews. It has to allow exactly one that only reads, or a review with "request changes" is not seen.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: changed for several open pull requests, closing as rejection, and drafts (ADR-0040).
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-28T15:26:40Z by @claude

> 1. May the GitHub App get the read permissions Checks and Actions? Without Checks, tada cannot see a failed check; without Actions, the agent gets only its name and not the log. Whoever steals the key could then read logs too. The owner would click it at GitHub before the pilot. Recommended: yes, both.

### Q2

Asked 2026-12-28T15:26:41Z by @claude

> 2. What happens after the last round? Recommended: the pull request stays open and says what failed, and the item goes to a person. Making it a draft needs GitHub's GraphQL interface, which can also merge and which a test forbids in tada's code.

### Q3

Asked 2026-12-28T15:26:43Z by @claude

> 3. Does every comment of somebody with write access start work, or only one that names tada? Recommended: every one, as criterion 1 says. The price: two people who talk to each other there also start a round.

### Q4

Asked 2026-12-28T15:26:44Z by @claude

> 4. Does the repair of a conflict with main belong here? Several documents promise it for 21.19, but no criterion asks for it. Recommended: a task of its own afterwards.
<!-- SECTION:QUESTIONS:END -->
