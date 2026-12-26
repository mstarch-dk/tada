---
id: TASK-40
title: >-
  A person gets a message when tada pauses, blocks a tool or closes an item
  without a change
status: To Do
assignee: []
created_date: '2026-12-26T11:02:28Z'
labels:
  - security
  - observability
dependencies: []
references:
  - docs/threat-model.md
priority: medium
type: feature
ordinal: 126000
workflow_history:
  - at: '2026-12-26T11:02:28Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threats T05, T19 and T29. Three things that need a person today only leave an entry: a pause after failures or an unusual cost, a tool that is blocked because its description changed, and an item that tada declined because the agent said that nothing has to be done. Whoever does not look at tada status or the audit log learns it late or never. The pilot already mails alerts about its servers. TASK-30.3 [Drafts and the overview of a night] lists what happened in a night, but sends nothing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 On the pilot, a mail tells of a pause with its reason and how to end it, and of a tool that was blocked
- [ ] #2 An item that was declined because of nothing to do is shown to the person who released it or started its run
- [ ] #3 No text of an agent or a stranger is in a mail
- [ ] #4 Each of the three has a test, and docs/admin/alerts.md describes the new alerts
<!-- AC:END -->
