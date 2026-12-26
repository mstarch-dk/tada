# ADR-0030: A small definition language of four kinds and seven steps

- **Status:** Proposed
- **Date:** 2026-12-22
- **Deciders:** Martin Starch, by merging it

## Context

The bug-fix flow of phase 1 is fixed code. [Plan v3, section 4](../../plans/01-platform-plan-v3.md#4-definition-layer) wants agents, pipelines, gates and prompts as versioned YAML, so that they can be changed, compared and evaluated without a change to the code that runs them. Principle 12 says to keep that language small. The [threat model](../threat-model.md#lethal-trifecta-per-agent-role) asks for a check of the lethal trifecta when a definition is loaded.

Six tasks of phase 2 build on the language directly, so a mistake in it is costly. Adding a field later is easy; removing one is not.

## Decision

**There are four kinds of definitions: agent, pipeline, gate and prompt. A pipeline has exactly seven kinds of steps. A definition says what may happen and in which order; how it happens stays code. One mistake in one file refuses the whole set.**

*Note 2026-12-25, 21.23 [General pipeline]: there is a fifth kind, `guide`. It is advice for one type of work, as a file in the sandbox that the agent can read ([ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). An agent names its guides, and no gate can. They are definitions, so that they are signed and in the manifest of a run like a prompt.*

| Step | What it means |
| --- | --- |
| `agent` | An agent works in a new sandbox. tada stores its outputs and commits its diff |
| `loop_until` | Repeats its steps until every gate in it has passed, at most `max_rounds` times |
| `gate` | Runs gates for one tree, in stages. The next stage begins only if the one before passed |
| `human_approval` | Puts the judged tree in staging, and waits for a person to approve exactly this tree |
| `await_input` | Shows the questions of the agent before it, and lets that agent go on with the answers. *Note 2026-12-24, 21.15 [Clarification loop]: also its plan. The field `timeout_hours` is gone, because a wait has no time limit ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md))* |
| `promote` | Opens the pull request with the approved tree |
| `pr_followup` | Repeats its steps when a check fails or a maintainer comments on the pull request |

1. **Two checks, one result.** JSON Schemas in [definitions/schemas](../../definitions/schemas) describe the form, also for editors. [internal/definition](../../internal/definition/README.md) checks what a schema cannot express. Every error has the form `file:line: rule: text`.
2. **Steps run one after the other.** There are no conditions and no expressions. A step that cannot go on gives the run to a person.
3. **Data flows by artifact.** An agent or gate names each artifact that it reads, and whether it is required. The newest of its kind counts. The validator refuses a required one that no earlier step makes.
4. **Text of others is always marked.** A prompt can only name an artifact, such as `{{work-item}}`. tada puts it between marks, as today. There is no way to insert it without them.
5. **Rights are stated in full.** An agent lists its right on the repository, tools, extra addresses, budget and output. Each has to be there, also when it is empty, so a reviewer sees it.
6. **The model is named, or chosen at the start.** Independence compares families of models, and holds for the fallback too. It cannot be shown for a model that somebody chooses later, so both sides must then name theirs. A `reviewer` must be independent of the `implementer`, whether its definition says so or not. *Note 2026-12-23, TASK-21.30 [Model for each role]: both sides can be chosen later, because the start checks the models that the run will really use ([ADR-0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)).*

### The lethal trifecta

| Rule of the threat model | What the validator does |
| --- | --- |
| 1. Declared and derived again | Derives each part from tools, extra addresses, the right on the repository and the inputs. A difference is an error, in both directions and also for a pipeline |
| 2. No way out for a starter role | Refuses a tool with an outbound channel, and every extra address |
| 3. A person releases what outsiders can read | `promote` needs a `human_approval` that shows the diff, after the last change. Questions are shown in tada only |
| 4. Taint is inherited | The output of an agent counts as untrusted content |
| 5. Judged alone and together | Refuses all three parts in one agent, and in all agents of one pipeline |

