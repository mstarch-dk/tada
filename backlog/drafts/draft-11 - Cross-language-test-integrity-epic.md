---
id: DRAFT-11
title: Cross-language test integrity (epic)
status: Draft
assignee: []
created_date: '2026-12-29T19:46:43Z'
labels:
  - epic
  - languages
  - gates
dependencies: []
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The gate test_integrity compares the tests before and after a change, so that an agent cannot weaken one. For that it needs a reader for each language, which tells tests apart and follows helpers and names. Go and Python have one, and that for Python alone has about 2,000 lines. C# and TypeScript have none, and the owner decided on 2026-12-29 not to repeat this work for each language.

The value of the gate is not shown. On the replay set it stopped 2 of 8 right patches without a plan, and none of the 5 wrong ones (ADR-0045). existing_tests runs the old tests with the new code, in any language and without a reader.

Without a reader, criteria also cannot link a test to an acceptance criterion, and says "not shown" for each one.

Idea of the owner: a map of symbols that does not depend on a language. It keeps what exists in the code and how it is related, such as which test uses which helper. A small parser for each language fills it. The parts that are the same everywhere then exist once: comparing tests, following helpers, finding pure renames.

Start rule: the two changes in sharpquill of TASK-63 [Any kind of project] are merged, and real runs have given numbers.

To decide first:
- Is the gate worth keeping, also for Go and Python? tada outcomes counts how often it was open, approved and rejected. ADR-0046 says when it should only warn.
- Is the name of a test in the report enough for criteria? That would need no parser.

Features to refine into sub-tasks:
- A study of parsers, such as tree-sitter without cgo, or one in a sandbox. They read hostile files, and tada is built without cgo.
- The map: symbols, relations, and whether it is kept for a commit or made for each run.
- Go and Python on top of it, with the same results on the cheats and the replay set.
- C# and TypeScript, with the small parser only.
- Other uses, such as telling the reviewer what a change touches. Only if they prove useful.

Not in this epic: judging whether a new test is better than the old one.
<!-- SECTION:DESCRIPTION:END -->
