# Runs

What tada (Think, Architect, Develop, Assure) does with an item, how to follow it, and what to do when it waits or fails. The [picture of a run](../architecture/agent-run.md) has the details.

## Start

A released item begins by itself where that is switched on. Otherwise start it with its number:

```bash
tada start --type bug_fix MR-12
```

A number is unique only in its repository. tada takes the one of `--repo <owner/name>`, then of `TADA_REPOSITORY`, then of the remote `origin` of your checkout. Flags stand before the number. The command says the number, the repository and the title of the item, so that you see whether it is the right one. The long id of an item works too, without a repository.

An administrator has [set the models](../admin/models.md). `--model <model>` chooses another one for this run, and `tada models` shows which there are. `--detach` only starts the run and does not follow it. `tada run <owner/name> <file>` stores an item from a file and starts it in one step.

### Which pipeline

A run that you start uses the general pipeline `work`. With `--type` you confirm what kind of work it is. You can leave it out if the item was released with one.

| `--type` | For |
| --- | --- |
| `bug_fix` | Something gives a wrong result |
| `small_feature` | Something new |
| `test_addition` | Tests, and nothing else |
| `refactoring` | Better code that does the same |

The type decides which checks count, so choose it with care. After the checks, a reviewer of another model family can look for faults, [if the review policy asks for it](#choose-who-reviews-the-change). A fault that blocks sends the agent back to work.

**`work` uses a real model only in a repository where an administrator [has allowed it](../admin/repositories.md#a-real-model-in-the-general-pipeline).** `tada repositories` shows where. Elsewhere it runs only with a script or a recording in place of a model (`--mode fake` or `replay`), and such a change never goes to GitHub. There, fix a real bug with the older pipeline, which needs no type and has no reviewer:

```bash
tada start --pipeline bugfix MR-12
```

`--pipeline bug` means the same. A released item that begins by itself uses the pipeline that an administrator [chose for the repository](../runbooks/stop-runs.md#let-tada-start-released-items), which is `bugfix` unless they say otherwise.

## Follow

```bash
tada follow <run id>
```

```bash
tada show <run id>
```

`follow` shows what happens until the run ends. `show` says how it stands or why it ended, what it cost, and where its change, transcript and gate results are. On the pages, *Runs* lists all of them, and the page of a run has its steps, gates and findings.

**The page of a run and [*Waiting for me*](#waiting-for-me) show news by themselves,** within a minute. You need no `tada follow` for that.

- **What you read, write or decide on stays.** If the news would change it, such as another plan, or an agent that finished while you write it a message, the page only says that there is something new. *Show what is new* loads it. A text that you have not sent can be lost then.
- **After the end of a run, its page stays as it is,** so the change that you decide about is never exchanged. To see what became of the pull request, use *Refresh*.
- **A hidden tab asks for nothing.** When you come back to it, it looks at once.
- **All other pages** show news only after *Refresh*, or when you open them again. An open page does not keep you logged in.

One run usually goes like this:

1. **An agent works** on the item in a sandbox.
2. **[Gates](../architecture/pipeline.md#gates-of-phase-1) check its commit.** If one fails, the agent gets the result and tries again, three tries in all. If tests only reached their time limit, tada runs the gates once more by itself, and the agent may then leave its change as it is. The page of the run shows each round of gates, and the approver reads why there was another one. After the last try, a person can [accept some of the checks](decide.md#accept-a-check-that-failed). A file that no agent may change ends the run at once.
3. **In the pipeline `work`, a [reviewer](#which-pipeline) looks at it,** if [the review policy](#choose-who-reviews-the-change) asks for that. If it leaves nothing usable twice, or a finding still blocks after the third try, the change goes on, and a person can [approve it in spite of that](decide.md#accept-what-the-reviewer-says).
4. **The change stays on a branch of its own,** and waits for the [decision](decide.md).

**After the gates, the mode says what happens.** In `auto` and `plan`, tada opens the pull request by itself where the owner [allowed that for the repository](../admin/unattended.md). Otherwise, and in `manual`, the change waits for your approval.

## Where a run waits for you

Each released item, and each run that changes code, has a mode:

| Mode | After the plan, before any code changes | A question before the work | A question during the work | Before the change goes to GitHub |
| --- | --- | --- | --- | --- |
| `auto` | Goes on | Ends the run | Ends the run | Goes on, where the owner allowed it |
| `plan` | **Waits** | **Waits** | Ends the run | Goes on, where the owner allowed it |
| `manual` | **Waits** | **Waits** | **Waits** | **Waits** |

- **The mode changes no check.** The gates are the same in all three, the [review](#choose-who-reviews-the-change) is a choice of its own, and a person always merges on GitHub.
- **You choose it at the [release](backlog.md#release-items-to-tada),** or when you start a run yourself: `tada start --work-mode plan MR-12`. If you choose none, the default of the repository counts. That is `auto`, until an administrator changes it with `tada item settings --default-mode`.
- **Where the owner has not allowed work without an approval,** all three modes work too. The change then waits for your approval at the end.
- **If something needs a person,** such as a gate that failed, the change waits in every mode.

`--mode` of `tada start` is something else: how the run reaches its model.

### Change the mode

On the page of the item or of its run, also while the run works. It counts from the next point where the run could wait.

- **To `auto` while a run waits for your yes to its plan:** the run goes on at once. The page says so before you confirm.
- **A question still needs its answer,** and a finished change that waits for your approval still needs that.
- **Towards more stops** there is also a command, which your assistant may use too: `tada item mode manual MR-12`. Fewer stops are only for a person, on the page.

## What tada can check

Before you release an item, see what tada can check in its repository: the button *What tada can check* in the backlog, the link on the page where you release items, or `tada repositories checks <owner/name>`.

- **Each language has the same four capabilities, with a level:** the results of tests, changes of tests, new packages, and tools without a network. Below the best level, *For the work* says what it leaves to you. [All levels](../languages.md#capabilities).
- **Other files** are those of which tada knows no language.
- **Required checks on GitHub** are those that can still fail after a change has passed in tada.
- **The languages come from the names of the files on `main`,** and are counted again after each new commit there. They are only for you to read: every gate works the same, whatever the page says.

## Choose who reviews the change

The gates look at every change. Whether tada's reviewer, a model of another family, looks at it too is the **review policy**. It finds faults that no test shows, costs money, and lets another provider see the code.

| Policy | tada's reviewer looks |
| --- | --- |
| `never` | Not at all. This is the default of a new repository |
| `high_risk` | If the [risk tier](decide.md#look-at-it) of the change is high. tada measures that, and no agent has a say |
| `always` | At each change |
| `by_hand`, only for one item | Not at all. The change waits for you in every mode, and you go through it, for example [with your own assistant](../assistants.md#ask-it-about-runs-plans-and-changes) |

**What you choose for an item wins,** in both directions. Otherwise the [rules and the default of the repository](../admin/repositories.md#choose-when-the-reviewer-works) count, as they were when you released the item. The item, its run, the plan that waits for your yes and the change all say which policy counts and why.

| When | How |
| --- | --- |
| Before the work | On the page of the item, at its [release](backlog.md#release-items-to-tada), or with `tada run --review always` for one run |
| With the plan | Next to the plan, on *Waiting for me*. Change it before you say yes |
| While tada works | On the page of the item or the run. It counts until the gates have passed. After that, tada says that it is too late |

- **Once the change waits for you,** you can still [let a reviewer look](decide.md#let-a-reviewer-look).
- **Your assistant can only make it stricter,** and only where [an assistant may ask for a review](#choose-who-may-ask-for-a-review). The command makes it stricter too: `tada item review always MR-12`.
- **A review that nobody can do is refused at once,** and never left out: if the pipeline is `bugfix`, if no model is set for the reviewer, or if the data level of the repository does not allow that model.
- **Without a review, a change waits for a person in every mode** if it alters a test that existed, or if a gate warned.
- **With a review too, it waits** if it alters a test file in which tada [cannot tell tests apart](../languages.md#capabilities).

### Choose who may ask for a review

A review costs money, and an assistant could ask for one each time to be safe. So at first only a person may ask, for a review of a change that waits and for a stricter policy. The first of these that says something counts:

| Where | Who changes it |
| --- | --- |
| The item: on its page, or `tada item askers assistant MR-12` | operator |
| The type of work in the repository | admin |
| The repository | admin |
| The installation | admin |

An administrator finds the last three in [Choose when the reviewer works](../admin/repositories.md#choose-when-the-reviewer-works). No assistant can change any of them, and the agents of tada can never ask.

## Answer a run

In `auto` a run takes the most sensible reading of the item, or ends with its question. In [`plan` and `manual`](#where-a-run-waits-for-you) it waits for you.

While it waits, its item is in `needs_info`. It costs nothing, takes no place from another run, and has no time limit.

### Waiting for me

The page *Waiting for me* has everything that waits for a person, in all repositories:

| Quick decisions | You |
| --- | --- |
| Questions of agents | Answer them there. The plan and the item stand next to them |
| Plans | Say *Go*, also with what you want different. *All plans go* is one question for a whole repository, for example in the evening |
| [Requests](backlog.md#answer-requests) | Say yes or no. tada says what a yes does |
| [Paused runs](#pause-and-go-on) | Let them go on, on the page of the run |
| Changes | [Approve or reject](decide.md) them on the page of the run, where you see the difference |
| Closed without a change | You released these items or started their runs, and the agent found nothing to do. Read its reason, which nothing has checked. Click *Agreed*, or open the item and make it ready again if the reason is wrong. Only you see them, and they stay until then |

Below them are the [runs that a person has taken over](#take-a-run-over) and the items that are work for a person, and how many drafts there are. You can [change the mode](#change-the-mode) of a run there too, and the page of a run has the same form.

[Your assistant](../assistants.md#decide-on-the-page-that-it-names) can pass on your answer to a question, but no yes to a plan.

### On the command line

`tada status` lists the runs that wait, and `tada show` prints the plan, the questions, and the command that answers them, which has the version of the item that you read:

```bash
tada answer <run id> <version> 1="Ten items on a page" 2="No"
```

- **Without a question, the command says yes to the plan:** `tada answer <run id> <version>`. With `--comment "Leave the export alone"` the agent also reads what you want different.
- **Each question needs an answer.** One that somebody has written on the item, also your assistant, counts when you send yours. If the item has changed since you read it, tada refuses: read it again.
- **An answer or a comment counts as steering,** like a message. A plain yes to a plan does not.
- **A new agent then goes on,** with your answers and the change so far. If `main` moved meanwhile, it starts from the new one, gets the names of the files that changed, and has to check its plan again. In `plan` it can then ask once more if the plan does not fit any longer.
- A run takes nine answers in one try, a yes to its plan included. Its next question ends it. If you do not want its work any more, stop it.

## Steer

While a run works, its page has a form to send its agent a message, to [pause the run](#pause-and-go-on), to [take it over](#take-a-run-over) and to interrupt the agent. *What people did* below shows each of these with the person, the time and the step. The commands do the same:

```bash
tada message <run id> "The discount is before tax"
```

The agent reads it before its next step. **This counts as steering:** somebody else has to approve the change then, if there is somebody with that role.

```bash
tada interrupt <run id> "It works on the wrong file"
```

This stops the agent and keeps what it changed. The run ends, and the item goes to a person. To go on later, pause the run instead.

### Pause and go on

```bash
tada pause run <run id> "I want to look at the design first"
tada resume run <run id> "Use the table that is there"
```

- **The run stops as soon as its work is safe.** An agent that changes code stops at once, and what it changed is kept on the branch of the run. The gates and the reviewer finish their step first, which can take some minutes.
- **A paused run costs nothing,** takes no place from another run and has no time limit, like a run that waits for an answer. Its item stays `in_progress`.
- **To let it go on,** use the page of the run or the command. It waits for a place, and a new agent then goes on with the work, on the same `main` as before. The pause does not count as a try.
- **The message is optional.** With one, you have steered the run. A pause alone does not count as steering.
- **A pause can be taken back** until it is in effect, with the same command and without a message.
- **What cannot be paused:** a run that waits for you already, which holds nothing, and a run that only makes or changes a plan.
- Only a person with the role operator can pause a run or let it go on, and no assistant.

### Take a run over

You go on with the work of a run yourself, in your own clone of the product, and hand it back to tada. Use it when you would rather change the code than explain it to an agent.

Call this in your clone. The button *Take the run over* on the page of the run does the same, except for the branch:

```bash
tada takeover <run id> "I know this part"
```

- **The run stops as soon as its work is safe,** as for a pause, and you have its item. You can also take over a run that waits for your answer or is paused.
- **You get a branch, such as `tada/MR-12`,** with the change so far as one commit after the commit of `main` on which the run works. Nothing else in your clone changes. You see no more than on the page of the run, and need no login except your own for the product at GitHub.
- **An agent wrote that commit,** and perhaps nobody has read it. Read it before you run it.

Commit what you change after that commit, and hand it back from the branch:

```bash
tada hand-back <run id> "The last page counts too"
```

- **The gates and the reviewer judge your change** like the work of an agent. If something is wrong, an agent repairs it with the tries that are left, and reads your message. If no try is left, the run comes back to you with the reason.
- **It also comes back at once** if tada cannot take the change: it is too large, or changes a [protected file](../adr/0016-protected-paths-and-dogfooding-rules.md). Its page and `tada takeover <run id>` say why. Change it on the same branch, and hand it back again.
- **Do not merge or rebase the branch.** tada compares the change with a newer `main` itself. The command refuses a merge, a rebase and changes that are not committed.
- **To give it back without a change,** use the page of the run or `tada resume run`. Any operator can do that, or stop the run, for example if you are ill. What you did not hand back stays in your clone.
- **It counts as steering:** somebody else has to approve the change then, if there is somebody with that role. The [scoreboard](../../internal/scoreboard/README.md) counts it as changed by a person.
- **The pull request says** that an agent and a person made the change, without your name.
- **What cannot be taken over:** a run that has not begun or has ended, and one that only makes or changes a plan. Take the item instead. Only a person with the role operator can take a run over, and no assistant. Your assistant can work on the branch in your clone.

## Stop

| Command | What it does |
| --- | --- |
| `tada stop run <run id> "why"` | Ends one run at once, with its agent |
| `tada stop repository <owner/name> "why"` | Ends the runs of a repository, and pauses it |
| `tada stop all "why"` | Ends every run, and pauses everything |

After a pause, only an administrator can let it go on, with `tada resume`. [What a stop does](../runbooks/stop-runs.md#what-a-stop-does) says what is left behind.

## When something waits

`tada status` shows what is paused, which runs work, and why others wait.

| It waits because | What helps |
| --- | --- |
| All places are taken. Two runs work at the same time | Wait |
| The money for the day is spent | Wait, or ask an administrator to [change the limit](../runbooks/stop-runs.md#change-a-limit) |
| The repository or everything is paused | Read the reason. tada pauses a repository by itself after several failures in a row. An item that was only too hard is no failure in this sense. On the pilot, the server administrator gets a mail about it |
| Ten changes of the repository are open, with runs that work and changes that wait for a decision | Merge, close or reject some |
| The item waits for another one, or for an answer | The page of the item names it |
| It asks something | `tada show` has the question, and [the command that answers it](#answer-a-run) |
| It works, but nothing new appears | `tada follow` shows the last step. A run without a sign of life ends [by itself](../limits/README.md#from-a-symptom-to-the-limit). Do not wait for it if it costs too much: stop it |
| The item is released, and nothing happens | The page of the release says what holds everything up. Perhaps nothing starts by itself in this repository |

## After a night

`tada status` also lists what the runs of the last 24 hours left, with what each one cost:

| Line | Meaning |
| --- | --- |
| `ready` | A pull request is open: decide about it on GitHub |
| `draft` | tada could not finish the change. The line says what is missing |
| `undecided` | The change has no pull request yet. It waits for [your decision](decide.md), or tada opens the pull request in a minute |
| `left` | Nothing of it is open on GitHub, and the line says why |
| `merged` | Somebody merged it already |

The line `together` counts them and adds up the cost. A plan is not in the list, but its cost is in the last line of `tada status`.

## When a run has ended

`tada show <run id>` has the reason. The item is then:

| State of the item | Why | What you can do |
| --- | --- | --- |
| `in_progress`, with a change | It went well | [Decide](decide.md) |
| `in_progress`, and the run changed nothing | It answered [a comment on the pull request](decide.md#ask-for-a-change) with words | Read them there |
| `ready`, with an open request | The agent needs a decision | Answer it. After a yes, tada begins again |
| `needs_info`, with a question | The agent cannot do the work without an answer that is more than a yes or a no | Answer it on the item (`tada item edit --help`), make the item ready, and release it or start a run. The next agent reads the question and the answer |
| `declined`, with a reason | The agent found that nothing has to be done | Read the reason, also on the page [Waiting for me](#waiting-for-me). If it is wrong, make the item ready again and say what is missing |
| `needs_person`, and the reason names drafts | The agent proposes to split the item into them | Make the good drafts ready, and decline the others. Decline the item too if the drafts have all of its work |
| `in_progress`, with a draft | tada could not finish the change, but it is safe to show. The [draft](decide.md#a-draft-on-github) says what is missing | Finish it on GitHub, or close it |
| `needs_person`, otherwise | Three tries failed, a limit was reached, a person stopped it, or the change was rejected | See below |

For an item that needs a person:

1. **Read why,** and what the gates found.
2. **Improve the item** if the agent misunderstood it: add what it did not know to the description or the criteria. A new run starts from nothing and sees only that.
3. **Start a new run,** do the work yourself, or decline the item.

The page of the run says at each step how many answers were cut: of the model at its limit, and of tools of which the agent got only the beginning or nothing. The agent is told when it misses a part of an answer of a tool, or when a call of its own was cut off, so a few do no harm. If there are many, or an agent forgot something, or a run was dearer than expected, look in [from a symptom to the limit](../limits/README.md#from-a-symptom-to-the-limit).

## Why runs fail

`tada failures` counts the failed runs by class, by model and by version of the definitions. Each class has one cause, so that a model is not blamed for what it could not help:

| Cause | For example |
| --- | --- |
| model | It misunderstood the item, made mistakes, or reached its limit |
| item | It was unclear or contradicted itself |
| tada | A defect, a gate that is too strict, or something that nobody told the agent |
| provider | The model did not answer |
| environment | A tool, the sandbox or an unstable test |

A run that asked a question or that a person stopped is not a failure.

**tada names the certain cases by itself.** For others a model can propose a class, if an administrator has [set one](../admin/models.md#let-a-model-say-why-runs-failed). You have the last word:

```bash
tada failures check
tada failures classify <run id> spec_ambiguity "The item did not say which discount"
```

The list has the runs without a class, a sample of the others, and every proposal that takes the blame off a model. Such a proposal counts only after you have confirmed it. `tada failures classes` explains the classes. You can also classify a run that made a change, for example if a bad change passed the gates.

## Read what an agent did

```bash
tada transcript <run id>
```

It shows all that the agents said and did. You need the role `operator`, or a higher one if the repository requires it. **Your name is recorded each time,** and after 30 days the transcript is gone.
