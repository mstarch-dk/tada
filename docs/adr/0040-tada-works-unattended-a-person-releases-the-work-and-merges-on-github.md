# ADR-0040: tada works unattended: a person releases the work and merges on GitHub

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** Martin Starch

## Context

The owner wants tada to work through released items alone, for example at night. Some of the results may be unusable. Each stop for a person costs waiting time and attention, and the merge on GitHub should be the main and last approval.

Today a night would give very little, mostly for reasons that have nothing to do with quality:

| Today | Effect on a night |
| --- | --- |
| Each run is started by hand | Nothing begins |
| A person approves in tada before the pull request, and then merges on GitHub | Nothing gets to GitHub, and one change is decided twice |
| [One promotion at a time](0010-forgejo-as-staging-layer-with-github-as-product.md): the next change waits until the one before is merged | **At most one pull request** for each repository |
| After three failed tries, the work waits in tada for a person | Partly good work is hard to see and to use |
| [Three failed runs in a row](0026-limits-of-runs-from-the-baseline-and-three-stops.md) pause the repository | Three hard items end the night |

The approval in tada has two reasons besides quality: the code of an agent would run in GitHub's CI before a person saw it ([T11](../threat-model.md#t11-agent-code-runs-in-github-ci)), and a pull request on a public repository can carry something out ([T26](../threat-model.md#t26-careless-or-deceived-approval)). Both depend on the repository and not on the single change.

## Decision

**A person releases work with a mode, and merges on GitHub. The mode says where tada waits in between: in `auto` nowhere, in `plan` once, in `manual` at each decision. `auto` is the default. There, what tada is unsure of, it decides itself and writes on the pull request. What it cannot finish, it delivers as a draft or leaves, and takes the next item.**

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

**In every mode, a person decides about each pull request on GitHub and merges it by hand.** No mode, setting, track record or risk tier replaces this.

- tada never merges, never approves, and never switches on GitHub's auto-merge.
- The rules on `main` refuse a merge by tada's app, also after an approval ([tested](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md#result-of-the-test)). So this does not depend on tada behaving well.
- A person's assistant does not get this right from tada either. What it can do with the person's own GitHub login is outside tada.
- Plan v3 mentions changes without a review by a person in phase 4. For the merge on GitHub, this decision excludes that. Changing it needs a new record.

### The mode of an item

| Mode | tada waits for a person | Suits |
| --- | --- | --- |
| **`auto`** | Never | Clear items, and the night |
| **`plan`** | Once: after the plan, before any code changes. After the "go" it works like `auto` | A larger or unclear item, or an unfamiliar part of the code |
| **`manual`** | After the plan, at each question that `auto` would answer with an assumption, and before anything goes to GitHub | Delicate changes, a new repository, a new model |

1. **The operator chooses it at the release,** for one item, many, or an epic whose items take it over. Each repository has a default, so usually there is nothing to choose.
2. **It can change at any time,** also during a run, and counts from the next point where tada could wait. Going from `plan` to `auto` in the evening releases everything that waits for its "go", after one question.
3. **Only a person changes it** towards fewer stops. An agent or an assistant can propose more: "this should be planned first".
4. **The mode never changes the checks.** The gates and the reviewer are the same in all three.
5. **An item that waits blocks nobody.** It holds no sandbox and no place among the runs. tada takes the next item. It waits without a time limit, and a plan is checked again if `main` moved meanwhile.
6. **There is no question for each command or file,** as a coding assistant on a person's own machine asks. The sandbox already limits what an agent can damage, so such a question would protect nothing. Whoever wants to steer each step takes the item themselves, see below.

The agent makes a plan in every mode. In `plan` and `manual`, tada ends the first session with it and starts a second one after the "go", with the plan and the answers.

### Where the interaction happens

**On the item, until there is a pull request. On the pull request afterwards.** The item has one thread with the plan, the questions, the answers and the notes, so nothing depends on which window somebody uses.

| Window | For |
| --- | --- |
| **The page "Waiting for me"** | All plans, questions, requests and changes that wait, in one list, apart from the items that are for a person. Read, answer, correct the plan, "go", change the mode |
| **The person's own assistant,** such as Claude Code, through MCP | Talk about a plan with the code at hand, and write the answer. It cannot give the "go" ([ADR-0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)), so its text counts when the person does |
| **The command line** | Read, answer and change the mode towards more stops. The "go" is on the page, like the release |
| **GitHub** | The pull request: comment, merge, close |

- **A running agent can get a message or be interrupted in every mode,** and a run can be paused. This exists today.
- **To work on it together, a person takes the item:** they continue on the branch of the run, on their own machine with their own assistant, and can hand it back (21.18 [Live steering]). tada does not become a chat or an editor.
- **Nothing is sent to a phone or by mail at first.** The page shows what waits, and the overview of the morning names it too.

