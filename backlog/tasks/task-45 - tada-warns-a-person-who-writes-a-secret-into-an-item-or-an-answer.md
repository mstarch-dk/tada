---
id: TASK-45
title: tada warns a person who writes a secret into an item or an answer
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T11:02:30Z'
updated_date: '2026-12-28T15:12:27Z'
field_updated_at:
  status: '2026-12-28T15:12:27.214Z'
  assignee: '2026-12-28T13:15:36.235Z'
  content: '2026-12-28T14:18:30.947Z'
labels:
  - security
  - backlog
dependencies: []
references:
  - docs/threat-model.md
modified_files:
  - CHANGELOG.md
  - cmd/tada/agent-instructions.md
  - cmd/tada/confirm.go
  - cmd/tada/confirm_database_test.go
  - cmd/tada/import.go
  - cmd/tada/session.go
  - docs/assistants.md
  - docs/guide/backlog.md
  - docs/guide/commands.md
  - docs/threat-model.md
  - internal/README.md
  - internal/auth/check.go
  - internal/auth/secrets.go
  - internal/auth/secrets_test.go
  - internal/backlogimport/README.md
  - internal/backlogimport/api.go
  - internal/backlogimport/database_test.go
  - internal/backlogimport/import.go
  - internal/backlogimport/import_test.go
  - internal/modelgateway/README.md
  - internal/redact/redact.go
  - internal/redact/redact_test.go
  - internal/rpc/rpc.go
  - proto/tada/v1/typed_secret.proto
  - web/README.md
  - web/src/App.tsx
  - web/src/api.ts
  - web/src/secrets.test.tsx
  - web/src/secrets.tsx
  - web/src/styles.css
  - docs/adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md
priority: low
type: feature
ordinal: 131000
workflow_history:
  - at: '2026-12-26T11:02:30Z'
    status: To Do
  - at: '2026-12-28T13:15:36Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T13:42:30Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-28T15:12:27Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threats T13 and T30. tada removes secrets with a known form from what agents write and from transcripts, but not from what a person types: an item, a comment or the answer to a question of an agent. That text goes to the agent and the provider of the model as it is, and stays in the database.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Text of a person with a secret of a known form is not stored until the person confirms it or takes it out
- [x] #2 This holds for the pages, the command line and the assistant of a person, and an assistant cannot confirm
- [x] #3 The secret itself is in no log and no error message
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. One check for every call of api, in internal/auth next to the check of roles. It reads every text of a request, so no client and no later RPC can go round it. Skipped are only calls that read or log in, and entries of a list that are taken out. A secret of a known form: nothing reaches the handler or the database, and the answer names the field and the kind, never the value.
2. The confirmation is a code from api for exactly this request: an HMAC with the token of the session. Another text, person or session needs another code. An assistant gets no code, and one that it sends is refused.
3. internal/redact keeps one list of forms, and each form gets a name. Find says which are in a text; what tada removed before does not count.
4. Errors: api removes known secrets from every error of a handler and from the log of internal errors.
5. Command line: asks in a terminal. Without one it prints the code, and TADA_CONFIRM_SECRET=<code> repeats the command. tada mcp never sends a code.
6. Import from Backlog.md: one question for the whole project, before anything is written. The trial run names the places without a server.
7. Pages: one dialog for all forms, in front of the transport. It names field and kind, begins on "Go back", works with keyboard and screen reader, and keeps what was written.
8. Tests on the three ways in, user docs, threat model T13 and T30, and O19.

Places where the text of a person is stored and can reach an agent or its model. Covered, because all go through api: item (title, description, criteria, plan, notes, summary, comments, questions, answers, links, labels, reasons), milestones, requests and their answers, defaults of a backlog, starting a run, plan and rework, messages, answers and comments to a run, pause, resume, takeover and hand-back, reasons of decisions, asking a model for criteria, and the import.

Not covered: code that a person hands back or pushes (the gates scan it for secrets, and tada must judge exactly these files); texts on GitHub (tada stores no comments from there); texts of agents (removed as before, nobody is there to ask); what is searched for (not stored).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Choices: the code covers the whole request with the version of the item, so tada asks again when the item changed. A changed text with a confirmed secret asks again. Taking an entry out of a list does not ask. No audit entry for a confirmation, because the history says who wrote the text. Code of a hand-back is left to the gate for secrets. At most 20 places are named. The script way is TADA_CONFIRM_SECRET, and not a flag, so that it works for every command and cannot be taken for a text.

Open for the owner: ADR-0027 says that what people write is stored as it is. The pull request has the proposed text.

Seen on the way, not changed: the tool ask of an agent stores question and reason without removing known secrets, unlike propose and note (internal/backlog/ask.go).

The owner accepted the proposed text for ADR-0027, passed on by the session that started this one. The ADR has it now, and nothing waits for a yes any more.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
api checks every text that a request would store, in front of all handlers, and refuses one with a secret of a known form until the person confirms exactly this request. The pages and the command line ask, scripts repeat the command with TADA_CONFIRM_SECRET, the import asks once, and an assistant is refused. Shown by TestConfirmSecret, TestTypedSecret* and secrets.test.tsx, with a search of the database and the log; the dialog also with the keyboard in a headless browser. make check passed on 7341c11, agentrun-test also with runsc.
<!-- SECTION:FINAL_SUMMARY:END -->
