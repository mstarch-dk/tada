---
id: TASK-38
title: Publish the documentation site on GitHub Pages
status: Done
assignee:
  - '@claude'
created_date: '2026-12-25T11:37:46Z'
updated_date: '2026-12-25T12:08:05Z'
field_updated_at:
  status: '2026-12-25T11:59:16.920Z'
  assignee: '2026-12-25T11:37:57.775Z'
  content: '2026-12-25T12:08:05.792Z'
labels:
  - documentation
dependencies:
  - TASK-35.4
modified_files:
  - .github/workflows/docs.yml
  - README.md
  - docs/README.md
  - docs/checks.md
  - dev/README.md
priority: medium
type: docs
ordinal: 123000
workflow_history:
  - at: '2026-12-25T11:37:47Z'
    status: To Do
  - at: '2026-12-25T11:37:57Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T11:41:28Z'
    checked: {ac: [2, 3, 4]}
  - at: '2026-12-25T11:58:29Z'
    checked: {ac: [5]}
  - at: '2026-12-25T11:59:16Z'
    from: In Progress
    status: Done
    checked: {ac: [1]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
make docs-site builds a site that only somebody with a checkout, Go and Docker can read. TASK-35.4 left hosting to the owner, who asked for it on 2026-12-25. The repository is public, so everything on the site can be read on GitHub already, including the runbooks and the threat model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A push to main that changes a document publishes the site, and a change of backlog/ alone does not
- [x] #2 A pull request that changes the generator, the diagram script or the workflow builds the site without publishing it
- [x] #3 Only the publishing job has write permissions, and every action is pinned by commit
- [x] #4 The documentation names the address and says how the site is published
- [x] #5 On the published site, search, diagrams, dark mode, a page below repo/, a link to code and a narrow screen work
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. .github/workflows/docs.yml: a build job that can only read runs make docs-site, and a job for main alone publishes dist/docs. A pull request that changes the generator, the diagram script or the workflow only builds.
2. Name the address and the workflow in README.md, docs/README.md, docs/checks.md and dev/README.md.
3. Draft pull request; make check; see the build pass on a runner of GitHub.
4. After the merge, and after asking the owner: set the source of Pages to GitHub Actions, start the workflow, set the homepage of the repository.
5. Look at the published site.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Crawled the local site below /tada/, as Pages serves it: 205 addresses, none broken. The diagrams in docs/architecture stay as they are: Pages shows documents of the repository, and no part of tada connects to it.

The site was built on a runner of GitHub in 1m16s, without publishing. make check passed on 58fd903 with an empty XDG_CONFIG_HOME. Without that, TestMessage in cmd/tada fails on a machine where tada is logged in as an assistant, because it reads the saved login; main has the same fault. Open: turn on Pages after the merge, then criteria 1 and 5.

The owner turned on Pages with the source GitHub Actions on 2026-12-25 through the assistant. The merge of pull request 133 published the site. Looked at the live site: 205 addresses, none broken; search, diagrams and dark mode in Chrome; five pages 390 pixels wide in a headless browser, none wider than the screen; links to code lead to the commit of the build.

TestMessage in cmd/tada, named as open in the summary, was already fixed on main with pull request 131.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The documentation is published on https://mstarch-dk.github.io/tada/ by .github/workflows/docs.yml after each push to main that changes it. The merge of pull request 133 published it, and the push of abf8070, which changed only backlog/, did not start the workflow. Open: TestMessage in cmd/tada fails on a machine that is logged in as an assistant, and has no task.
<!-- SECTION:FINAL_SUMMARY:END -->
