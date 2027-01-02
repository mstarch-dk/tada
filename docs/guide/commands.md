# Commands of tada

All commands of the client of tada (Think, Architect, Develop, Assure), by what you want to do. `tada` alone lists them, and `-h` after a command shows its flags where it has some.

- **Role** is the lowest that may use the command; the higher ones may too. *none* works without a login, *any* with any role.
- **An assistant** has the rights of its person, but never those to release, start, steer, stop, decide or read transcripts ([more](../assistants.md)).
- A command without the needed role is refused, and says which one it needs.
- Every line that the client writes shows control characters as `<U+001B>`, so that a text of an agent cannot control your terminal.

| Setting | |
| --- | --- |
| `TADA_API` | The address of the server |
| `TADA_REPOSITORY`, or `--repo <owner/name>` | The repository for commands that take the number of an item, and for others about the backlog. In a checkout, the remote `origin` counts without it |
| `TADA_CONFIRM_SECRET` | [Confirms a secret](#if-a-text-has-a-secret-in-it) in one text, for scripts |

## If a text has a secret in it

Every command that stores your text asks first when it [seems to have a secret in it](backlog.md#if-tada-finds-a-secret-in-your-text). Without a terminal, nobody can be asked. Then the command fails, stores nothing, and its error has a code. If the text is right as it is, repeat exactly the same command with it:

```bash
TADA_CONFIRM_SECRET=<code> tada item create "Example of a key" -d -
```

- **The code counts for exactly this request and your session.** After any other change of the text or the item, the error has a new code.
- `tada backlog import` asks once for the whole project. `--trial` lists the places before that, without a server.
- An assistant gets no code, and one from you does not work for it.

## Log in

| Command | What it does | Role |
| --- | --- | --- |
| `tada login` | Logs in with GitHub. `--assistant` stores the token of an assistant instead. `--dev <role>` works only with a development server | none |
| `tada logout` | Ends the session | any |
| `tada whoami` | Shows who you are, and your roles | any |
| `tada version` | Shows the version of the client | none |

## Items

| Command | What it does | Role |
| --- | --- | --- |
| `tada item list` | Open items in their order. `--ready` is what can begin, `--blocked` what waits and for what, `--mine` what you or your assistants took or you are assigned to, `--taken-by <login>` what somebody works on | viewer |
| `tada item search <text>` | Finds items by any of their texts, also finished and declined ones | viewer |
| `tada item flow` | Open items in the steps that their dependencies allow | viewer |
| `tada item view <number>` | Everything about an item | viewer |
| `tada item history <number>` | Who changed what, and when | viewer |
| `tada item create <title>` | Adds an item | operator |
| `tada item edit <number>...` | Changes one item, or the same in several. `--public` [marks it as public](../admin/unattended.md#mark-an-item-as-public) | operator; approver for `--public` |
| `tada item take <number>` | You work on it, so that nobody else begins it | operator |
| `tada item ask <number> <question>` | Asks something about an item | operator |
| `tada item answer <number> <question number> <answer>` | Answers such a question | operator |
| `tada item comment <number> <text>` | Adds a remark | operator |
| `tada item archive <number> <reason>` | Declines an item. It stays readable | operator |
| `tada item restore <number>...` | Makes a declined or finished item ready again | operator |
| `tada item promote <number>...` | Makes a draft ready | operator |
| `tada item demote <number>...` | Makes an item a draft | operator |
| `tada item rule-wrong <number> <reason>` | Says that a [rule is wrong](backlog.md#work-that-tada-does-not-do) which holds an item back as work that tada does not do. It shows what the rules found. Not for assistants | operator |
| `tada item delete --yes <number>` | Removes an item and its history for good | admin |
| `tada item mode <plan or manual> <number>...` | Lets tada wait for a person more often at released items, [also while it works on them](runs.md#change-the-mode). Fewer stops: on the page of the item | operator |
| `tada item review <high_risk or always> <number>` | Lets tada's reviewer look at the change of an item [more often than now](runs.md#choose-who-reviews-the-change). Less often, or by hand: on the page of the item | operator |
| `tada item askers <person, assistant or repository> <number>` | Says [who may ask for a review](runs.md#choose-who-may-ask-for-a-review) of an item: only a person, also an assistant, or whom the repository allows. Not for assistants | operator |
| `tada item settings` | Shows the prefix of new numbers, the default definition of done, the default mode, the [review policies](../admin/repositories.md#choose-when-the-reviewer-works) and who may ask for a review. Changing them needs admin | viewer |
| `tada item <owner/name> <file>` | Stores a bug from a file. Its first line is the title | operator |

Commands that read have `--json` for programs.

## Milestones, notes, requests and files

| Command | What it does | Role |
| --- | --- | --- |
| `tada milestone list` | Milestones, and how far they are | viewer |
| `tada milestone create <title>` | Adds one | operator |
| `tada milestone edit <key>` | Changes or archives one | operator |
| `tada note list` | [Closing notes](decide.md#the-closing-note-goes-on-to-later-agents) that other agents get, or got before they were hidden, in full. Not for assistants | approver |
| `tada note hide <run id>` | Hides one from other agents, also before the merge. Not for assistants | approver |
| `tada note unhide <run id>` | Lets agents get it again. Not for assistants | approver |
| `tada request list` | Questions that a person answers with yes or no | viewer |
| `tada request raise <question>` | Asks one, and lets items wait for it. The answer is given on the pages | operator |
| `tada backlog export <new directory>` | Writes everything as files that Backlog.md reads | operator |
| `tada backlog import <directory>` | [Brings in a project of Backlog.md](../../internal/backlogimport/README.md). `--trial` only says what would be lost, and needs no server | admin |

## Let agents work

| Command | What it does | Role |
| --- | --- | --- |
| `tada start <number>` | Starts a run on an item, and follows it. The long id works too. `--type` says [what kind of work](runs.md#which-pipeline) it is; `--pipeline bugfix` takes the older pipeline for bugs. `--work-mode` says [where it waits for you](runs.md#where-a-run-waits-for-you) | operator |
| `tada run <owner/name> <file>` | Stores an item from a file and starts it, with the same flags | operator |
| `tada plan <number>`, or `<owner/name> <file>` | [Turns a specification into an epic with drafts](backlog.md#let-an-agent-plan) | operator |
| `tada rework <number> [<file>]` | Lets an agent change a plan that nobody has approved | operator |

## Follow, steer and stop

| Command | What it does | Role |
| --- | --- | --- |
| `tada status` | Which runs work, wait, or ask a person something, what is paused, where nothing new begins and why, what planning cost, which repositories may work without an approval, and [what the last 24 hours left](runs.md#after-a-night) | viewer |
| `tada follow <run id>` | Follows a run until it ends or asks something. Ctrl-C ends only the following | viewer |
| `tada show <run id>` | Why it ended, what it cost, where its results are, and what became of its change: whether it waits for a decision, or was approved, merged, rejected or withdrawn. If it waits for a person: its plan and its questions, or who paused it or has taken it over. Also who stepped in, when and at which step | viewer |
| `tada answer <run id> <version> [<number>=<answer>]...` | [Answers a run that waits](runs.md#answer-a-run), or lets it do its plan. `--comment` adds something. An assistant may only answer questions | operator |
| `tada transcript <run id>` | What the agents said and did. tada records that you read it | operator, or higher if the repository requires it |
| `tada message <run id> <text>` | Tells the agent something. Counts as steering | operator |
| `tada interrupt <run id> [reason]` | Stops the agent, and keeps what it changed | operator |
| `tada pause run <run id> [reason]` | [Pauses a run](runs.md#pause-and-go-on) as soon as its work is safe. It then waits without a sandbox | operator |
| `tada resume run <run id> [<message>\|-]` | Lets a paused run go on, or one that somebody has taken over, without their change. A message for its next agent counts as steering | operator |
| `tada takeover <run id> [reason]` | [Takes a run over](runs.md#take-a-run-over). Its item is yours, and the clone in which you call it gets a branch with the change so far. Call it again to get the branch again. Counts as steering | operator |
| `tada hand-back <run id> [<message>\|-]` | Gives the run back with your commits on that branch. The gates and the reviewer judge them. Only for the person who has the run | operator |
| `tada stop run <run id> <reason>` | Ends a run at once | operator |
| `tada stop repository <owner/name> <reason>` | Ends the runs of a repository, and pauses it | operator |
| `tada stop all <reason>` | Ends every run, and pauses everything | operator |
| `tada resume repository <owner/name> <reason>` | Ends the pause of a repository | admin |
| `tada resume all <reason>` | Ends the pause of everything | admin |

## Decide

| Command | What it does | Role |
| --- | --- | --- |
| `tada review <run id>` | Shows a change, and everything that you need to decide about it | viewer |
| `tada review --ask [--yes] <run id>` | Shows what [a look of the reviewer](decide.md#let-a-reviewer-look) at a change that waits can cost. `--yes` starts it | operator |
| `tada review --hand-in <file> <run id>` | Stores what your own assistant found in a change that waits, as [advice](decide.md#advice-from-an-assistant) for whoever decides | operator |
| `tada file <run id> <number> <new file>` | Saves a file of a change that the difference does not show. `tada review` has the numbers | viewer |
| `tada approve [--unseen <number>] [--not-shown <number>] [--in-spite-of <name,name>] <run id> <tree> [reason]` | Lets tada open a pull request for exactly this tree. `--unseen` confirms the files that the difference does not show, and `--not-shown` the acceptance criteria that no test shows. `--in-spite-of` [accepts checks that failed](decide.md#accept-a-check-that-failed), [a finding of the reviewer, or a missing review](decide.md#accept-what-the-reviewer-says), and then needs a reason | approver |
| `tada reject <run id> <tree> <reason>` | Withdraws the change, or takes an approval back | approver |
| `tada outcomes [owner/name]` | The share of merged changes that were reverted within 30 days, and how often a person accepted each check that failed, a finding of the reviewer, or a missing review | viewer |

## Learn from results and failures

| Command | What it does | Role |
| --- | --- | --- |
| `tada scoreboard [--days <number>] [owner/name]` | [Which models did which work](../admin/models.md#see-which-models-did-good-work) in the last 180 days, how much of it was accepted, and what that cost, for each version of a model. Below that, how each provider and its models answered. The page **Models** shows the same | viewer |
| `tada failures [--days <number>] [owner/name]` | [Why runs failed](runs.md#why-runs-fail), by class, model and version of the definitions, and what came of the others. `--made-up` adds runs without a real model | viewer |
| `tada failures check [owner/name]` | Failed runs without a class, and a sample to confirm | viewer |
| `tada failures classify <run id> <class> [reason]` | Your word on why a run failed. The last one counts | operator |
| `tada failures classes` | The classes, and whose cause each one is | viewer |

## Assistants

| Command | What it does | Role |
| --- | --- | --- |
| `tada assistant token <name>` | Makes a token for an assistant, and shows it once | viewer |
| `tada assistant list` | Your assistants whose token has not ended | viewer |
| `tada assistant end <name>` | Ends a token at once | viewer |
| `tada mcp` | Serves the backlog to an assistant, offers you [conversations to begin with](../assistants.md#begin-a-usual-conversation), and lets it [read runs, plans, changes and requests](../assistants.md#ask-it-about-runs-plans-and-changes) and [prepare a decision](../assistants.md#decide-on-the-page-that-it-names), with the token of that assistant | that of its person |
| `tada agent-instructions` | Tells an assistant how to work with the backlog | none |

## Administration

| Command | What it does | Role |
| --- | --- | --- |
| `tada people` | Everybody who tried to log in, with their id | admin |
| `tada role grant <person id> <role>` | Gives a role | admin |
| `tada role revoke <person id> <role>` | Takes a role away, from the next request on | admin |
| `tada unattended` | [Which repositories may work without an approval](../admin/unattended.md), and what is missing | viewer |
| `tada unattended allow --exceptions-checked --token-checked <owner/name> <reason>` | Allows it, for runs in the modes `auto` and `plan` that are started from then on. You confirm two things that you looked up on GitHub | admin |
| `tada unattended end <owner/name> <reason>` | Lets every change need an approval again | operator |
| `tada repositories` | The repositories that tada knows, which model providers may see the code of each, and where a real model may work in the general pipeline | viewer |
| `tada repositories checks <owner/name>` | [What tada can check in a repository](runs.md#what-tada-can-check), for each language in it, and which required checks of GitHub it does not cover | viewer |
| `tada repositories add [--host <name>] [--forgejo <owner/name>] <owner/name on the product host>` | [Makes a repository known](../admin/repositories.md#5-tell-tada-about-it), at the data level `none`. `--host` is needed only with [several product hosts](../admin/repositories.md#several-product-hosts) | admin |
| `tada repositories level <owner/name> <none, eu or standard> <reason>` | [Sets who may see its code](../admin/repositories.md#6-decide-who-may-see-its-code), from the next call of a model on | admin |
| `tada repositories real-model <owner/name> <allow or refuse> <reason>` | [Says whether a real model may work](../admin/repositories.md#a-real-model-in-the-general-pipeline) in the general pipeline, from the next run on | admin |
| `tada models` | The model of each role, and the models that tada knows, with the provider, the family and the data levels of each | viewer |
| `tada models set <role> <model> [<owner/name>]` | [Sets the model of a role](../admin/models.md), for all repositories or for one | admin |
| `tada models unset <role> [<owner/name>]` | Removes that setting | admin |
| `tada tools` | Tools of the MCP servers, and which of them runs can use | viewer |
| `tada tools show <server>/<tool>` | Everything that an agent sees of a tool | viewer |
| `tada tools approve <server>/<tool> <sha256>` | Lets agents use a tool exactly as it was shown | admin |
| `tada tools block <server>/<tool> <reason>` | Takes the approval of a tool away | admin |
| `tada definitions sign --key <file> <directory>` | [Releases a version of the definitions](../runbooks/platform-config.md) | the owner, with their key |

## For developers of tada

These work on a development machine, with a database and no server. [evals/](../../evals/README.md) explains them.

| Command | What it does |
| --- | --- |
| `tada eval run <directory>` | Measures how many wrong and right patches a reviewer stops |
| `tada eval check <directory>` | Proves the verdicts of a suite |
| `tada eval snapshots <directory>` | Lists the environments that a suite needs |
