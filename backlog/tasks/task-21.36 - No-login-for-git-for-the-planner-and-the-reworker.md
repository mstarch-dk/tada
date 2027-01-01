---
id: TASK-21.36
title: No login for git for the planner and the reworker
status: Done
assignee:
  - '@claude'
created_date: '2026-12-28T16:58:04Z'
updated_date: '2027-01-01T18:19:20Z'
field_updated_at:
  status: '2027-01-01T18:19:20.218Z'
  assignee: '2027-01-01T17:33:45.046Z'
  content: '2027-01-01T18:19:20.218Z'
labels: []
dependencies:
  - TASK-21.24
references:
  - docs/threat-model.md
  - internal/bugfix/activities.go
parent_task_id: TASK-21
priority: low
type: enhancement
ordinal: 154000
workflow_history:
  - at: '2026-12-28T16:58:06Z'
    status: To Do
  - at: '2027-01-01T17:33:45Z'
    from: To Do
    status: In Progress
  - at: '2027-01-01T18:19:20Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in TASK-21.24: planner and reworker get the same login for git as an implementer, so they can push to the branch of their own run. Nothing reads that branch, and tada takes no change from them. agent-runner needs a login only to fetch the code. The owner agreed to this task on 2026-12-28.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A planner and a reworker still get the code of their repository
- [x] #2 A push with what they get is refused, also to the branch of their own run, and a test on a real Forgejo shows it
- [x] #3 The rows of planner and reworker in the threat model say so
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/runcreds: a second way to issue, for a run that only reads. Its Forgejo user is a collaborator with read, its token has the scope read:repository, and no branch rule names it, so the rule for all branches refuses it too.
2. internal/pipeline: the issuer uses it for the pipelines planner and rework (plans).
3. credentials-test on a real Forgejo: such a login clones the code, and cannot push to the branch of its run, another branch, main or a tag, nor write through the API. A later login that may write still works, and the end and the sweep treat both the same.
4. bugfix-test: a planner and a reworker still get the code, and the login of their run cannot push.
5. Threat model (planner, reworker, boundary 12), ADR-independent documents and comments.
No ADR text changes without the yes of the owner: check ADR-0016 and ADR-0019.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
The owner accepted the texts of ADR-0016 and ADR-0019 on 2027-01-01. Read-only was chosen over no login at all, because agent-runner fetches the code from Forgejo.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The Forgejo user and the token of a planner and a reworker can only read their repository, and no branch rule names the user (Keeper.IssueReadOnly). Evidence: TestReadOnly on a real Forgejo clones the code, and is refused a push to the branch of its run, main, a new branch, a tag and refs/for/main. TestMaliciousSpecification and TestMaliciousRework run in real sandboxes and check that no rule let the run push. make check passed on 68483f1c. Not run: kill-test. Not on the pilot until its next update.
<!-- SECTION:FINAL_SUMMARY:END -->
