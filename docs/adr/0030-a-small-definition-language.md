# ADR-0030: A small definition language

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2026-12-28, TASK-21.19
- **Deciders:** Martin Starch

## Context

Agents, pipelines, gates and prompts should change without a change to the code that runs them, and two versions should be easy to compare. So they are YAML files. Whoever changes them decides what an agent may do, so a reader has to understand a file without running anything, and mistakes have to be found when it is loaded. The [threat model](../threat-model.md#lethal-trifecta-per-agent-role) asks for a check of the lethal trifecta there too.

Adding a field later is easy; removing one is not.

## Decision

**There are five kinds of definitions: agent, pipeline, gate, prompt and guide. A pipeline has exactly seven kinds of steps. A definition says what may happen and in which order; how it happens stays code. One mistake in one file refuses the whole set.**

| Step | What it means |
| --- | --- |
| `agent` | An agent works in a new sandbox. tada stores its outputs and commits its diff |
| `loop_until` | Repeats its steps until every check in it has passed, at most `max_rounds` times |
| `gate` | Runs gates for one tree, in stages |
| `await_input` | Shows the plan or the questions of the agent, and lets it go on with the answers. Whether it waits depends on the mode of the run |
| `human_approval` | Lets a person approve exactly this tree. Whether it waits depends on the mode and the permission of the repository ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)) |
| `promote` | Opens the pull request with the judged tree |
| `pr_followup` | Its steps answer a failed check, a comment of somebody who may write there, or a conflict with `main`, at most `max_rounds` times. Each time is a run of its own |

1. **Two checks, one result.** JSON Schemas describe the form, also for editors. [internal/definition](../../internal/definition/README.md) checks what a schema cannot express. Every error names file and line.
2. **Steps run one after the other,** without conditions. A step that cannot go on gives the run to a person.
3. **Data flows by artifact** ([ADR-0033](0033-a-step-gets-its-inputs-when-it-begins.md)). An agent or gate names each one that it reads. The newest of its kind counts.
4. **Text of others is always marked.** A prompt can only name an artifact, and tada puts it between marks. There is no way to insert it without them.
5. **Rights are stated in full.** An agent lists its right on the repository, tools, extra addresses, budget and output, also when one is empty, so that a reviewer sees it.
6. **A `reviewer` must be independent of the implementer,** which means another family of models. When a model is chosen at the start, the start checks it ([ADR-0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)).
7. **A `guide` is advice for one type of work,** as a file that the agent can read. No gate can depend on it.
8. **What a tool can do is a fact about the tool,** so it is in tada's catalog and not in a definition. An unknown tool is refused.

### The lethal trifecta

| Rule of the threat model | What tada does |
| --- | --- |
| 1. Declared and derived again | Derives each part from tools, addresses, the right on the repository and the inputs. A difference is an error, in both directions |
| 2. No way out for a starter role | Refuses a tool with an outbound channel, and every extra address |
| 3. A person releases what outsiders can read | `promote` needs a `human_approval` that shows the diff. If it does not wait, the permission of the repository replaces it, and the start checks that no tool reads private data that nobody has marked as public |
| 4. Taint is inherited | The output of an agent counts as untrusted |
| 5. Judged alone and together | Refuses all three parts in one agent, and in all agents of one pipeline |

Every role is a starter role today, so no agent can have an outbound channel at all.

### What is left out

- **`parallel`, `fan_out`, `sub_pipeline` and own kinds of steps,** until a real pipeline needs one.
- **Versions and signatures in the file.** They come from outside ([ADR-0036](0036-the-owner-signs-each-version-of-the-definitions.md)).
- **Anchors, aliases, tags and several documents in YAML.** A person could read them in another way than the program.
- **What a definition could only make wrong stays code:** recording how `main` behaves, the commit of a patch, repeats after a lost sandbox, and credentials.

## Consequences

- **A model, check, tool or role is added in two places:** where it works, and in the catalog of the validator. Unit tests find a forgotten one.
- **The validator does not say which gates a pipeline needs.** The minimum is in the code of the promotion ([ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)).
- `language: 1` is in every file. A change that gives an existing file another meaning needs `language: 2`; a new optional field does not.

## Alternatives considered

- **Pipelines in Go.** The compiler checks them. But each change needs a new version of the worker, and an evaluation cannot compare two of them side by side.
- **An existing language, such as that of GitHub Actions or Argo.** Large. They run commands, and know nothing of approvals for a tree, taint or independence.
- **CUE or Starlark.** Stronger checks in one place. A reviewer would have to evaluate a program to know what an agent may do.
- **Explicit wiring of outputs to inputs.** Without parallel steps, "the newest" is enough.
- **Warnings beside errors.** Nobody would read them in a synchronisation that runs by itself.

## Revisit trigger

- A real pipeline cannot be written with the seven steps.
- Two steps must make the same kind of artifact, and a later one needs both.
- A role needs an outbound channel.
