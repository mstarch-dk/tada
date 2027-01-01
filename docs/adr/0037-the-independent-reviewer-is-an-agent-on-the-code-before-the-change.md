# ADR-0037: The independent reviewer is an agent on the code before the change

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2027-01-01, TASK-21.37: the review of a person's own assistant
- **Deciders:** Martin Starch

## Context

Gates pass patches that are wrong: in the [baseline](../research/success-criteria.md#what-the-baseline-says), 3 of 12 gave wrong results while all tests passed. So a reviewer of another family of models can look at a change after the gates. The review policy of [ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md#when-a-reviewer-looks) says when.

The reviewer reads text of whoever wrote the change. That text can try to talk it into a pass ([T17 and T18](../threat-model.md)), and its findings can attack the person who reads them (T12).

## Decision

**The reviewer is an agent in its own sandbox. It gets the work item with its criteria, the plan, the results of the gates and the change, and works on a checkout of the version before the change. It returns findings, and each one says whether it blocks. One that blocks sends the change back.**

1. **An agent, and not one question to a model.** It can read the callers of the changed code, and run both versions to compare them.
2. **The version before the change is the only commit of a new repository.** Nothing there can show how the fault was really fixed. The change is a file next to it. Instructions for agents come from `main`, so a change cannot bring its own (T02).
3. **The only service that the sandbox reaches is `model-gateway`.** The reviewer cannot push, approve or read anything else.
4. **Text of others stands between marks that it cannot end,** with invisible characters written out.
5. **An answer without a usable form is no review, and never a pass.**
6. **Findings are untrusted text.** tada shows them with control characters written out. The code that writes to GitHub cannot read them, and a test guards that. It gets only a short extract, which `orchestrator-worker` has cleaned, limited and scanned for secrets. The pull request shows it as plain text, marked as written by an agent.
7. **It must be of another family than the implementer.** The start checks the models that the run will really use ([ADR-0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)). The definition proposes `claude-sonnet-5-5`, because Mistral wrote nearly all patches so far.
8. **The review of a person's own assistant is advice, and not this review.** It is kept for the tree that it saw and shown to the approver with the name of the person. It blocks nothing, and a change that only an assistant has looked at counts as not reviewed: tada cannot check which model wrote it or what it read.

[internal/review](../../internal/review/README.md) has the code. A recording of the public suite runs in `make test`, without a sandbox or costs.

## Consequences

- **A change without a review has no independent look before a person's.** In the baseline, 3 of 12 changes were wrong although all tests passed. The page and the pull request say when nobody reviewed.
- **How good it is, is not known.** The recording comes from scripts, and shows only that the code works.
- **A review costs more than one question,** and takes minutes. The definition limits it to €0.80, 60 calls and 40 minutes.
- **Private code goes to a second provider.** The data level of the repository must allow it ([ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md)).
- **The reviewer can be deceived.** It is one more check before a person, and replaces none. A person can approve in spite of it ([ADR-0046](0046-what-a-person-can-approve.md)).

## Alternatives considered

- **One question with the diff.** Cheaper and faster. It sees no caller and can run nothing.
- **A checkout with the change applied.** Simpler to run. The reviewer would start from the result, and the instructions for agents in it could come from the change.
- **A checkout with history.** Useful for the reason behind a line. In an evaluation, the real fix can be in it.
- **The verdict as a field of its own.** It can contradict the findings. One rule over them cannot.
- **Findings as text for a person only.** Nothing could count them or stop a change.

## Revisit trigger

- In the first real use, a person disagrees with most findings that block, or the reviews cost more than the changes.
- The implementer changes to a model of the family `claude`.
- A wrong change is merged that had no review.
