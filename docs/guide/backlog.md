# The backlog

How to describe work for tada (Think, Architect, Develop, Assure), bring it into an order, and release it. The backlog is the one list for a product. People, their assistants and tada work from it. Why it is built this way: [ADR-0038](../adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md).

## A good item

An agent gets the title, the description and the acceptance criteria of its item, the title and description of the epic, the results of what the item depended on, and the questions of the item that have an answer. **It does not see comments, open questions or the plan.** So everything that matters belongs in the description or the criteria.

| Part | Write |
| --- | --- |
| **Title** | The problem or the result, in one line |
| **Description** | Why it matters, what happens now, and what is not obvious. Not how to do it |
| **Acceptance criteria** | How somebody sees that it is done. Each one can be checked: "The export has one line for each invoice", not "The export works well" |
| **Size** | One result that can be reviewed alone, at most about 400 changed lines without tests |

**Only bug fixes reach GitHub today.** For a bug, tada wants a test that fails before the change and passes after it. [Other types of work](runs.md#which-pipeline) can only be tried so far. For what it refuses, such as migrations or logins, mark the item *for a person*. Then it has its place in the order, and tada never begins it. [Fixed rules](#work-that-tada-does-not-do) find some of this work before a release. The [list of refused work](../adr/0006-supported-and-refused-task-types-for-the-mvp.md#refused) also says what you can do instead.

## Create and change items

On the pages: *Backlog*, then *New item* in the line of your repository, or the same button on its page. The page of an item has everything about it, and each part can be changed there. If somebody else was faster, the page says who changed what and keeps your text.

**You do not have to know numbers and names by heart.** Type a part of it, and the field suggests what fits:

| Field | Suggests | Something else |
| --- | --- | --- |
| *Part of*, *Waits for*, and the links on the page of an item | Items by number or title, with their state | The number of any other item |
| *Labels*, *Assigned to* | What this repository already uses, the most used first | Any new value: type it and press Enter |
| *Milestone* | The milestones that are not archived | Nothing: a milestone must exist |

Choose with the mouse, or with the arrow keys and Enter; Escape closes the list. What you chose stands above the field, and × removes it.

**From the page of an item** you add what turns up while you work on it. You type no number, and the page of the new item has the way back.

| Button | The new item | When |
| --- | --- | --- |
| *Add sub-task* | Is part of this one. The form suggests its milestone and labels, and you can change them | The item is too large, or a part is missing. Also on the map, at each epic |
| *Add blocker* | Must be done first: this one waits for it | You cannot go on without it |
| *Add follow-up* | Was found while working on this one, and holds nothing back | It can be done later |

**Let a model propose acceptance criteria.** Below the criteria, in the form of a new item and on the page of an item, is *Propose criteria*. It needs the role operator, and a model that an administrator has [set for it](../admin/models.md#let-a-model-propose-acceptance-criteria). If it is not there, the page says why.

1. **Write the title and the description first.** The model reads them, the criteria that you have and the epic, and nothing else: not the code. On the page of an item it reads what is saved.
2. **Click.** The button says what it costs at most. Nothing is asked before that. The answer takes some seconds.
3. **Look at each proposal.** It says what must be so, and after *Check:* how somebody sees it. Change the text if you want, then *Take over* or *Drop*. Your own criteria stay as they are, and nothing is saved that you did not take over. In the form of a new item, what you took over is saved with *Create*.
4. **Answer what the model asks.** If the description is too vague, it asks instead of guessing. Write the answer into the description, and ask again.

It is only a proposal: a model can miss what matters or misread the item, so read it as you would read that of a stranger. *Cost of planning it* on the page of the item has what these questions cost.

**To split an item quickly,** use *Add several sub-tasks* at the top of its page. Choose once whether all of them are ready or only drafts. Then write a title, press Enter, and write the next one: you do not have to wait. Each gets the milestone and labels of the item you are on, and you fill in the rest later on its own page. A title that was refused stays in a field with the reason, where you can change it and send it again.

**If the link of a blocker is refused,** the new item is there all the same. Its page says why, and *Try the link again* adds only the link, not a second item. The usual reasons:

- **Somebody changed the first item** while you wrote. Try again.
- **It would make a circle:** the new item itself waits for something that waits for the first one, so none of them could begin. Remove a link under *Links to other items* on the same page, then try again.

On the command line:

```bash
tada item create "Rounding differs in the export" --type bug --ac "Both show the same total" --blocked-by GS-1
```

```bash
tada item edit GS-2 --add-label export --priority medium
```

```bash
tada item view GS-2
```

`tada item create -h` shows all flags. A text of several lines comes from the standard input with `-`, such as `--description -`.

## If tada finds a secret in your text

**An item is no place for a password, a key or a token.** Agents and the providers of their models get the text, everybody who may read the backlog sees it, and it stays in the history. So tada looks for secrets with a known form before it stores what you write: tokens of GitHub, GitLab and Slack, keys of AWS, Google, Stripe and model providers, private keys, a password in an address, an `Authorization` header, and lines like `DB_PASSWORD=...`.

If it finds one, **nothing is stored,** and tada says in which field it is and what kind it seems to be:

- **On the pages,** a question opens. *Go back and take it out*, or Escape, brings you back to your text. *Store it as it is* stores exactly this text.
- **On the command line,** `tada` asks the same. Only the word `yes` stores it. [Scripts](commands.md#if-a-text-has-a-secret-in-it) have a way of their own.
- **Your assistant cannot confirm it.** It takes the secret out, or asks you to write the text yourself.

Confirm only what is no real secret, such as an example. **If it is a real one that was stored anywhere, change it where it is used:** taking it out later leaves it in the history.

- This holds for everything that you write into tada: items, comments, answers to agents, messages to a run, requests and reasons.
- If you change a text that has a confirmed secret in it, tada asks again. Taking an entry out of a list needs no answer.
- When you change several items at once, none is changed until you answer.
- **tada cannot find everything:** a password in a sentence has no known form. The code that you hand back to a run is checked by the gate for secrets, and not here.

## States

| State | Means | What you do |
| --- | --- | --- |
| `draft` | Nobody has agreed to it yet | Make it ready, change it, or decline it |
| `needs_info` | Information is missing, or an agent has a question about the item | If a run waits for the answer, [answer the run](runs.md#answer-a-run). Otherwise answer the question on the item or add to the description, make the item ready and release it again |
| `ready` | It can be planned with and released | Release it, or take it yourself |
| `in_progress` | tada or a person works on it | Wait, or [follow the run](runs.md) |
| `needs_person` | A run failed or was stopped, an agent proposes to split the item, or a change was rejected | [Look why](runs.md#when-a-run-has-ended), then start again, change or decline it |
| `done` | It is merged, or a person completed it | |
| `declined` | It is not wanted, or an agent found nothing to do. The reason stays readable | If the reason is wrong, make it ready again |

"Blocked" is not a state. It follows from the items and requests that an item waits for.

## Order and goals

- **An epic** is an item that holds others. Create the items with `--parent`, with *Add sub-task* on the page of the epic or on the map, or many at once with *Add several sub-tasks* on its page.
- **`--blocked-by`** names what must be done first. tada keeps to it.
- **Priority** decides among those that can begin, and the rank among those with the same priority.
- **A milestone** groups items for a date or a release.

The map on the page of the backlog shows all of this, and above it:

- **Waits for a person:** every item and request where somebody has to act, with the reason. Look here first.
- **What frees the most:** the items that hold back the most others.

On the command line, `tada item list --ready`, `tada item list --blocked` and `tada item flow` show the same.

## Find items, and see your own work

**My work,** next to *Map* and *List and order*, shows the open items that you have taken or are assigned to. What one of your assistants took for you is there too. On the command line: `tada item list --mine`.

**The list** (*List and order*) has a search and the state at the top, and the rest under *More filters*:

| Filter | Finds |
| --- | --- |
| **State** | All open items, unless you choose another state or *All* |
| **Milestone, type, label** | Items that have it |
| **Priority** | Items without a priority count as medium, as in the order |
| **Can begin or blocked** | *Can begin*: ready, and nothing holds it back. *Blocked*: waits for another item or a request |
| **Assigned to** | Who should do it, by login |
| **Taken by** | Who works on it now, by login, also through an assistant. `tada` finds what tada works on |

- An item must fit all the filters. A choice and a suggestion count at once; after typing anything else, press Enter.
- **The search suggests items too,** by number or title. Choose one with the arrow keys or the mouse, and its page opens. Enter alone searches in all texts.
- **The active filters stand above the list.** Click one to remove it, or *Remove all*.
- **The address of the page has the filters,** so you can keep it or send it to somebody. *My work* shows each person their own.
- You can change the order by hand only without filters, because a move is about the neighbours of an item.

## Change several items at once

In the list (*List and order*), an operator can set the milestone, the priority or the labels of several items together:

1. **Tick the items,** or the box above them for the whole list. With the keyboard, go to a box with Tab and press the space bar.
2. **Choose *Change them together*** at the bottom of the window. In the form, set what all of them should get. Everything else stays as it is in each item.
3. **Read what will happen.** Above the button it says how many items change, and what each choice replaces in how many of them.
4. **Press *Change … items*.** Either all of them are changed, or none.

- **Somebody was faster?** Then nothing is saved. The page names the item, who changed it and what. Your selection and your choices stay. *Show it as it is now* loads the list again.
- **At most 100 items at once.** With more, the page offers to keep the first 100.
- **Only items that the list shows are changed.** If a filter hides an item that you ticked, the page says so.
- *Remove labels* takes a label from those items that have it.

On the command line: `tada item edit GS-3 GS-4 --priority high --add-label ui`.

## Work on an item yourself

Take it, so that neither tada nor somebody else begins it:

```bash
tada item take GS-3
```

Write `Completes: GS-3` in a line of your pull request on GitHub. After the merge, tada makes the item done and frees what waited for it. `Item: GS-3` only links the two. *The service `integrations` does this. It runs on the pilot, but no repository is connected there yet.*

## Let an agent plan

For something larger, hand over a specification, and an agent proposes an epic with drafts. The specification is an item, or a file whose first line is the title:

```bash
tada plan --repo acme/go-stockroom GS-10
```

```bash
tada plan acme/go-stockroom specification.md
```

1. **Read the epic first.** It begins with the faults that tada found in the plan, and the parts of the specification that no item covers. A plan with faults is stored too. tada does not judge whether an item does all that its part asks for.
2. **Ask for changes** as often as you want. A longer request goes in a file, or in `-` for the standard input:

   ```bash
   tada rework --request "Do the colours too, and first." GS-12
   ```

   If the specification itself changed, give the new text with `--specification <file>`. The number is that of the epic or of the specification.
3. **Look at the page of the plan,** with a link on the epic. It shows the faults, what each round changed, and which of the changed items a person had edited.
4. **Approve the plan there.** The epic and its drafts become ready, and no agent can change them any more. You can also make single drafts ready with `tada item promote`.

**Nothing of this starts work.** To plan again from nothing, decline the epic and its drafts, change the specification and start again. When a round ends in the middle, what it had changed stays, and the page says so.

*Plans were only made with a scripted model so far. Nobody knows yet how good those of a real one are.*

## Release items to tada

**With a release you say: tada may do this, with this text.** Only a person can release, and only on the pages: on the backlog choose *Release items*, or *Release to tada* on an item. [Your assistant](../assistants.md#decide-on-the-page-that-it-names) can say what is missing and give you the address of the page with the items chosen.

1. **Choose** one item, several, or an epic, which stands for the open items inside it.
2. **Answer the questions** at the top. An item begins only when each request that it waits for has a yes. A need that shows only during the work ends the run, and tada asks then.
3. **Read what the agents get,** and leave out what is not clear. Nobody else judges that. The page helps with what fixed rules can see:
   - **What is missing:** a description, the type of work, and for a feature its acceptance criteria. Without these, an item cannot be released.
   - **Work that tada does not do,** [see below](#work-that-tada-does-not-do).
   - **Likely duplicates,** by similar words. Declined items count too.
   - **About earlier runs:** if tada has worked on the item before, how that ended, and why somebody rejected a change. The agent gets exactly this text, so a clear reason at a rejection helps the next run. A comment on a pull request that you closed on GitHub does not reach it: write into the item what was wrong.
4. **Choose the type of work** of each item. [The checks go by it](runs.md#which-pipeline). A repository offers only bug fixes, or all four types if an administrator has [chosen the general pipeline](../runbooks/stop-runs.md#let-tada-start-released-items) for it.
5. **Choose the mode,** for all items or for one: [where tada waits for you](runs.md#where-a-run-waits-for-you). The default of the repository is chosen already.
6. **Choose who reviews the change,** if the policy of the repository does not fit: [the review policy](runs.md#choose-who-reviews-the-change). The page says what counts for the type that you chose.
7. **Look at the cost.** The page adds up the items that you ticked, and shows the limits next to it.
8. **Release.**

| Then | |
| --- | --- |
| **When it begins** | By itself, the highest priority first, if an administrator has switched that on for the repository. The page says what holds everything up |
| **If a text changes** | When an assistant or an agent changes the title, text or criteria, or the text of the epic, the release ends. Read it and release again |
| **If you want more or fewer stops** | [Change the mode](runs.md#change-the-mode) on the page of the item, also while tada works on it |
| **If you change your mind** | End the release on the page of the item. A run that works already has to be [stopped](runs.md#stop) |
| **What it costs** | Each item costs money for the model, up to the [limits](../limits/README.md) that the administrator set. The estimate is the middle of the last runs of that type with that pipeline and model, at most 20. With fewer than three, the page says that there is no estimate. It is no promise |
| **Public items** | Where the owner [allowed work without an approval](../admin/unattended.md) in a public repository, an item needs the mark *public* before you can release it. An approver gives it |
| **New packages** | Runs may pull packages only if the person who released is an administrator |

### Work that tada does not do

Some work is [refused](../adr/0006-supported-and-refused-task-types-for-the-mvp.md#refused), such as a database migration, a change of the deployment, a new layout or a login. Fixed rules look for it in the title, the description and the criteria, before an agent costs money. They find plain phrases such as "add a migration", files such as `styles.css`, and items of the types `docs` and `spike`. **They hold the item back,** also from a start by hand with `tada start`, and the page shows which words they found and what you can do instead.

- **The rule is right:** mark the item *for a person*, or split it. A person writes the migration, and tada does the rest after it.
- **The rule is wrong,** because the text is about something else: say so on the page, with the reason. You need the role `operator`. Without the pages:

  ```bash
  tada item rule-wrong GS-2 "It is about the migration of birds"
  ```

  This counts until the title, description, criteria or type changes. It is in the history of the item.
- **It is no exception.** If the change then does touch such files, a gate stops it, and the agent was paid for nothing.
- **The rules miss work** that is described in other words. So read the text yourself.

## Answer requests

A request is a question that a person answers with yes or no. It comes from tada, an agent, or `tada request raise`. You find it on the page [Waiting for me](runs.md#waiting-for-me) and on the page of the backlog, with what it holds back. You answer it on the first, on the page of an item that it holds back, or with the release. One that holds back no item is at the top of the page of the backlog, and you answer it there.

- **tada says what a yes does,** and whose words the question is. An agent can write a question that sounds harmless.
- **A yes** lets the items begin, and the agent is told. It opens nothing by itself.
- **A no** keeps them blocked: change or decline them.
- Some requests can be answered only by an administrator. The page says so.

`tada request list` shows them. The answer is given on the pages only.

## Follow-ups from agents

An agent that notices other work proposes it as a draft, at most five in one run, with a link to its own item. The page of a draft shows items with similar words. It misses duplicates that use other words. Make it ready, change it, or decline it.

## Decline, delete, export

- **Decline** what is not wanted, with the reason: `tada item archive GS-4 "The export goes away"`. `tada item restore` brings it back.
- **Delete** only what should never have been there, because its history goes too. It needs the role `admin`.
- **Export** the backlog as files, as a copy for when the server is down: `tada backlog export <new directory>`.
- **Bring in** a project from Backlog.md: [how, and what gets lost](../../internal/backlogimport/README.md).
