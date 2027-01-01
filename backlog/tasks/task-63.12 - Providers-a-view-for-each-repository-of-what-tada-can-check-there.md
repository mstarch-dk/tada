---
id: TASK-63.12
title: 'Providers: a view for each repository of what tada can check there'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-31T09:58:14Z'
updated_date: '2027-01-01T19:08:38Z'
field_updated_at:
  status: '2027-01-01T19:08:38.354Z'
  assignee: '2027-01-01T15:40:41.776Z'
  content: '2027-01-01T18:40:08.125Z'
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
  - at: '2027-01-01T15:40:41Z'
    from: To Do
    status: In Progress
  - at: '2027-01-01T18:40:08Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2027-01-01T19:08:38Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A language provider advertises its capabilities in one list with levels (63.7 [Pipeline on C# and TypeScript], ADR-0053). A person sees them with a change, but not before: whoever connects a repository or releases an item does not learn that tada can compare tests there only by file, or cannot read its packages.

The owner asked on 2026-12-31 that the capabilities can also be communicated in the product.

The languages of a repository come from its files and are only for people to read. No gate may depend on them: by ADR-0053, all providers count in every repository.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The page of a repository shows, for each language in it, what tada can check, at which level, and what a missing capability means for the work
- [x] #2 The command line and the readiness report show the same
- [x] #3 The words come from the list of capabilities, and no page names a language itself
- [x] #4 No gate depends on which languages were found
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Found before the plan: there is no page of a repository. The nearest is its backlog, with the sub-page Reviews. api has no files of a repository; only integrations has a clone of each, and looks at main every minute.

Without an answer of the owner:
1. internal/language: each ability gets a title, and each level below the best one says what that means for the work, beside the words that are there. A function counts the files of each provider in a list of paths, by the ending and by the files that name packages. What package managers installed does not count. Endings that no provider knows are counted too, so that a language without a provider is not silent.
2. integrations counts when main of a repository has a new commit, and stores only numbers and endings (a new table, migration 00066, because 00065 is taken by pull request 240). A failure there stops nothing. The levels are not stored: api works them out from the providers, so they are always those of the version that runs.
3. RepositoryService gets one call for reading, for every role: the languages of a repository with their capabilities, the commit, and when it was counted.
4. Criterion 4: a test that fails if a gate, the pipeline or the promotion of a change reads what was counted.

After the answers (Q1 to Q4):
5. The page, with a link from the backlog and from the page where items are released; the command; and the section in the readiness report, after pull request 239 is merged, before its required checks.
6. A test that no page and no command names a language, with the words of the providers, as for the core.
7. The change of ADR-0053, docs/languages.md, docs/guide, docs/admin/repositories.md, internal/environment/README.md, web/README.md, the diagrams of services and schema, CHANGELOG.
8. make check, and the pull request ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built on 2027-01-01, pull request 241.
- Criterion 1: the page "What tada can check" of the backlog of a repository, with a link on the page where items are released. Seen in a browser with the counts of tada itself (four languages) and made-up answers of the server, not on the local stack.
- Criterion 2: tada repositories checks, and a section in the readiness report. Only the report of dotnet-node-bookings was made again (Q4); the others get the section when they are next made.
- Criterion 3: all words come from internal/language. TestPages and TestCore fail if a page or the command names a language. TestPages leaves out "go" and "node", which are also ordinary words.
- Criterion 4: only api has the right to read the counts in Postgres (TestEachServiceIsRefused), and TestOnlyForPeople names the few files that may use them.
- Files are counted by integrations when main has a new commit, and again by each new version of tada. Endings that no provider knows are shown too.
- make check: all nine required suites passed on 96e0b5ae (web-test, auth-test, scoreboard-test, backlog-test, migrations-test, dev-e2e, promotion-test, gates-test, environment-test). It did not record them, because two files of web/ changed meanwhile; web-test passed again after that. kind-e2e was recommended and not run.
- Seen once: a test in waiting.test.tsx waits one second for the page, and failed while another session loaded the machine. It passed in the four runs after that.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2027-01-01T15:46:45Z by @claude

> May ADR-0053 change in three places? (a) Decision 2 gets this at its end: "Which languages a repository has is only shown to people, and no gate asks for it." (b) Decision 3, last sentence: "Gates decide by the level, and people see it for each repository and with the change." (c) The alternative "Finding out the language of a repository." becomes "Letting gates decide by the languages found in a repository.", with the same text after it. Recommended: yes, because the ADR says today that tada does not find out languages, and after this task it counts them for people.

Answered 2027-01-01T17:32:06Z by @martin

> Yes (owner, 2027-01-01), as recommended.

### Q2

Asked 2027-01-01T15:46:48Z by @claude

> Where is the page? There is none for a repository itself. Recommended: a page "What tada can check" beside "Reviews" of the backlog of the repository, with a link on the page where items are released. On the command line: tada repositories checks <owner/name>.

Answered 2027-01-01T17:32:08Z by @martin

> Yes (owner, 2027-01-01), as recommended.

### Q3

Asked 2027-01-01T15:46:50Z by @claude

> Should the page and the command also show the required checks on GitHub that tada does not do, which 63.8 adds to the readiness report? Recommended: yes, as a second part, because it answers the same question before the work begins. It needs only what 63.8 stores already.

Answered 2027-01-01T17:32:12Z by @martin

> Yes (owner, 2027-01-01), as recommended.

### Q4

Asked 2027-01-01T15:46:53Z by @claude

> Which readiness reports are made again with the new section? Recommended: only that of dotnet-node-bookings, which has two languages and is quick. The others get the section when they are next made, so the heavy tests of market-radar and sharpquill do not run for it.

Answered 2027-01-01T17:32:16Z by @martin

> Yes (owner, 2027-01-01), as recommended.
<!-- SECTION:QUESTIONS:END -->
