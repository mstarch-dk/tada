# ADR-0040: tada works unattended: a person releases the work and merges on GitHub

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2026-12-31, TASK-63.7
- **Deciders:** Martin Starch

## Context

The owner wants tada to work through released items alone, for example at night. Some of the results may be unusable. Each stop for a person costs waiting time and attention, and the merge on GitHub should be the main and last approval.

An approval in tada before the pull request has two reasons besides quality: the code of an agent would run in GitHub's CI before a person saw it ([T11](../threat-model.md#t11-agent-code-runs-in-github-ci)), and a pull request on a public repository can carry something out ([T26](../threat-model.md#t26-careless-or-deceived-approval)). Both depend on the repository and not on the single change.

## Decision

**A person releases work with a mode, and merges on GitHub. The mode says where tada waits in between: in `auto` nowhere, in `plan` once, in `manual` at each decision. `auto` is the default. There, tada decides itself what it is unsure of and writes it down. What it cannot finish, it delivers as a draft or leaves, and takes the next item.**

```mermaid
flowchart LR
  release["Person releases<br/>items, with a mode"] --> plan["tada makes<br/>a plan"]
  plan -- "auto" --> run["tada works,<br/>checks and reviews"]
  plan -- "plan, manual" --> go["Person answers,<br/>says go"]
  go --> run
  run -- "all passed" --> pr["Pull request<br/>(manual: after approval)"]
  run -- "tries used up" --> draft["Draft<br/>pull request"]
  run -- "not safe to show,<br/>or not possible" --> left["Stays in tada,<br/>with the reason"]
  pr --> merge["Person merges<br/>or closes"]
  draft --> merge
```

### The merge is always a person's decision

**In every mode, a person decides about each pull request on GitHub and merges it by hand.** No mode, setting, track record or risk tier replaces this. tada never merges, never approves, and never switches on auto-merge. The rules on `main` refuse a merge by tada's app too ([ADR-0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md)), so this does not depend on tada behaving well.

### The mode of an item

| Mode | tada waits for a person | Suits |
| --- | --- | --- |
| **`auto`** | Never | Clear items, and the night |
| **`plan`** | After the plan, before any code changes. Then it works like `auto` | A larger or unclear item |
| **`manual`** | After the plan, at each question, and before anything goes to GitHub | Delicate changes, a new repository, a new model |

