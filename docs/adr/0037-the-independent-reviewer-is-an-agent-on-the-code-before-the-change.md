# ADR-0037: The independent reviewer is an agent on the code before the change

- **Status:** Proposed
- **Date:** 2026-12-22
- **Deciders:** Martin Starch, by merging it

## Context

The gates of phase 1 passed patches that were wrong ([success-criteria.md](../research/success-criteria.md), criterion 1). [Plan v3, section 6](../../plans/01-platform-plan-v3.md#6-verification-and-gates) wants a reviewer of another model family after the gates. [ADR-0030](0030-a-small-definition-language-of-four-kinds-and-seven-steps.md) has the rule about the family, and [ADR-0033](0033-a-step-gets-its-inputs-when-it-begins.md) the artifacts. Nothing was built that reviews.

The reviewer reads text of whoever wrote the change. That text can try to talk it into a pass ([T17 and T18](../threat-model.md)), and its findings can attack the person who reads them (T12).

## Decision

**The reviewer is an agent in its own sandbox. It gets the results of the gates, the work item and the change, and works on a checkout of the version before the change. It returns findings, and each one says whether it blocks. A change is stopped if one does.**

1. **An agent, and not one question to a model.** It can read the callers of the changed code, and run both versions to compare them.
2. **The version before the change is the only commit of a new repository.** Without history, remotes and address, nothing in the sandbox can show how the fault was really fixed. The change is a file next to it. Instructions for agents come from `main`, so a change cannot bring its own (T02).
3. **The only service that the sandbox reaches is `model-gateway`.** The reviewer gets no token for git, so it cannot push, approve or read anything else.
4. **Text of others stands between marks that it cannot end,** with invisible characters written out. The program looks at the form of the findings and nothing else. An answer without a usable form is no review, and never a pass.
5. **Findings are untrusted text.** They are stored as the artifact `review-findings` with that mark. `tada` shows them with control characters and invisible ones written out. Nothing that writes to GitHub can read them: a test fails if that code imports them.
6. **The proposed model is `claude-sonnet-5-5`,** because Mistral wrote nearly all patches so far. The validator refuses it in a pipeline whose implementer uses the family `claude`, or can choose it at the start. *Note 2026-12-23, TASK-21.30 [Model for each role]: a model that is chosen at the start is allowed now, and the start refuses the run if it is of the same family ([ADR-0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)).*
7. **A recording of the public suite is in the repository.** `make test` puts it through the same code, without a sandbox, a gateway or costs. A recording of a private suite cannot be made.

[internal/review](../../internal/review/README.md) has the code.

*Note 2026-12-22, decided and not built yet: findings also go on the pull request, as cleaned plain text that went through the secret scan ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)). The reviewer gets the criteria and the plan too ([ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). Note 2026-12-25, 21.23 [General pipeline]: it can read both now.*

## Consequences

- **`agentrun` can now end with a file instead of a change.** What such an agent changes in the checkout is thrown away.
- **No pipeline uses the reviewer yet.** That is TASK-21.23. The pipeline that is shipped lets a person choose the implementer's model, and the validator refuses the reviewer there until that model is fixed. *Note 2026-12-23: the validator accepts it now, and the start checks the models.* *Note 2026-12-25: the pipeline `work` has it as a step after the gates ([internal/bugfix](../../internal/bugfix/README.md#the-reviewer)).*
- **How good it is, is not known.** The recording comes from scripts, and shows only that the code works. The measurement on the private replay set costs money and needs the owner's yes.
- **A review costs more than one question,** and takes minutes. The definition limits it to €0.80, 60 calls and 40 minutes.
- **Private code goes to a second provider.** [ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) has the rules for each provider, and the data level of a repository must allow it.
- **The reviewer can be deceived.** It is one more check before a person, and replaces none.

## Alternatives considered

- **One question with the diff** (`evals/reviewers/plain.yaml`). Cheaper and faster. It sees no caller and can run nothing. TASK-21.2 compares it.
- **A checkout with the change applied.** Simpler to run. The reviewer would start from the result, and the instructions for agents in it could come from the change.
- **A checkout with history.** Useful for the reason behind a line. In an eval, the real fix can be in it.
- **The verdict as a field of its own.** It can contradict the findings. One rule over them cannot.
- **Findings as text for a person only.** Nothing could count them or stop a change.

## Revisit trigger

- The measurement on the replay set misses criterion 1.
- The implementer changes to a model of the family `claude`.
- Findings should appear in a pull request at GitHub.

*Note 2026-12-23: the first trigger no longer applies, because criterion 1 is [no longer a target](../research/success-criteria.md). Instead: in the first real use (TASK-21.28 [Comparison]), a person disagrees with most findings that block, or the reviews cost more than the changes. TASK-21.2, the comparison with one question, is dropped.*
