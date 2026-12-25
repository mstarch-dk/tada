---
id: TASK-37.2
title: 'Assistant: prepare a decision and hand over the link'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-25T08:40:37Z'
updated_date: '2026-12-25T09:34:05Z'
field_updated_at:
  status: '2026-12-25T09:34:05.028Z'
  assignee: '2026-12-25T09:20:04.349Z'
  content: '2026-12-25T09:34:05.516Z'
labels:
  - assistants
  - mcp
dependencies:
  - TASK-37.1
references:
  - cmd/tada/mcp.go
  - web/src/release.tsx
  - proto/tada/v1/release.proto
  - docs/threat-model.md
modified_files:
  - cmd/tada/agent-instructions.md
  - cmd/tada/item_database_test.go
  - cmd/tada/mcp.go
  - cmd/tada/mcp_cut.go
  - cmd/tada/mcp_database_test.go
  - cmd/tada/mcp_pages.go
  - cmd/tada/mcp_test.go
  - docs/adr/0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md
  - docs/assistants.md
  - docs/environments.md
  - docs/guide/README.md
  - docs/guide/backlog.md
  - docs/guide/commands.md
  - docs/threat-model.md
  - docs/user-stories.md
  - internal/auth/browser.go
  - internal/auth/database_test.go
  - internal/auth/services.go
  - internal/auth/sessions.go
  - internal/gen/proto/tada/v1/auth.pb.go
  - proto/tada/v1/auth.proto
  - web/src/backlog.tsx
  - web/src/edit.tsx
  - web/src/gen/tada/v1/auth_pb.ts
  - web/src/links.test.tsx
  - web/src/requests.tsx
parent_task_id: TASK-37
priority: medium
type: feature
ordinal: 120000
workflow_history:
  - at: '2026-12-25T08:40:37Z'
    status: To Do
  - at: '2026-12-25T09:20:04Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T09:34:05Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
After a conversation about what to release, the person has to find the same items again on the page. The assistant can do that part: it asks for the preview of the release, says what is missing, and gives the address of the page with the items chosen. The page of the release takes the items from its address already.

The decision itself never happens in the conversation. A model that reads texts of strangers can be misled, so its "the person said yes" proves nothing. The page has to show everything that counts, because the link may come from a misled assistant.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A tool says for chosen items or an epic what cannot be released and why, which requests are open or foreseen, and what holds up the start, and gives the address of the page with these items
- [x] #2 The tools that read a run, a plan or a request give the address of the page where the person decides about it
- [x] #3 No tool releases, approves or answers, and opening the address changes nothing until the person clicks, shown by a test
- [x] #4 An address with hostile or unknown item numbers does no harm: the page shows them only as text, shown by a test
- [x] #5 docs/assistants.md, the guide and threat T32 describe this, also that a link can come from a misled assistant
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. api tells the address of its pages: GetCallerResponse gets the field pages, from WEB_URL, empty where there are none. Reason: TADA_API is not always that address. The pilot serves no pages, and a cluster can be reached in another way. No new right.
2. cmd/tada: a tool can give addresses next to its answer. They stand above the mark, in words of tada, so that no cut and no text of a stranger touches them. read_run, read_change, read_plan and list_requests give the page of the decision. Numbers come from the server and are escaped. Without pages the answer says so.
3. New tool preview_release: PreviewRelease for items or an epic, without the long texts, so that no refused item is lost in a cut. The address names the items that the server returned. mayPullPackages is left out, because for an assistant it is always false.
4. Pages: a request that holds back no item had no page where it can be answered; the backlog page gets the form for these. Each request shows what it holds back, because a yes frees that.
5. Tests: address and cut, no pages, hostile text; on Postgres the preview and that nothing changed; on the pages that opening each address sends only reads, and that hostile or unknown numbers are shown as text.
6. Draft pull request at the first commit. docs/assistants.md, docs/guide, agent-instructions.md, T32, ADR-0035 note, user stories. No diagram: no service, connection, credential or place of a decision is new.
7. make check once, finalize the task, mark the pull request ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decided: (1) api tells the address of its pages (GetCaller, from WEB_URL), because TADA_API is not always that address and the pilot has no pages. (2) Addresses stand above the mark, in words of tada, so no cut and no text of a stranger reaches them. (3) The release address names the items that the server returned, and not the epic. (4) preview_release leaves out the long texts, so that no refused item is lost in a cut, and mayPullPackages, which api says about the caller and is always false for an assistant. (5) A request that holds back no item had no page with a form: the page of the backlog has it now. Each request shows what it holds back. (6) No diagram changed: no service, connection or credential is new.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada mcp has the new tool preview_release, and read_run, read_change, read_plan and list_requests give the address of the page where the person decides. assistantMay did not change.

Evidence: AC 1: TestAssistantPreparesRelease on Postgres, for an epic with an item that can be released, two that cannot, a request and a pause; TestMCPPages has 100 items from a stand-in api. AC 2: TestAssistantSaysWhatWaits and TestMCPPages, also for a server without pages. AC 3: TestMCPTools has the list of tools, TestAssistantIsRefused the refusals, TestAssistantPreparesRelease that the audit log and the history stay as they are, and links.test.tsx that opening each address sends only reads. AC 4: links.test.tsx with hostile, unknown and unreadable numbers. It found a label on the release page that did not make hidden characters visible, which is fixed. AC 5: docs/assistants.md, docs/guide, agent-instructions.md, T32, ADR-0035 and user stories. make check passed on 64fc7db, with web-test, auth-test, backlog-test and dev-e2e.

Not checked: a conversation of a real assistant with the new tool, the pages in a real browser, and a foreseen question through the tool. Left over: a misled assistant can name a page of somebody else that looks like tada; the guide says how to look at the address.
<!-- SECTION:FINAL_SUMMARY:END -->
