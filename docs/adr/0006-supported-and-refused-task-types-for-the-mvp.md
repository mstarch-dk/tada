# ADR-0006: Supported and refused task types

- **Status:** Accepted
- **Date:** 2026-12-18
- **Changed:** 2026-12-28, TASK-34.2
- **Not built:** dependency upgrades as a type of their own (phase 3), and mutation of code that new tests cover (21.11 [Coverage and mutation])
- **Deciders:** Martin Starch

## Context

Some work needs checks that tada does not have: whether a migration is safe for existing data, what an infrastructure change will destroy, how a page looks. An agent would still produce a pull request for such work, and the gates would pass, because none of them looks at the risk. A clear refusal is better than a poor result that looks checked.

## Decision

**tada accepts five types of work, each with a condition that a check can confirm. Everything else is refused, including types that nobody has thought of. The decision is made twice: on the text of an item before an agent starts, and on the changed files before a change is promoted.**

### Supported

| Type | Accepted when |
| --- | --- |
| **Bug fix** | The wrong behaviour can be shown by an automated test |
| **Small feature** | One repository, with acceptance criteria that a person accepted at the release. At most 400 changed lines is a rule of thumb, and a larger change only gets a warning. *The number is a starting value* |
| **Test addition** | Only test files change |
| **Refactoring** | Behaviour stays the same, and existing tests cover the code |
| **Dependency upgrade** | The package is already used; only its version changes, with the code changes that this needs |

- [ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) says which checks each type gets.
- **Documentation** may change as part of a supported task. Alone it is not supported, because no gate checks whether the text is true.
- **Work of a supported type that misses its condition** is not refused. tada asks for what is missing, or proposes to split it.

### Refused

| ID | Type | Reason | Recognised in the changed files by |
| --- | --- | --- | --- |
| R1 | **Database migrations** and other changes to stored data | Tests run on an empty or small database. They do not show locks, lost data or a failed rollback in production | Migration directories, schema files |
| R2 | **Infrastructure and deployment:** Terraform, Helm, Kubernetes manifests, and applying any of them | No gate reads a plan of what will be changed or destroyed. Merging often applies the change at once | `*.tf`, chart and manifest directories |
| R3 | **Changes across repositories** | A run sees one repository. The order of merging and a common test do not exist | Not visible in one diff; decided on the request |
| R4 | **UI work that must be judged by eye:** layout, styling, animation | Unit tests do not see a broken layout, and there is no gate with screenshots | Style sheets and other paths set per repository |
| R5 | **Security-sensitive code:** login, permissions, cryptography, secrets, sessions | A mistake passes the tests and is expensive. It needs a design review by a person, for which tada has no step | Paths set per repository, and imports of cryptographic packages |
| R6 | **Protected paths:** CI configuration, gates, CODEOWNERS and the rest of [ADR-0016](0016-protected-paths-and-dogfooding-rules.md) | An agent must not change what judges it (T17) | The protected-path list |
| R7 | **Everything else,** such as performance work, research, or documentation only | No gate can tell whether the result is good | No supported type fits |

**R1 covers every migration,** because tada cannot know which databases exist. Logic in a user interface is supported when a headless test can check it. A task that contains both kinds is split: a person writes the migration, and tada changes the code after it is merged.

### How it is enforced

1. **On the text of an item,** at the release and at a start by hand. Fixed rules read it, without a model. They look for a verb with the thing, because the thing alone was in 96 of 160 texts of tada's own backlog. So they miss some work, and the second check finds that. A person who releases can say, with a reason, that a rule is wrong about this text.
2. **On the changed files.** The gate `changed_files` compares the paths with [the lists](../../definitions/refused-files/common.yaml), which a repository can extend. It trusts neither the item nor the agent.
3. **Nobody can override a refusal for a single task.** A person does the work without tada, or the type is added as below.
4. **The [messages](../../definitions/refused-files/refused.go) are fixed text,** because free text of an agent could carry private data or hostile links (T12). Each says what a person can do instead.

### Adding a type later

It needs a change of this ADR, accepted by the owner, that shows all of these:

1. **The risk has a gate.** For each reason in the table there is a check that would catch it, with a bad example that it has stopped. A model's opinion alone is not enough. Agents cannot see the hidden checks.
2. **Evaluation cases:** at least 20 frozen tasks from real history, including some that must be refused or fail.
3. **Results:** three runs per case. The success rate is not lower than that of the weakest supported type, and no bad example passes all gates.
4. **A trial without publishing,** on real tasks and read by a person.
5. **A budget per task, an approval by a person for each change, and a way to undo a bad merge.**
6. **Removal is easy:** one setting turns the type off, per repository.

*The numbers are starting values.* R6 is never added.

## Consequences

- **A repository whose work is mostly UI or migrations gets little from tada.**
- **Some harmless tasks are refused,** for example a small feature that needs a new column. People have to split these.
- **tada's own repository** contains migrations, charts, CI and gates, so many of its tasks fall under R1, R2 and R6.

## Alternatives considered

- **Accept everything and rely on human review.** Review is the scarce resource, and a reviewer sees green gates that never looked at the risk.
- **Only bug fixes:** the safest. It leaves too few tasks, and features are most of the real work.
- **Warn instead of refuse:** warnings are soon ignored, and the poor result still costs money and review time.
- **Exceptions for harmless migrations or reviewed security changes:** they need a judgement that tada cannot make or record.
- **Decide only on the request:** cheaper, but trusts text that strangers may have written.

## Revisit trigger

- More than a third of the suitable work of a repository is refused.
- One refused type makes up most refusals over three months.
- A change of a refused type gets through both checks.