### Notes instead of stops

*For `auto`, and for `plan` after the "go". In `manual`, the first five are questions.*

| Situation | Before | Now |
| --- | --- | --- |
| Something in the item is unclear | Question, and wait | The agent takes the most sensible reading and **notes the assumption**. Only if every reading could be badly wrong, it ends with the question, and tada takes the next item |
| The behaviour that an existing test expects has to change | Permission for each test | Allowed for a bug fix or a feature, if the plan names the test and the criterion. The reviewer checks it. **Noted first** |
| A new package | Approval | The checks for known vulnerabilities, licences and the age of the version decide. **Noted** |
| A criterion without a test | Confirmation | **Noted as not shown** |
| The type does not fit | New release | The checks of both types apply. **Noted** |
| The reviewer still blocks, or a gate still fails, after three tries | A person takes over. *Since 2026-12-25, a person can approve in spite of four of the gates ([ADR-0046](0046-a-person-can-approve-a-change-in-spite-of-four-gates.md))* | **Draft pull request** that says what failed |
| The product moved, so the results no longer count | A person starts again | tada checks again by itself, and lets the agent repair a conflict once |
| A person corrects a released item | The release ends | It stays, if that person may release. A change by an assistant or an agent still ends it |

### What still ends the work on an item

Nobody is asked. The item stays in tada with its reason, and **nothing of it goes to GitHub:** a secret in the change, a protected path, or a refused type of ADR-0006. A draft is no way around these.

A whole repository pauses only for what would spoil every item: `main` is broken, tada or its sandboxes fail, a limit on money is reached, or a person stops it. **Items that were too hard no longer pause it.**

### One pull request for each item

1. **Each change is made and checked on the product's `main` alone,** not on top of changes that nobody has merged. One bad change then spoils no other.
2. **An item waits for those that block it to be merged.** Independent items go on. Stacks of dependent changes can follow, if waiting for the morning costs too much.
3. **After a merge, tada brings the other pull requests up to date** and checks them again, without a person.
4. **At most ten open pull requests of tada for each repository,** drafts included. *A starting value.* Then it stops beginning new items, because more would only bury the reader.

### The pull request is the place to decide

It has to answer in a minute what tada's own review page answers today. From top to bottom: what changed for the user, **what to look at** (assumptions, changed tests, new packages, criteria not shown, findings of the reviewer), what was checked, and what was not.

- Text of an agent is plain text there, without links, images or HTML, is marked as such, and goes through the secret scan. That now includes the findings of the reviewer, which [ADR-0037](0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md) kept away from GitHub.
- **Closing is the rejection.** A comment by somebody with write access is an instruction to tada to improve it (21.19 [PR follow-up]). Its new version needs no approval in tada either.
- In the morning, `tada status` lists the night on one screen: ready, drafts, left with a reason, and the cost.

### When a repository may work this way

The owner allows `auto` and `plan` **once for each repository**. Until then every item is `manual`, which has the approval in tada that exists today. tada refuses the permission unless all of these hold:

1. **CI on a branch of tada reaches no secret** and no right to write. The onboarding report shows it.
2. **The agents can read nothing that the readers of the repository may not read.** For a public repository this includes the backlog: agents then get only items that are marked as public. A tool that reaches other private data brings the approval back.
3. **The rules on `main`** of [ADR-0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) are in place, so that tada's app cannot merge.

