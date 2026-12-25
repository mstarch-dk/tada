# ADR-0006: Supported and refused task types for the MVP

- **Status:** Accepted
- **Date:** 2026-12-18
- **Deciders:** Martin Starch

## Context

Some work needs checks that tada will not have in the MVP: whether a migration is safe for existing data, what an infrastructure change will destroy, how a page looks. An agent would still produce a pull request for such work, and the gates would pass, because none of them looks at the risk. A clear refusal is better than a poor result that looks checked.

[Plan v3, section 3.3](../../plans/01-platform-plan-v3.md#33-supported-task-types-explicit-scope) lists supported and refused types. It leaves open how tada recognises a refused type, what the requester is told, and when a type may be added. The choice of the pilot repository (TASK-1.27) needs the list, because it counts past issues of the supported types.

The MVP is the end of phase 3. Phase 1 has only a fixed flow for bug fixes.

## Decision

**tada accepts five types of work, each with a condition that a check can confirm. Everything else is refused, including types that nobody has thought of. The decision is made twice: on the request before an agent starts, and on the changed files before a pull request is promoted.**

### Supported

| Type | Accepted when | Checked by | From phase |
| --- | --- | --- | --- |
| **Bug fix** | The wrong behaviour can be shown by an automated test | A test that fails before and passes after, and that the fixer cannot edit | 1 |
| **Small feature** | One repository, acceptance criteria confirmed by a person, and within the size limit | Every criterion is linked to a test or to a person's confirmation | 2 |
| **Test addition** | Only test files change | Tests pass on the current code; changed code is mutated where the language allows, to see whether they catch it | 2 |
| **Refactoring** | Behaviour stays the same, and existing tests cover the code | Existing tests pass unchanged | 2 |
| **Dependency upgrade** | The package is already used; only its version changes, with the code changes that this needs | Full test suite, dependency and licence scan | 3 |

- **Size limit:** 400 changed lines, not counting tests, lock files and generated code. This number is a starting value, to be set again from the baseline of phase 0.5. Larger work is split. *Note 2026-12-25, decided by the owner: a change over it is not refused. The gate `changed_lines` only warns ([ADR-0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md)).*
- **Documentation** may change as part of a supported task. A task with only documentation is not supported yet, because no gate checks whether the text is true.
- **A new dependency** needs a person's approval in every type (threat T15, TASK-2).

### Refused

| ID | Type | Reason | Recognised in the changed files by |
| --- | --- | --- | --- |
| R1 | **Database migrations** and other changes to stored data | Tests run on an empty or small database. They do not show locks, lost data or a failed rollback in production | Migration directories, schema files |
| R2 | **Infrastructure and deployment:** Terraform, Helm, Kubernetes manifests, and applying any of them | No gate reads a plan of what will be changed or destroyed. Merging often applies the change at once | `*.tf`, chart and manifest directories |
| R3 | **Changes across repositories** | A run sees one repository. The order of merging and a common test do not exist | Not visible in one diff; decided on the request |
| R4 | **UI work that must be judged by eye:** layout, styling, animation | Unit tests do not see a broken layout, and there is no gate with screenshots | Style sheets and other paths set per repository |
| R5 | **Security-sensitive code:** login, permissions, cryptography, secrets, sessions | A mistake passes the tests and is expensive. It needs a design review by a person, for which the MVP has no step | Paths set per repository, and imports of cryptographic packages |
| R6 | **Protected paths:** CI configuration, gates, CODEOWNERS and the rest of the list in TASK-1.25 | An agent must not change what judges it (threat T17) | The protected-path list |
| R7 | **Everything else,** such as performance work, research, or documentation only | No gate can tell whether the result is good | No supported type fits |

Three limits are stricter than the plan:

- **R1 covers every migration,** not only those "affecting production data". tada cannot know which databases exist.
- **R2 covers changes to the files,** not only applying them, because a merge often applies them.
- **R5 has no exception for a human design review,** because the MVP has no step that could record one. *Note 2026-12-25: a person can now approve in spite of four gates, and a refused type is not among them. `changed_files` blocks as before ([ADR-0046](0046-a-person-can-approve-a-change-in-spite-of-four-gates.md)).*

Logic in a user interface is supported when a headless test can check it. A task that contains both kinds is split: a person writes the migration, and tada changes the code after it is merged.

### How it is enforced

1. **On the request.** Triage picks a type, or none. In phase 1 the maintainer who starts the run does this by hand. From phase 2 the `requirements-analyst` proposes it and fixed rules decide. A refused item becomes `declined`, or goes to a person, and no sandbox is started.

   *Note 2026-12-25, TASK-21.14, decided by the owner: fixed rules read the text of an item, without an analyst and without a model. What they recognise holds back the release and a start by hand, with the message below, until the operator who releases says with a reason that the rule is wrong. That is no exception for the task: it says that the text is no such work, it ends when the text changes, and the check on the changed files stays as it is. For R6, tada asks whether the work can be done without the file. The rules look for a verb with the thing, because the thing alone was in 96 of 160 texts of tada's own backlog. So they also miss work, and the second check finds that.*
2. **On the changed files.** A gate compares the paths in the diff with the table. This step does not trust the request or the agent: an issue can be mislabelled, and an agent can wander into a migration. A hit stops the promotion and gives the same message. The paths are stored per repository in `platform-config`, which is itself protected. Until this gate exists in phase 2, the person who approves the promotion checks the table, and R6 is enforced by branch protection.

   *Note 2026-12-20, TASK-12.9 [Basic gates]: the gate exists since phase 1, see [ADR-0023](0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md). The lists are in [`definitions/refused-files`](../../definitions/refused-files/common.yaml) until `platform-config` exists.*

Nobody can override a refusal for a single task, not with a label either. A person does the work without tada, or the type is added as described below.

### Messages

The text is fixed, and an agent does not write it: it appears on GitHub, and free text from an agent could carry private data or hostile links (threat T12). Only the parts in braces are filled in: `{paths}` from the diff, `{path}` from the repository's configuration. A message at step 1 leaves out the sentence with `{paths}`.

Every message starts with **"tada did not take this task."** and ends with **"Nothing was changed in your repository."**

| ID | Text in between |
| --- | --- |
| R1 | It needs a database migration or changes stored data. tada cannot check whether that is safe for your existing data. Affected files: {paths}. *What you can do:* write and merge the migration yourself, then open a task for the code that uses it. |
| R2 | It changes infrastructure or deployment. tada cannot check what such a change would replace or delete. Affected files: {paths}. *What you can do:* make this change yourself. If application code must change too, open a separate task for that part. |
| R3 | It needs changes in more than one repository, and tada works in one at a time. *What you can do:* open one task per repository, and start the next one when the change it depends on is merged. |
| R4 | The result has to be judged by eye, and tada only checks what a test can measure. Affected files: {paths}. *What you can do:* make the visual change yourself. If logic behind it must change, open a task that describes the expected behaviour. |
| R5 | It touches security-sensitive code, such as login, permissions or cryptography. This needs a design review by a person, which tada does not support yet. Affected files: {paths}. *What you can do:* have someone who knows this code make the change. tada can add tests for the current behaviour in a separate task. |
| R6 | It changes files that control how tada's work is checked, such as CI configuration. tada never changes these. Affected files: {paths}. *What you can do:* make this change yourself. The list of protected files is in {path}. |
| R7 | It does not fit a type of work that tada supports: bug fix, small feature, added tests, refactoring or dependency upgrade. *What you can do:* describe it as one of these with a result that a test can check, or do it without tada. |

Work of a supported type that misses its condition, for example a bug that no test can show, is not refused. tada asks for the missing information (`needs_info`) or proposes to split it.

### Adding a type later

A new type needs an ADR, accepted by the owner, that shows all of these:

1. **The risk has a gate.** For each reason in the table above there is a check that would catch it, with a bad example that the check has stopped. A model's opinion alone is not enough.
2. **Evaluation cases:** at least 20 frozen tasks of the type from real history, including some that must be refused or fail. Agents cannot see the hidden checks.
3. **Results:** three runs per case. The success rate over all three runs is not lower than that of the weakest supported type, and no bad example passes all gates.
4. **A trial without publishing:** shadow mode on real tasks, read by a person.
5. **A budget per task, a risk tier that requires human approval, and a way to undo a bad merge.**
6. **Removal is easy:** one setting turns the type off, per repository.

The numbers in points 2 and 3 are starting values.

Likely gates for the refused types: R1, the migration run on a copy with realistic size, and back again; R2, a person approves the output of a plan; R3, linked pull requests with a common test; R4, screenshots compared before and after; R5, a recorded design review. R6 is never added. The retrospective agent of phase 5, which proposes changes to `platform-config`, is not a task type and has its own rules (threat T17).

*Note 2026-12-22, decided and not built yet: the types of phase 1 and 2 share one general pipeline ([ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). The refused types stay as they are.*

## Consequences

- **The pilot repository is judged by this table.** TASK-1.27 counts only past issues of the supported types. A repository whose work is mostly UI or migrations is a poor pilot.
- **The baseline of phase 0.5 uses the same types,** otherwise the comparison is unfair. The refused items are counted as well, since they show which type to add first.
- **Phase 2 gets more work:** a gate on changed paths, path lists per repository, and the fixed messages.
- **Some harmless tasks are refused,** for example a small feature that needs a new column. People have to split these.
- **tada's own repository** contains migrations, charts, CI and gates, so many of its tasks fall under R1, R2 and R6.
- Section 3.3 of the plan has a note about the three stricter limits.

## Alternatives considered

- **Accept everything and rely on human review:** simplest, but review is the scarce resource, and a reviewer sees green gates that never looked at the risk.
- **Only bug fixes in the MVP:** the safest, and true for phase 1. It would leave the pilot with too few tasks, and features are needed to learn about acceptance criteria.
- **Warn instead of refuse:** warnings are soon ignored, and the poor result still costs money and review time.
- **The plan's wording for R1, R2 and R5,** with exceptions for harmless migrations, unapplied infrastructure changes and reviewed security changes: all need a judgement that tada cannot make or record yet.
- **Decide only on the request:** cheaper, but trusts text that strangers may have written.

## Revisit trigger

- The baseline of phase 0.5 shows that more than a third of the pilot's suitable backlog is refused, or that the size limit is wrong.
- One refused type makes up most refusals over three months.
- A change of a refused type gets through both checks.
- The phase 2 gates are ready. Then check that each condition in the first table is really enforced.
