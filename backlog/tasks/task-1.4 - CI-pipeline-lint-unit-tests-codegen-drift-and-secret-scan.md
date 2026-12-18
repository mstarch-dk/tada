---
id: TASK-1.4
title: 'CI pipeline: lint, unit tests, codegen drift and secret scan'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - ci
milestone: m-0
dependencies:
  - TASK-1.1
  - TASK-1.3
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: medium
type: chore
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Without CI from the first commit, the gates the platform will enforce on agents are not enforced on its own code. CI runs on GitHub Actions unless an ADR decides otherwise.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Workflow runs on every pull request and on main: golangci-lint, go test ./..., make generate followed by a git diff check, and gitleaks
- [ ] #2 Each check is shown to fail on a deliberately bad change (documented in the pull request that introduces the workflow)
- [ ] #3 Median run time is under 5 minutes with caching
- [ ] #4 Required status checks are named in the README and enabled as branch protection on main
<!-- AC:END -->
