---
id: TASK-6
title: 'Phase 0.5: run the baseline on market-radar with an existing agent'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T07:31:00Z'
updated_date: '2026-12-19T07:34:00Z'
labels:
  - phase-0.5
  - security
dependencies:
  - TASK-1.27
references:
  - plans/01-platform-plan-v3.md
  - docs/threat-model.md
  - docs/adr/0014-market-radar-is-the-pilot-repository.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/research/pilot-candidates.md
priority: high
type: task
ordinal: 35000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tada must show that it does better than an agent that can be used today. Without a baseline, its success criteria in plan v3 (section 16) have nothing to compare with.

The run uses a real public repository before any of tada's own controls exist. The minimum controls in the threat model cover phase 1, not this run, so it needs its own safety rules (open item O11). Criteria 1 to 6 are those rules, and all of them must hold before the first run.

Context:
- Claude Code Action runs inside the CI of the repository and needs a key there, which criterion 2 forbids. Optio is ruled out by ADR-0003.
- The open work of market-radar is in a task board that is not in the repository. The owner provides it.
- Runs cost money: ask the owner before the first one.
- Not part of this task: building the evaluation task set from past changes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The agent uses an API key made only for the baseline, with a spending limit at the provider. The limit is recorded, and the key is revoked when the baseline ends
- [ ] #2 No secret is added to the CI of market-radar, and the list of secrets its CI can reach is checked again and is empty
- [ ] #3 The agent works only on tasks that the owner has chosen and started by hand. It does not act on issues, comments or pull requests from others
- [ ] #4 The agent runs in an isolated environment without the personal files or credentials of the owner. Its GitHub access, if any, is limited to market-radar, and a test shows that it cannot push to main or change .github/
- [ ] #5 A person reviews every pull request before CI runs the changed code with more than read access, and before every merge. GitHub requires this approval for main, or the exception is recorded
- [ ] #6 It is recorded how a run is stopped, and stopping one has been tested
- [ ] #7 The agent, its version, the model and the settings are recorded, with the reason for the choice
- [ ] #8 Only the task types of ADR-0006 are run. Refused tasks are counted by reason
- [ ] #9 Per task these are recorded: merged or not, reverted or not, human edits, review minutes, time to merge, cost, task type and class of failure
- [ ] #10 A report gives the results with the number of tasks behind each figure, and the owner sets the success criteria of tada from it
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Draft; the owner has not approved the choice of agent yet.

1. Agent: Claude Code CLI without a user interface, pinned version, with the Claude model that tada uses in phase 1. ADR-0003 needs this comparison to decide whether to add a claude-code executor. Alternative: the OpenHands agent server, already tried in TASK-1.16.
2. Isolation: one new container per task on the owner's machine. Non-root, no capabilities, no mounts from the host, no GitHub credentials. The only exits are a proxy to the model API and the package sources. The host itself must not be reachable: TASK-1.16 showed that a Docker network with --internal is not enough.
3. The proxy holds the API key, so the agent never has it. It also counts tokens and cost.
4. Flow: the owner picks a task and starts it by hand. The result leaves the container as a patch. A person reads the patch before it is pushed, so CI never runs unread code. The owner opens the pull request and merges it.
5. Tests before the first run: no push to main, no change to .github/ gets out, no access to the host or other addresses, and a run in progress can be stopped. All with a fake model, so without cost.
6. Approval on GitHub (criterion 5): the owner is the only collaborator and cannot approve their own pull request, so a required approval would block every merge. Record this as the exception.
7. Record per task in one file: the measurements of criterion 9, and refused tasks by the reasons of ADR-0006.
8. Ask the owner before the first paid run. Then run the tasks, write the report, and have the owner set the success criteria.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-19: checked market-radar through the GitHub API, read-only. No secrets or variables for Actions, no Dependabot secrets, no environments, deploy keys, webhooks or own runners. The default workflow token can only read and cannot approve pull requests. release.yml can write, only on a v* tag. Nobody can bypass the rules of main: pull request and five checks required, 0 approvals. To be checked again right before the first run (criterion 2).
AGENTS.md is still missing in market-radar (condition 6 of ADR-0014).
<!-- SECTION:NOTES:END -->