**market-radar** is public, and its [readiness report](../readiness/market-radar.md#secrets-that-ci-can-reach) found no secrets in CI. One workflow has a right to write, `release.yml`. It starts only with a tag `v*`, and tada pushes no tags. The key of its app could, so a rule for such tags should refuse the app. **tada itself** stays as [ADR-0016](0016-protected-paths-and-dogfooding-rules.md) says, with an approval for every promotion, so only `manual`.

## Consequences

- **In `auto`, two decisions for each piece of work,** and the first can cover a whole epic.
- **The approval in tada that is built is not thrown away.** It is the last stop of `manual`.
- **Three modes are three ways to test.** They differ only in where the one pipeline waits, and not in its steps, so that this stays small.
- **`plan` costs a second session,** which reads the code again. Probably some cents with Mistral; not measured.
- **People may choose `manual` out of habit** and become the bottleneck again. `tada status` shows how long items waited for a person.
- **The pages become necessary.** Today they show and decide, but cannot answer or change anything, and the pilot does not have them yet.
- **Code that no person has seen becomes public,** on a branch and in a pull request. It can be wrong or embarrassing, and deleting it does not take it back. The secret scan finds known patterns only.
- **A careless merge is now the largest risk.** No second look in tada comes before it. This is why the notes come first, and why there is a limit on open pull requests.
- **Wrong assumptions cost a run** instead of a wait. With Mistral that is usually well below €1, and a wait costs the night.
- **The limit of €10 a day allows about ten items a night,** if the reviewer uses its €0.80 each time. *An estimate.*
- **The unusual cost of €1 has to rise.** One try and one review can exceed it, and it would pause the repository. It should end only the run.
- **The morning is not free of waiting.** GitHub wants each branch up to date before the merge. So after each merge the others need new checks, about 20 minutes on market-radar, and CI. A prototype has to show how five pull requests can be merged in one sitting.
- **Staging changes its role.** The row of changes in `staging/main` is no longer what gets promoted. This is the largest piece of work here, and replaces the first rule of ADR-0010.
- **The time of a login within the last hour** protects the approval in tada. A merge has only the protection of the GitHub account, so that account needs a second factor.

### What changes when this is accepted

| Where | Change |
| --- | --- |
| ADR-0010, 0016, 0023, 0025, 0026, 0037, 0038 | A dated note each |
| Threat model | T11, T26 and rule 3 of the lethal trifecta: the conditions above, instead of a person for each change. The validator follows |
| Plan v3 | Promotion, and the place of the approval |
| 21.15 [Clarification loop] | Also waits after a plan. Waits without a time limit, and only in `plan` and `manual`. In `auto` the run ends with its question |
| 21.18 [Live steering] | Taking over an item, also on the person's own machine |
| 21.19 [PR follow-up] | More important. No approval of the new tree in tada |
| 21.23 [Bug-fix pipeline v2] | Ends with the pull request |
| 29.6 [Release and start by itself] | Forward, because nothing works at night without it |
| *New* | Prototype: independent changes side by side, and five merges in a row |
| 29.6 again, and 29.4 [MCP for assistants] | The mode at the release; the thread of an item for the assistant |
| *New* | The modes, and the page "Waiting for me" |
| *New* | Pull requests without an approval in tada, with the permission for each repository and its conditions |
| *New* | Drafts, the notes on the pull request, and the overview of the night |

**Order:** the ten pilot tasks go on with the approval in tada, because they test the way that is built. The prototype comes first after that, since everything else depends on its result.

*Note 2026-12-24, 21.15 [Clarification loop]: the waiting is built, after a plan and at a question, and the modes are not. A run carries where it may wait, which is nowhere unless `tada start --wait` says otherwise, and 30.4 [Modes] will set it from the mode. Three points differ from the text above or make it more exact:*

- *The "go" is on the command line for now, with `tada answer`, because there is no page for it yet. An assistant cannot give it there either. Whether it stays there once the page exists is a decision for 30.4.*
- *In `plan`, a question during the work ends the run, as in `auto`. There is one exception: if `main` moved while the run waited, the agent may ask once more, because its plan may not fit any longer.*
- *A plain "go" does not count as steering. An answer or a comment does, like a message: somebody else then has to approve the change where there is somebody.*

*Note 2026-12-25, TASK-30.2 [Pull requests without an approval], part 1 of 4: the permission and its conditions are built, and nothing opens without an approval yet ([how it works](../admin/unattended.md)). The owner decided three points:*

- *`integrations` looks at the conditions again and again with the rights that its app has. What the app cannot see, the owner confirms once: who has an exception from the rules, and the default right of the token of GitHub Actions. After a change of the rules, the owner confirms again.*
- *Agents get only public items from the moment of the permission, and not before. A person with the role approver gives the mark, because the approval is what kept private text from GitHub until now.*
- *A workflow with a right to write counts only if a branch or a pull request of tada can start it.*

*Note 2026-12-25, TASK-30.2, part 2 of 4: changes stand side by side, each with its own pull request ([how it works](../architecture/promotion.md#each-change-stands-alone)). Every change still needs the approval in tada. The limit of ten counts what is open, what waits for a decision and the runs that work, so it is never exceeded. Runs that wait for an answer do not count.*

*Note 2026-12-26, TASK-30.2, part 3 of 4: after a merge, tada brings only the next pull request up to date, and has tested it before ([the prepared row](../architecture/promotion.md#the-prepared-row)). So a person waits only for GitHub's CI. This differs from point 3 of [One pull request for each item](#one-pull-request-for-each-item): the others stay as they are until it is their turn, because each update takes an approval on GitHub away. A change that fits only alone stays open, and `tada status` has the reason. The text on the pull request and the repair follow with TASK-30.3.*

*Note 2026-12-26, TASK-46 [Tags on GitHub]: the rule for tags covers all of them and not only `v*`, and belongs to the rules that tada compares. So the permission does not count in a repository without it.*

*Note 2026-12-26, TASK-30.2, part 4 of 4: a change can go to GitHub without an approval in tada ([how it works](../architecture/promotion.md#without-an-approval)). Until 30.4 [Modes], a person chooses it for each run with `--without-approval`, and the default stays an approval; items that tada starts by itself keep it. A run counts only if it was started after the permission, because an agent from before could read items that are not public. The gates and the review ask for as much as before. What a person would have to accept, such as a gate that failed or a file that tada cannot show, still makes the change wait for an approval, and is not only listed on the pull request: that follows with 30.3 [Drafts and notes].*

*Note 2026-12-23: the owner cancelled the ten pilot tasks, so nothing here waits for them. The prototype, TASK-30.1, is done.*

*Note 2026-12-25: TASK-21.16 [Acceptance traceability] built what happens to an acceptance criterion that no test shows. In `manual`, the approver confirms it. In `auto` and `plan` it stops nothing and is listed, also on the pull request. Every change is `manual` until 30.4 [Modes].*

*Note 2026-12-26, TASK-30.4 [Modes], part 1 of 2: the three modes are built ([how they work](../guide/runs.md#where-a-run-waits-for-you)), and the page "Waiting for me" follows. The release sets the mode, for one item, many or an epic, and it can change while a run works. This replaces `--wait` and `--without-approval`. The first point is a decision of the owner:*

- *All modes work in every repository, and `auto` is the default everywhere. This replaces "Until then every item is `manual`" above. Without the permission of the owner, a run in `auto` or `plan` works through, and its change waits for the approval in tada at the end. Only the way to GitHub needs the permission, not the work.*
- *Changing the mode never replaces an approval that a finished change waits for, and never answers a question. Changing it to `auto` is the "go" for a plan that waits.*
- *The command line and an assistant change a mode only towards more stops. The "go" is still on the command line, until the page is there.*
- *Items that were released before, and their runs, became `manual`, because they had an approval in tada.*

*Note 2026-12-26, TASK-30.4 [Modes], part 2 of 2: the page [Waiting for me](../guide/runs.md#waiting-for-me) is built. It differs from the text above in two points. The first is a decision of the owner:*

- *An assistant passes on the answer of its person to a question of a run, and the run goes on without a click. The "go" for a plan, fewer stops and every approval stay with the person. The risk is in [T32](../threat-model.md#t32-misled-assistant-of-a-person).*
- *`tada answer` stays, also for the "go", because a server can be without pages. It refuses the "go" with the token of an assistant.*

## Alternatives considered

- **Only `auto`.** The simplest. But some items need a look before the work, and then the only choice would be to do them without tada.
- **A switch for each kind of stop,** such as "ask about packages". Exact, but nobody wants to set eight switches for an item. Three words are enough, and a real need can add a fourth.
- **The agent chooses the mode.** It could judge the risk. It would also decide how closely it is watched. It may propose more stops.
- **Talk about plans on GitHub,** in an issue or an empty pull request. One place for all. But issues are ruled out (ADR-0038), it would be public for market-radar, and strangers could write there.
- **Keep both approvals.** The safest. But the same person decides twice about the same change, and tada waits in between.
- **Approve only in tada, and let it merge.** One stop too. But the app would need the right to change `main`, and the rules on GitHub would no longer hold back a tada that was taken over.
- **Ask, but go on with other items meanwhile.** Costs no waiting time, but the questions pile up, and each still needs attention. An assumption next to its result is easier to judge.
- **Approve in tada only for risky changes.** Sensible later, with 21.13 [Risk tiers]. Today nobody knows which changes are risky, and the merge looks at each one anyway.
- **Never show unfinished work.** Tidier. But a change that lacks one test is often worth ten minutes of a person.
- **Release without a person,** such as every follow-up in an epic. The next step towards autonomy. But a text that an agent wrote from untrusted content would then start work by itself. Decide after the first nights.

## Revisit trigger

- Most plans get their "go" without a change. Then `plan` only costs time, and `auto` is right for that kind of item.
- After ten nights: fewer than half of the pull requests were merged, or more than one in five had a wrong assumption.
- A merged change had a defect that its notes should have shown.
- Something reached GitHub that should not be public.
- Pull requests wait longer than three days. Then tada makes more than anybody can read.

*Note 2026-12-27, TASK-21.18 [Live steering], part 1 of 2: an operator can pause a run and let it go on, in every mode ([how it works](../architecture/pipeline.md#when-a-person-pauses-a-run)). It is a third kind of wait, next to a plan and a question. An agent stops at once and its work is kept, gates and a reviewer finish their step. The run goes on with the `main` that it had, because a pause asks for nothing new. A pause alone does not count as steering, and a message at its end does. The takeover follows in part 2.*

*Note 2026-12-27, TASK-21.18 [Live steering], part 2 of 2: an operator can also take a run over, in every mode ([how it works](../architecture/pipeline.md#when-a-person-takes-a-run-over)). They get the change through the command `tada`, and no access to a sandbox or to Forgejo. What they hand back passes the same gates and the reviewer. An agent repairs what these find, and the run returns to the person when no try is left.*
