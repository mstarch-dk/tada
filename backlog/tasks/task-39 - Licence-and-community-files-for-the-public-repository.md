---
id: TASK-39
title: Licence and community files for the public repository
status: Done
assignee:
  - '@claude'
created_date: '2026-12-25T19:29:45Z'
updated_date: '2026-12-25T20:13:21Z'
field_updated_at:
  content: '2026-12-25T20:13:21.808Z'
  status: '2026-12-25T20:13:21.808Z'
labels: []
dependencies: []
references:
  - >-
    docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md
priority: medium
type: docs
ordinal: 124000
workflow_history:
  - at: '2026-12-25T19:29:45Z'
    status: In Progress
  - at: '2026-12-25T19:34:59Z'
    checked: {ac: [1, 2, 3, 5]}
  - at: '2026-12-25T20:13:21Z'
    from: In Progress
    status: Done
    checked: {ac: [4, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The repository has been public since 2026-12-19 without a licence, so nobody may use the code, and a visitor finds neither how to contribute nor where to ask. TASK-7 left the licence to the owner, who chose FSL-1.1-ALv2 on 2026-12-25.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 LICENSE.md is the official text of FSL-1.1-ALv2, with only the year and the name of the owner filled in
- [x] #2 The README says in plain words what the licence allows, what state tada is in, and how to contribute or get help
- [x] #3 Contributing, conduct, support and changelog files exist, and the documentation leads to them
- [x] #4 GitHub offers forms for a bug and an idea, and a template for pull requests
- [x] #5 An ADR records the licence and the terms of contributions, and that U1 of ADR-0004 is still open
- [x] #6 After the merge, the repository page has a description, a website and topics
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add LICENSE.md, CONTRIBUTING.md, CODE_OF_CONDUCT.md, SUPPORT.md and CHANGELOG.md.
2. Add issue forms and a pull request template.
3. Update README, notices and contents pages; write the ADR and the note at U1.
4. Run the checks, and open the pull request.
5. After the merge by the owner: set description, website and topics with gh repo edit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
The owner chose FSL-1.1-ALv2 and pull requests open to all. Contributions of others come in under Apache-2.0, because the ban on competing products in the FSL could otherwise bind the owner too (ADR-0047). U1 of ADR-0004 stays open.

make check passed on b89b1ad, and the documentation site builds. Left: criterion 4 is seen on GitHub only after the merge, and criterion 6 (gh repo edit) comes after it too.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada is published under FSL-1.1-ALv2, and contributions of others come in under Apache-2.0 (ADR-0047). Contributing guide, code of conduct, support page, changelog, issue forms and a pull request template are on main (#141). Seen on GitHub after the merge: description, website and topics are set, both issue forms are valid, the community profile is at 100%, and the documentation site has published. GitHub shows the licence as Other. Open: U1 of ADR-0004.
<!-- SECTION:FINAL_SUMMARY:END -->
