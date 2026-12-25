---
id: TASK-37.2
title: 'Assistant: prepare a decision and hand over the link'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-25T08:40:37Z'
updated_date: '2026-12-25T09:20:04Z'
field_updated_at:
  status: '2026-12-25T09:20:04.349Z'
  assignee: '2026-12-25T09:20:04.349Z'
  content: '2026-12-25T09:20:04.349Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
After a conversation about what to release, the person has to find the same items again on the page. The assistant can do that part: it asks for the preview of the release, says what is missing, and gives the address of the page with the items chosen. The page of the release takes the items from its address already.

The decision itself never happens in the conversation. A model that reads texts of strangers can be misled, so its "the person said yes" proves nothing. The page has to show everything that counts, because the link may come from a misled assistant.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A tool says for chosen items or an epic what cannot be released and why, which requests are open or foreseen, and what holds up the start, and gives the address of the page with these items
- [ ] #2 The tools that read a run, a plan or a request give the address of the page where the person decides about it
- [ ] #3 No tool releases, approves or answers, and opening the address changes nothing until the person clicks, shown by a test
- [ ] #4 An address with hostile or unknown item numbers does no harm: the page shows them only as text, shown by a test
- [ ] #5 docs/assistants.md, the guide and threat T32 describe this, also that a link can come from a misled assistant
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
