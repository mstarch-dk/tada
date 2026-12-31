---
id: TASK-63.12
title: 'Providers: a view for each repository of what tada can check there'
status: To Do
assignee: []
created_date: '2026-12-31T09:58:14Z'
labels:
  - languages
  - ui
dependencies:
  - TASK-63.7
references:
  - docs/languages.md
parent_task_id: TASK-63
priority: medium
type: feature
ordinal: 185000
workflow_history:
  - at: '2026-12-31T09:58:17Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A language provider advertises its capabilities in one list with levels (63.7 [Pipeline on C# and TypeScript], ADR-0053). A person sees them with a change, but not before: whoever connects a repository or releases an item does not learn that tada can compare tests there only by file, or cannot read its packages.

The owner asked on 2026-12-31 that the capabilities can also be communicated in the product.

The languages of a repository come from its files and are only for people to read. No gate may depend on them: by ADR-0053, all providers count in every repository.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The page of a repository shows, for each language in it, what tada can check, at which level, and what a missing capability means for the work
- [ ] #2 The command line and the readiness report show the same
- [ ] #3 The words come from the list of capabilities, and no page names a language itself
- [ ] #4 No gate depends on which languages were found
<!-- AC:END -->
