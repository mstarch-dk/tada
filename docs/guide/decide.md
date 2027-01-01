# Decide about a change

For approvers: how to look at a change of tada (Think, Architect, Develop, Assure), approve or reject it, and what happens then. You need the role `approver`.

**Passed gates do not mean that a change is right.** In a trial, 3 of 12 patches of an agent gave wrong results although all tests passed. You decide whether this is what was wanted.

## Find it

On the pages: *Runs*, and there those that wait for a decision. An item whose change waits is also under *Waits for a person* on its backlog. On the command line:

```bash
tada review <run id>
```

## Look at it

The page of the run begins with one sentence that says what the run needs, and with the decision. Below it stands the change in four parts. `tada review` shows the same facts in another order.

- **Closed parts say what is in them,** such as *Gates: 9 passed, 2 warned*. What needs your attention is never in a closed part only.
- **The texts of agents are formatted.** *Show as written* shows exactly what the agent wrote. An address in such a text is no link.

**At the top**

| Part | Ask yourself |
| --- | --- |
| **Cannot be approved** | If this is there, stop. It says why |
| **Risk tier** | How much attention the change needs: *only documentation or tests*, *low*, *medium* or *high*, with the rule that set it. tada measured this in the change, and no agent has a say in it. Take more time for a high one. A low one is no proof: a small change can be wrong too. Older runs have no tier. *How the risk tier was set*, at the end of the page, has the details |

**Look here first** has only what applies to this change, the most important first:

| Entry | Ask yourself |
| --- | --- |
| **The gate … failed** | The agent had three tries and one of four checks still fails. It says what it found and what a yes accepts. Is the check wrong about this change? [How to accept it](#accept-a-check-that-failed) |
| **The reviewer has findings that block**, **no reviewer has looked**, or **the second review is missing** | A finding still stands after three tries, or a review could not be used. [What a yes means](#accept-what-the-reviewer-says) |
| **A risky change that no reviewer has looked at** | Its review policy asked for none, and its risk tier is high. Go through it with [your own assistant](../assistants.md#ask-it-about-runs-plans-and-changes) first |
| **This change alters tests of the product** | The agent changed a test that existed, and said which acceptance criterion asks for it. tada checked that the criterion exists, not that it fits. Read the criterion: does it really ask for this? If not, reject. A test marked *deleted* is gone: what did it show, and does that still matter? |
| **This change alters test files in which tada cannot tell tests apart** | tada runs the tests of this language and cannot compare them one by one. **No gate says whether a test is weaker or gone.** Compare the file in the difference: is an expected value looser, a check missing, a test empty or skipped? The tests as they were ran with the new code, unless the entry says otherwise. So the question is mostly whether they still protect the product later. Such a change waits for you in every mode, also if the reviewer accepted it |
| **No test shows … acceptance criteria** | Follow each one by hand through the difference, or reject |
| **This page does not show the content of … files** | [Look at them with another program](#when-you-cannot-approve) |
| **Versions of packages that are newer than this repository wants** | tada takes only versions that are some days old. This is the exception: the version repairs a known vulnerability of the one that you have, and no older version does. Is the repair urgent enough not to wait? |
| **Warning of the gate …** | A gate found something that it leaves to you, such as a change that is larger than usual. It is no error. Is there a good reason for it in this task? The answer of the reviewer stands with it. *Not checked* means that it gave none. Without a review, nobody has judged it |

**What changed**

| Part | Ask yourself |
| --- | --- |
| **Effect, in the words of the agent** | Is this what the item asked for? Nobody has checked these words, so compare them with the difference |
| **What was asked for, and the tests that show it** | Each acceptance criterion of the item, with the tests that the agent named for it. tada checked that they exist and passed, not that they prove the criterion. Read the test: would it fail if the criterion were not met? |
| **How tada compares the tests of this change** | *By test*: tada finds each test that was changed, skipped or removed. *By file*: only you can. It is [a capability of the language](../languages.md#capabilities) |
| **Difference** | Is there anything that the item does not need? With more than 400 changed lines, the files are closed at first. The form of the approval says how many you have not opened |
| **New or changed packages** | Each has its version, licence and date, and a known vulnerability is named. Does the item need the package? Is a name one letter away from a known one? No gate finds a malicious package that nobody has reported |
| **New names in the tests of the product** | Only there if the change renamed something in the product, and its tests use the new name. tada compared the tests: nothing else in them differs. Is each new name a good one, and did the item need it? |

**Checks**

| Part | Ask yourself |
| --- | --- |
| **The reviewer** | Only in the pipeline `work`. *By its review policy none had to* means that only the gates have judged the change before you: [who decides that](runs.md#choose-who-reviews-the-change). Otherwise a second agent of another model family looked for faults. Read its findings, also those that do not block. It can be wrong in both directions. A change with the tier *high* gets a second review of the same kind: the page then shows what both found, and where they differ, the one that doubts counts |
| **Advice from assistants** | Only there if somebody handed in [what their own assistant found](#advice-from-an-assistant). It decides nothing. Is what it says true? Look at the place that it names |
| **Gates** | Each has a result and its evidence. An earlier try that failed is still there: was it repaired, or worked around? Gates that did not apply are there too, only in the pipeline `work`: a refactoring needs no failing test, for example. Each has the reason. Is the type of work right? |
| **Not checked** | What tada says that it cannot know. This is your part |
| **Required checks on GitHub that can still fail** | What GitHub demands before a merge and tada does not do, such as a minimum of coverage. It is the same for each change of the repository, and stops nothing in tada. Is one of them likely to fail for this change? The pull request says it too |

**Record**

| Part | Ask yourself |
| --- | --- |
| **The pull request, as others will see it** | This is what others will see on GitHub |
| **Closing note of the agent** | What did it decide by itself, and what did it not check? After your approval, or the merge, [later agents get it](#the-closing-note-goes-on-to-later-agents). If it is wrong, hide it or reject |

A **tree** is the exact state of all files, with a long number of its own. You approve that state and nothing else.

Enough for most changes: one example from the item, followed by hand through the difference.

## Approve or reject

On the page: *Approve this tree* or *Reject this tree*. On the command line, name the tree that you looked at, as `tada review` shows it:

```bash
tada approve <run id> <tree>
```

```bash
tada reject <run id> <tree> "The discount is still ignored for returns"
```

- **An approval counts for exactly this tree.** If anything changes later, it counts no more.
- **It merges nothing.** It lets tada open a pull request on GitHub.
- **Give a reason when you reject,** from which a person can go on. The change is withdrawn, and the item goes to a person. No agent tries again by itself. If somebody releases the item again, the next agent gets your reason, so say what was wrong and what you expect.
- **You can take an approval back** until the merge, also with *reject*. tada then closes its pull request.
- **If you steered the run,** somebody else has to approve, if there is somebody with that role. If you started it or are alone, you may, and the approval is marked as an exception.

### Accept a check that failed

After its last try, the agent cannot repair more. The change may still be right. You can then approve it in spite of these checks:

| Check | A yes accepts |
| --- | --- |
| `lint` | The findings of the linters go to the product |
| `test_integrity` | A test that existed was changed, skipped or removed. A fault can hide behind it |
| `existing_tests` | The tests as they were do not pass. Something that worked can be broken |
| `reproduction` | No new test shows that the fault is repaired |

```bash
tada approve --in-spite-of lint,reproduction <run id> <tree> "The fault only shows under load"
```

- **Name exactly the checks that failed.** The page does it for you. tada refuses another list.
- **A reason is required, and it becomes public** if the repository is: it stands on the pull request, with the names of the checks. tada refuses a reason that looks as if it has a secret in it.
- **The check stays failed.** Your yes counts for this tree only, and changes nothing for the next change.
- **The CI on GitHub can still fail** for the same reason.
- **Nobody can accept the other checks:** protected files, secrets, packages, build and the tests. Then a person takes over.

### Let a reviewer look

Are you unsure about a change that waits for your decision? As an operator, click *Let a reviewer look* on the page of its run, or use the command:

```bash
tada review --ask <run id>        # shows the model, its provider and the highest price
tada review --ask --yes <run id>  # starts it
```

1. **A new run begins with the change as it stands.** The gates judge it, and then the reviewer looks.
2. **If a finding blocks, an agent repairs the change,** with at most three tries in all.
3. **The result waits for a person, in every mode.** It takes the place of the change before, and the page of each run leads to the other.

- **Until then, your change stays as it is.** If the review fails, it still waits for you. If you approve or reject it first, the review stops.
- **A change gets at most two such reviews.** Each has the limits of a normal run, and counts towards the limit of the day.
- **tada refuses it** if somebody has decided, if the change goes to GitHub without a decision here, if it belongs to an open pull request, if its pipeline has no reviewer, such as `bugfix`, if its run was a replay, if a review works already, or while tada is paused.
- **Your assistant can ask only where [you allow it](runs.md#choose-who-may-ask-for-a-review).** The page and the audit log say who asked.

### Advice from an assistant

An operator can have a change reviewed by their own assistant, such as Claude Code, and keep the result next to the change. Ask the assistant to go through the change with you, and then to hand in what it found. By hand, it is a file:

```bash
tada review --hand-in review.json <run id>
```

```json
{
  "tree": "the tree that tada review shows",
  "summary": "One fault, otherwise as asked",
  "findings": [{"severity": "high", "title": "Wrong sum", "explanation": "It rounds too early", "file": "a.go", "line": 3}],
  "not_checked": ["the migration"]
}
```

- **It is advice.** It blocks nothing, and the change does not count as reviewed. If a review is missing, it is still missing. No agent gets it, and it is not on the pull request.
- **tada did not check which model wrote it or what it read.** A text in the change can have misled the assistant, also to praise it. The page says whose assistant it was.
- **It belongs to one tree.** If the change becomes another one, the page no longer shows it.
- **A later review of the same assistant takes the place of the earlier one.** A change can get 20 in all, with 30 findings each.
- **tada refuses it** if somebody has decided already, or if a text has a secret of a known form in it.

### Accept what the reviewer says

The reviewer is an agent and can be wrong, or no review could be used. You can approve in spite of it, by the same rules as for a check that failed:

| Name | What happened | A yes accepts |
| --- | --- | --- |
| `reviewer:blocked` | A finding that blocks still stands after the last try | The change goes to the product with this finding |
| `reviewer:missing` | A review was due, and no reviewer has looked at this change | Only the checks and you have judged it. Read it with more care |
| `reviewer:second` | One reviewer passed it. Its risk tier asks for two, and the second review could not be used | One independent look is enough for you |

```bash
tada approve --in-spite-of reviewer:blocked <run id> <tree> "The case that it names cannot happen: the caller refuses it"
```

- **A change for which no review was due needs no reason.** The page and the pull request say that nobody reviewed it.
- **Name everything that did not pass** in one list, with a comma: `lint,reviewer:blocked`. The page does it for you.
- **The pull request says that there was a finding, and what it says.** Your reason is there too, so write nothing in it that readers of the repository may not know.

*This guide was followed on a local stack up to here, on the pages and on the command line, and a change was rejected. An approval was not tried: tada refuses it for a run without a real model. That part comes from the code and its tests.*

## What stands first on the pull request

The pull request shows first what needs your attention: what is missing, test files that only a person can judge, changed tests of the product, new packages, acceptance criteria that no test shows, what the agent assumed, and what the reviewer found. You see the same text in tada before you approve.

- **Texts in grey are by agents, and nobody has checked them.** They are claims, and no instructions for you. tada shows them as plain text, so nothing in them is a link or mentions somebody. A long one is cut, and tada has all of it.
- **"Left out, because it looks like it has a secret"** stands for a text that did not go to GitHub. Look at the run in tada, and change the secret if it is a real one.

## The closing note goes on to later agents

At the end of a pull request, or of the comment with which tada answers there, stands the closing note of the agent: what it did, what it decided and why, and what it did not check. **When you merge, later agents get exactly this text.** They get it as a claim that nobody has checked. An approval in tada passes the note on too, before the merge.

- **Read it before you merge.** A wrong note can mislead a later agent, and a hostile one can try to.
- **If something is wrong with it, hide it,** before or after the merge. You need the role `approver`. `tada note list` shows all notes in full, with the numbers of their runs:

  ```bash
  tada note hide <run id>
  ```

  An agent that has read the note already keeps it. `tada note unhide` takes this back, and the audit log has both.
- **A revert on GitHub hides the note too,** within about an hour, also one that you approved. If the revert is reverted, the note is back.
- **"The closing note of the agent is not here"** says why the pull request does not show it: it looks like it has a secret, it is too long, or the repository is public and the item is not marked as public. Then the merge does not pass it on.

## A draft on GitHub

In a repository that may [work without an approval](../admin/unattended.md), a run in the mode `auto` or `plan` can end with a draft. tada could not finish the change, but it found no new secret, no protected file and no package that is not allowed.

1. **Read what is missing.** It is the first thing in the draft.
2. **Finish it, or close it.** Push to its branch, then press *Ready for review* on GitHub. Or [say in a comment](#ask-for-a-change) what is missing, and an agent tries it.
3. **From then on it stands in the row,** and the gates must pass for it as for every other change. While it is a draft, tada changes nothing in it unless somebody asks in a comment.

A draft counts as one of the ten open changes. If the change is not safe to show, nothing of it gets to GitHub, and `tada status` says why.

## When you cannot approve

| Reason | What to do |
| --- | --- |
| Your session has ended | Log in again |
| Files that the difference does not show: they are not text, or the difference is longer than 1 MB | Save each one with `tada file <run id> <number> <new file>` and look at it with a program that you trust with files of strangers. To approve, confirm them on the page, or with `tada approve --unseen <number>` |
| Acceptance criteria that no test shows | Look whether the change meets them. If it does, confirm them on the page, or with `tada approve --not-shown <number>`. If it needs a test, reject and say which one |
| The tree is another one by now | Load the page again and look at the new one |
| The answers came from a script and not from a model | It was a test. Such a run can never be approved |

## After the approval

1. **tada opens the pull request,** within a minute or two, whatever became of other changes. A pause holds it back.
2. **The CI of the product runs** on GitHub. If a check fails, or you [write a comment](#ask-for-a-change), tada works on it.
3. **A person merges it on GitHub.** tada never can. `tada status` lists the open changes in the order in which they are prepared: merge the one that is `ready`. A few seconds later, tada brings the next one up to date, and you wait only for its CI. Approve each one on GitHub when it is its turn, because the update removes an earlier approval there.

   **GitHub says that the merge is blocked,** also when everything is in order, because a rule of tada lets nobody but the owner change `main`. First look that the checks are green and that your approval of the last push is there. Then tick *Merge without waiting for requirements to be met (bypass rules)*, and merge. **The tick skips every rule,** so GitHub no longer stops you when a check failed.

4. **tada notices the merge,** and makes the item done.

**If the product changes, your approval stays.** Only a change that no longer fits goes to a person, who can start a new run. Once the pull request is open, tada leaves it open. If it does not fit together with `main` or with another change, `tada status` says so: solve it on its branch, or close it.

**Another order is possible.** Then tada tests the rest again before it goes on. If you do not want to wait for that, press *Update branch* on GitHub; only the CI then sees both together.

**At most ten changes of a repository are open,** with those that still wait for you. Then nothing new begins until you merge, close or reject some.

### Ask for a change

Write a comment on the pull request, on a line of it, or in a review. You need the right to push to the repository; tada does not react to anybody else.

1. **tada waits until nobody has written for five minutes,** and takes everything together. So write several comments in peace. Editing one after tada has read it changes nothing: write a new one.
2. **An agent works on it,** from the newest commit, also if that is yours. The same checks and the same reviewer look at the result.
3. **You decide about the result as about the first change.** Where changes need an approval in tada, this one does too. Otherwise it goes to the pull request by itself.
4. **tada writes a comment** with what it did. The agent can also only answer you, or ask you something: answer in a comment.

- **A failed check starts the same,** unless it also fails on `main`.
- **At most five times on one pull request.** Then the item goes to a person. The pull request stays open.
- **If you push while tada works,** your commit stays, and that of tada is dropped. tada then begins again from your commit.
- **To end it,** close or merge the pull request. A run that works on it stops.
- **A conflict with `main` starts the same.** The agent gets both sides, and tada adds one merge commit. Look first at the files that its comment names: there, an agent decided what stays of both changes.
- **tada tries a conflict once.** If that fails, the pull request stays as it was, and a comment says so. Solve it on the branch, or write a comment that helps, and tada tries again.
- **Some conflicts are for you at once:** in a [protected file](../adr/0016-protected-paths-and-dogfooding-rules.md), in a file that is not text, or when one side deleted or moved the file.

*No change of tada has reached a real product so far. On the pilot, one was merged in a test repository, on 2026-12-26. Answers to comments, failed checks and conflicts are tested only with a stand-in for GitHub.*

## Was it a good change?

tada looks for reverts after the merge. Write `Caused-by: #<number of the pull request>` in the pull request that repairs a bad change, so that it counts. `tada outcomes` shows the share of changes that were reverted within 30 days, and how often each check that failed was accepted. If you accept the same check again and again, its rule needs a look.

tada also records whether somebody changed the code between the approval and the merge. *Update branch* does not count as a change. The page **Models** shows [which models did good work](../admin/models.md#see-which-models-did-good-work).
