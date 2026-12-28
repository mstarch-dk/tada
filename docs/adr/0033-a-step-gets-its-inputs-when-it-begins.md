# ADR-0033: A step gets its inputs when it begins, and can read nothing else

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2026-12-28, TASK-34.2: with parts of ADR-0041
- **Deciders:** Martin Starch

## Context

The steps of a run hand work to each other: a plan, a diff, results of gates, findings. What one agent writes is untrusted input for the next. An agent may also be under the control of an attacker, so whatever it says about itself does not count. And a run must not be able to read the work of another ([T14](../threat-model.md#t14-one-run-reaches-another)).

## Decision

**Steps hand over typed artifacts, and nothing else. When a step begins, tada fixes which ones it can read: the newest of each kind that its definition names. The database keeps this list, and every read is checked against it.**

1. **Six kinds have a JSON Schema with a version:** `plan`, `reproduction-test`, `diff`, `review-findings`, `gate-results` and `questions`. A write that does not match is refused. What is stored is what was checked.
2. **An artifact cannot change.** Services may only add rows. A step writes one artifact of a kind. The content is in object storage under its hash, which is compared at each read.
3. **What a step makes is stored before the step ends.** Gates write `gate-results` in the same transaction that ends their step, because gates that run again after a crash can say something else, and only one of the two may count.
4. **The mark `untrusted` comes from the step, and nobody can choose it when writing.** A step is untrusted if its definition says so, if it reads what people write, or if one of its inputs is untrusted.
5. **The worker writes the artifacts, and not the agent.** It takes the output of an agent out of the sandbox and checks it. The artifact `diff` is the whole change since the base of the run, as the commit that tada is about to push.
6. **A read names a run and a step,** from a token with an audience of its own. The answer for an artifact of another run is the same as for one that does not exist.

[internal/artifact](../../internal/artifact/README.md) has the code.

## Consequences

- **A repeated step sees the same inputs,** also when something newer exists. That fits the replays of Temporal.
- **What a step read can be looked up later.** It is deleted with the run.
- **No sandbox reads artifacts itself.** tada puts all inputs into the prompt or into files. The way to read them with a token exists in the code, and no service serves it. The first agent that needs it decides which one does.
- **`orchestrator-worker` could still replace an object,** because it has the right to write there. The next read notices it, and fails.
- **A change that is too large for an artifact ends the run** and goes to a person. The patch is kept.

## Alternatives considered

- **Look up the newest artifact at each read.** No list is needed. But a step that is repeated after a crash could read something else, and nobody could say later what it had read.
- **The list of artifacts in the run token.** Each service asks the database anyway whether the run is active, and the list would not be kept.
- **Signed addresses of object storage.** They work until they expire, also after the run has ended, and sandboxes would need a way to the storage.
- **The content in Postgres.** One store less. But a diff can have 20 MB.
- **Object lock for the bucket.** The storage itself would refuse a change. But expired runs must be deleted ([ADR-0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)), and the hash already shows a change.
- **Let the agent write artifacts.** It would learn at once what is wrong. It also opens a way in from the sandbox.

## Revisit trigger

- An agent must fetch an artifact itself, or write one.
- Two steps run at the same time and make the same kind of artifact.
- A step has to read an artifact of another run.
