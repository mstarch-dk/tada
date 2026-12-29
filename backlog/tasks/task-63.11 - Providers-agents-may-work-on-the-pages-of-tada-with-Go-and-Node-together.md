---
id: TASK-63.11
title: 'Providers: agents may work on the pages of tada, with Go and Node together'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:40Z'
labels:
  - languages
  - environment
dependencies:
  - TASK-63.4
  - TASK-49
references:
  - docs/research/language-providers.md
  - definitions/environments/tada.yaml
  - definitions/refused-files/tada.yaml
parent_task_id: TASK-63
priority: low
type: feature
ordinal: 176000
workflow_history:
  - at: '2026-12-29T19:46:43Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-49 [tada on its own repository] refuses changes in web/, because the toolchain has no Node and nothing would check them. With toolchains from parts it can have both. It is a second proof of 63.4 in a real repository, and opens part of tada to its own agents.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The environment of tada builds, lints and tests web/ beside the Go code, and the readiness report is new
- [ ] #2 definitions/refused-files no longer refuses web/, and styles stay refused
- [ ] #3 Two sandboxes of tada still fit on the sandbox server
<!-- AC:END -->
