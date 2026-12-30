# ADR-0032: A new workflow runs pipelines, and its history keeps the definition

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2026-12-28, TASK-21.34
- **Deciders:** Martin Starch

## Context

A pipeline is a definition ([ADR-0030](0030-a-small-definition-language.md)), and Temporal runs it. Temporal repeats a workflow from its history, for example after a restart. So neither a new version of the worker nor a changed definition may alter the order of a run that is under way. And the history should hold references and not contents, because it is small and not the place for private text.

## Decision

**The workflow `Pipeline` reads its definition once, and its history keeps it. Artifacts and texts stay out of the workflow.**

1. **The order is in [internal/interpreter](../../internal/interpreter/README.md),** which knows steps, rounds and continue-as-new, and nothing of git, gates or the database. What a step does is a handler for its kind, in [internal/pipeline](../../internal/pipeline/README.md).
2. **The steps of the pipeline are the only content in the history,** under 1 KB that tada wrote itself. Everything else is a reference or a short message for a person.
3. **Each step of an agent is a child workflow.** The agent works, again in a new sandbox if one is lost, and tada commits. Its id is that of the run with the step and the attempt.
4. **A workflow continues as new only at the start of a round.** No child and no activity is open then.
5. **What tada cannot do is refused before the run begins,** with the reason for a person, such as a `fallback` for a model.
6. **The workflow does not wait for an approval.** `promote` ends it, and [internal/promotion](../../internal/promotion/README.md) waits for the decision and opens the pull request. So `promote` must follow directly on `human_approval`. Nor does it wait for GitHub: the steps of `pr_followup` are done by another run, which begins at the end of the pull request. So each change has gates, a review, an approval and limits of its own.
7. **A wait for a person has its state in Postgres,** and the workflow only sleeps until a signal.
8. **A gate step is complete in itself:** a gate that needs another one finds it in an earlier stage of the same step.

## Consequences

- **A change of the interpreter must replay the recorded histories.** If it cannot, it needs `workflow.GetVersion`.
- **A run keeps the order of steps that it began with, and the version of the definitions.** The history has the number of the signed version ([ADR-0036](0036-the-owner-signs-each-version-of-the-definitions.md)), and each step reads its prompt and gates from it. The code of the checks is that of the worker of the moment.
- **An older worker cannot go on with a newer run.** After going back to an older version, such runs wait until a newer worker is there, or until somebody stops them.
- The older workflow `BugFix` stays only for runs that began with it. It can go when Temporal has deleted their histories.

## Alternatives considered

- **Only the version of the definitions in the history, without the steps.** The workflow would have to read it again at each replay, and a workflow must not read a database. It saves less than 1 KB.
- **References to artifacts in the workflow.** The usual way in Temporal, but each version would have to replay it. The database already fixes the inputs of a step.
- **One activity for each agent step.** A child workflow keeps the repeats after a lost sandbox out of the parent, and can wait or take messages by itself.
- **A workflow that waits for the approval.** The state would be in Temporal and in Postgres, and a stop or a restore would have to keep both equal.

## Revisit trigger

- A pipeline needs steps after the approval that cannot be a run of their own.