What a tool can do is a fact about the tool, so it is in tada's catalog and not in a definition. **An unknown tool is refused.** A repository counts as private, because the validator cannot know whether it is public.

In version 1 every role is a starter role, and every input can carry text of an outsider. So no agent can have an outbound channel at all. Rules 1, 4 and 5 are checked nevertheless, for the first role for which this changes.

### What is left out

| Left out | Until |
| --- | --- |
| `parallel`, `fan_out`, `sub_pipeline`, own step kinds | A real pipeline needs one (plan v3) |
| The rule by which a gate passes, as CEL | TASK-21.7 [Gates as definitions]. Until then a gate names a check in the code. *Note 2026-12-22: built, see [ADR-0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md)* |
| Thresholds, quarantine lists and risk tiers | TASK-21.7 and 21.13 [Risk tiers] |
| A field to post questions on an issue | Somebody needs it. It must then have a release by a person (rule 3) |
| Other executors, roles and task types | They exist, or [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md) allows them |
| Versions and signatures in the file | TASK-21.4 [platform-config] adds them from outside, with the hash of the content |
| Anchors, aliases, tags and several documents in YAML | Not planned: a person could read them in another way than the program |

**These stay code,** because a definition could only make them wrong: recording how main behaves before the first agent, the commit of a patch, a new judgement when staging has moved, delivery to staging, repeats after a lost sandbox, and credentials.

*Note 2026-12-22, decided and not built yet: in the modes `auto` and `plan`, `promote` no longer needs a `human_approval` before it. The mode of an item says where a pipeline waits ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).*

*Note 2026-12-26, TASK-30.2 [Pull requests without an approval]: the definitions did not change. `promote` still needs a `human_approval` before it, and the choice at the start of a run, together with the permission of the repository, says whether that step waits. Rule 3 is checked at that start: the catalog says of each tool that reads private data whether a person marks what may be public, as for the items of the backlog. A pipeline with another such tool cannot start without an approval.*

## Consequences

- **The first pipeline is the flow of phase 1,** in [bugfix.yaml](../../definitions/pipelines/bugfix.yaml). Unit tests compare its gates, tries and prompt with the code. Nothing runs it before TASK-21.5 [PipelineInterpreter].
- **A model, check, tool or role is added in two places:** where it works, and in the catalog of the validator. Unit tests find a forgotten model, check or role.
- **The validator does not say which gates a pipeline needs.** A pipeline with one weak gate is valid. Definitions are protected paths, so the owner sees such a change.
- **A model chosen at the start excludes an independent reviewer.** The bug-fix pipeline of TASK-21.23 [Bug-fix pipeline v2] has to name its models. *Note 2026-12-23: no longer so, see [ADR-0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md).*
- **New dependency:** `santhosh-tekuri/jsonschema`, which also brings `golang.org/x/text` as a direct one. TASK-21.6 [Typed artifacts] can use it too.
- `language: 1` is in every file. A change that gives an existing file another meaning needs `language: 2`; a new optional field does not.
- No diagram in `docs/architecture/` changes, because the flow stays the same.

## Alternatives considered

- **Pipelines in Go.** No new language, and the compiler checks them. But each change needs a new version of the worker, and an evaluation cannot compare two of them side by side.
- **An existing language, such as that of GitHub Actions or Argo.** Known to many, but large. They run commands, and know nothing of approvals for a tree, taint or independence.
- **CUE or Starlark instead of YAML with JSON Schema.** Stronger checks in one place. A reviewer would have to evaluate a program to know what an agent may do.
- **Only a check in Go, without JSON Schema.** One dependency less, but no help in editors, and the form would be described nowhere but in code.
- **Explicit wiring of outputs to inputs, step by step.** Needed when two steps make the same artifact at the same time. Without parallel steps, "the newest" is enough.
- **Warnings beside errors.** Nobody would read them in a synchronisation that runs by itself.

## Revisit trigger

- A real pipeline cannot be written with the seven steps.
- Two steps must make the same kind of artifact, and a later one needs both.
- A role needs an outbound channel.