1. **A person chooses it at the release,** for one item, many or an epic. Each repository has a default, so usually there is nothing to choose.
2. **It can change at any time,** and counts from the next point where tada could wait. Only a person changes it towards fewer stops.
3. **The mode never changes the checks.** Gates are the same in all three. Whether a reviewer looks depends on the review policy and not on the mode ([ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md#when-a-reviewer-looks)). (`bugfix`, still the default pipeline, [has no reviewer](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md#introduction).)
4. **An item that waits blocks nobody.** It holds no sandbox and no place among the runs, and has no time limit. If `main` moved meanwhile, the agent checks its plan again.
5. **There is no question for each command or file.** The sandbox already limits what an agent can damage.
6. **All modes work in every repository.** Without the permission below, a change in `auto` or `plan` waits for an approval at the end. Only the way to GitHub needs the permission, not the work.

[Runs](../guide/runs.md#where-a-run-waits-for-you) has the details.

### Where a person takes part

**On the item until there is a pull request, and on the pull request afterwards.** The page "Waiting for me" lists all plans, questions, requests and changes that wait. A person can also write to a running agent, pause a run, or take it over and hand it back. What they hand back passes the same gates.

A comment on the pull request of somebody who may push to the repository is an instruction to improve the change, and so is a failed check. tada answers a limited number of times, and closing the pull request ends it.

tada is no chat and no editor: the conversation is the one with the person's own assistant ([ADR-0050](0050-a-person-talks-to-tada-through-their-own-assistant.md)).

### Notes instead of stops

*For `auto`, and for `plan` after the "go".*

| Situation | tada |
| --- | --- |
| Something in the item is unclear | Takes the most sensible reading and notes the assumption. If every reading could be badly wrong, the run ends with the question |
| An existing test has to change | Allowed if the plan names the test and the criterion. Noted first. Without a review that passed, the change waits for a person. If tada cannot tell the tests apart, the change always waits for a person |
| A new package | The gate decides. Noted |
| A criterion without a test | Noted as not shown |
| The type does not fit | The checks of both types apply. Noted |
| A gate or the reviewer still blocks after three tries | Opens a draft pull request that says what failed |
| `main` moved | Tests again by itself, and lets the agent repair a conflict once |

The pull request has to answer in a minute: what changed for the user, what to look at, what was checked, and what was not. Text of an agent is plain text there and goes through the secret scan. Closing it is the rejection.

### What still ends the work on an item

Nobody is asked, and nothing goes to GitHub, also not as a draft: a secret in the change, a protected path, or a refused type of [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md).

A whole repository pauses only for what would spoil every item: `main` is broken, tada fails, a limit on money is reached, or a person stops it. Three failed runs in a row count as a sign that tada fails. An item that was only too hard does not count ([ADR-0026](0026-limits-of-runs-from-the-baseline-and-three-stops.md)).

### One pull request for each item

Each change is made and checked on the product's `main` alone, and tada tests in advance how they fit together ([ADR-0010](0010-forgejo-as-staging-layer-with-github-as-product.md)). An item waits until those that block it are merged. At most ten changes of a repository are open, because more would only bury the reader. *A starting value.*

### When a change may go to GitHub without an approval

The owner allows it **once for each repository**. tada refuses unless all of these hold, and looks again every five minutes:

1. **CI on a branch of tada reaches no secret** and no right to write.
2. **The agents can read nothing that the readers of the repository may not read.** For a public repository, agents get only items that an approver has marked as public. A tool that reaches other private data brings the approval back.
3. **The rules of ADR-0025 on `main` and on tags are in place.** What tada's app cannot see, the owner confirms, and again after a change of the rules.

The approval still waits where a person would have to accept or confirm something, such as a failed gate or a file that tada cannot show. **tada itself always needs one** ([ADR-0016](0016-protected-paths-and-dogfooding-rules.md)). [Let a repository work without an approval](../admin/unattended.md) has the steps.

## Consequences

- **In `auto`, two decisions for each piece of work,** and the first can cover a whole epic.
- **A careless merge is the largest risk.** No second look in tada comes before it. This is why the notes come first, and why there is a limit on open pull requests.
- **Code that no person has seen becomes public,** on a branch and in a pull request. Deleting it does not take it back. The secret scan finds known patterns only.
- **Wrong assumptions cost a run** instead of a wait. With Mistral that is usually well below €1, and a wait costs the night.
- **`plan` costs a second session,** which reads the code again.
- **People may choose `manual` out of habit** and become the bottleneck again.
- **A merge has only the protection of the GitHub account,** so that account needs a second factor.

## Alternatives considered

- **Only `auto`.** The simplest. But some items need a look before the work.
- **A switch for each kind of stop.** Exact, but nobody wants to set eight switches for an item.
- **The agent chooses the mode.** It would decide how closely it is watched. It may propose more stops.
- **Talk about plans on GitHub.** One place for all. But it would be public, and strangers could write there.
- **Keep both approvals.** The safest. But the same person decides twice about the same change.
- **Approve only in tada, and let it merge.** But the app would need the right to change `main`, and the rules on GitHub would no longer hold back a tada that was taken over.
- **Approve in tada only for risky changes.** Sensible later, with 21.13 [Risk tiers]. Today nobody knows which changes are risky, and the merge looks at each one anyway.
- **Ask, but go on with other items meanwhile.** The questions pile up. An assumption next to its result is easier to judge.
- **Never show unfinished work.** Tidier. But a change that lacks one test is often worth ten minutes of a person.
- **Release without a person,** such as every follow-up in an epic. A text that an agent wrote from untrusted content would then start work by itself. Decide after the first nights.

## Revisit trigger

- Most plans get their "go" without a change. Then `plan` only costs time.
- After ten nights: fewer than half of the pull requests were merged, or more than one in five had a wrong assumption.
- A merged change had a defect that its notes should have shown.
- Something reached GitHub that should not be public.
- Pull requests wait longer than three days. Then tada makes more than anybody can read.
