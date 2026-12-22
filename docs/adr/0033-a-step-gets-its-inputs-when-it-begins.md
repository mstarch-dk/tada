# ADR-0033: A step gets its inputs when it begins, and can read nothing else

- **Status:** Proposed
- **Date:** 2026-12-22
- **Deciders:** Martin Starch, by merging it

## Context

In phase 2, the steps of a run hand work to each other: a plan, a test, a diff, findings. [Plan v3, section 8.2](../../plans/01-platform-plan-v3.md#82-context-and-state-between-agents) wants typed artifacts that never change as the only handoff, and steps that read only what they declare. [ADR-0030](0030-a-small-definition-language-of-four-kinds-and-seven-steps.md) has the declaration. Until now nothing enforced it, and no run could read an artifact. So the [threat model](../threat-model.md#t14-one-run-reaches-another) could not show that a run cannot read those of another.

What one agent writes is untrusted input for the next. An agent may also be under the control of an attacker, so whatever it says about itself does not count.

## Decision

**When a step begins, tada fixes which artifacts it can read: the newest of each kind that its definition names. The database keeps this list. Every read is checked against it, with the run and step from the run token.**

1. **Six kinds have a JSON Schema with a version:** `plan`, `reproduction-test`, `diff`, `review-findings`, `gate-results` and `questions`. A write that does not match is refused. What is stored is what was checked, in one form.
2. **An artifact cannot change.** Services may only add rows. A step writes one artifact of a kind. The content is in object storage under its hash, which is compared at each read.
3. **The mark `untrusted` comes from the step, and nobody can choose it when writing.** A step is untrusted if its definition says so, if it reads what people write, or if one of its inputs is untrusted. What is written without this package counts as untrusted.
4. **A token names a run and a step.** It has its own audience, `artifacts`. The answer for an artifact of another run is the same as for one that does not exist.
5. **A sandbox can only read.** `orchestrator-worker` takes the output of an agent out of the sandbox, as it does with patches, and stores it.

[internal/artifact](../../internal/artifact/README.md) has the code.

## Consequences

- **A repeated step sees the same inputs,** also when something newer exists. That fits the replays of Temporal.
- **What a step read can be looked up later,** in `step_inputs`. It is deleted with the run.
- **No service serves the HTTP handler yet.** Today tada puts all inputs into the prompt, so no sandbox needs it. The first agent that has to fetch one decides which service serves it, and opens the way from the sandbox.
- **The rules hold for steps that use the package.** The bug-fix flow of phase 1 does not. TASK-21.5 [PipelineInterpreter] and TASK-21.7 [Gates as definitions] adopt it.

  *Note 2026-12-22, built by TASK-21.26 [Connect the interpreter]: the steps of a run now hand over `diff` and `gate-results` ([ADR-0041](0041-steps-hand-over-typed-artifacts-and-budgets-only-lower-limits.md)).*

- **`orchestrator-worker` could still replace an object,** because it has the right to write there. The next read notices it, and fails.
- **The mark changes nothing by itself.** The validator already treats every output of an agent as untrusted. A person or a later rule can use the mark.
- Changed diagrams: [agent-run.md](../architecture/agent-run.md) and [schema.md](../architecture/schema.md).

## Alternatives considered

- **Look up the newest artifact at each read.** No table is needed. But a step that is repeated after a crash could read something else, and nobody could say later what it had read.
- **The list of artifacts in the run token.** No question to the database. But each service asks the database anyway whether the run is active, and the list would not be kept.
- **Signed addresses of object storage.** No service in between. They work until they expire, also after the run has ended, and sandboxes would need a way to the storage.
- **The content in Postgres.** One store less. A diff can have 20 MB, and large contents go to object storage in tada.
- **Object lock for the bucket.** The storage itself would refuse a change. But expired runs must be deleted ([ADR-0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)), and the hash already shows a change.
- **Let the agent write through the handler.** It would learn at once what is wrong with its output. It also opens a way in from the sandbox, which nothing needs yet.

## Revisit trigger

- An agent must fetch an artifact itself, or write one.
- Two steps run at the same time and make the same kind of artifact (ADR-0030).
- A step has to read an artifact of another run, such as for the retrospective of phase 4.
