---
id: TASK-46
title: Only people can push a tag to a product on GitHub
status: To Do
assignee: []
created_date: '2026-12-26T11:02:30Z'
labels:
  - security
dependencies: []
references:
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - >-
    docs/adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md
  - docs/threat-model.md
priority: medium
type: feature
ordinal: 133000
workflow_history:
  - at: '2026-12-26T11:02:31Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threats T11 and T17. The rules that cmd/protection makes on GitHub cover the default branch. GitHub's right to push a branch also covers tags, so nothing at GitHub stops the app of tada there, only that no code of tada pushes a tag. On Forgejo a rule for all tags exists. It should be closed before tada opens pull requests without an approval (part 4 of TASK-30.2 [Pull requests without an approval]).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 cmd/protection makes a rule for all tags on a product, and the check every 15 minutes notices when it is missing
- [ ] #2 The test against GitHub shows that the app cannot create, move or delete a tag, and that the owner can
- [ ] #3 The rule is active on market-radar after the yes of the owner
<!-- AC:END -->
