# internal/promotion

The promotion of tada (Think, Architect, Develop, Assure): it brings the change of a run to a pull request on the product, after a person approved exactly its tree, or without that where the owner allows it (threat T20). A person decides on the page of the run in [web/](../../web/README.md) or on the command line; both use the same API. The pictures are in [promotion.md](../../docs/architecture/promotion.md).

```bash
go run ./cmd/tada review <run>                  # effect, difference, gates, cost, what was not checked
go run ./cmd/tada file <run> <number> <new file>  # save a file that the difference does not show
go run ./cmd/tada approve [--unseen <number>] [--not-shown <number>] [--in-spite-of <name,name>] <run> <tree> ["why"]
go run ./cmd/tada reject <run> <tree> "why"
go run ./cmd/tada outcomes [owner/name]          # the revert rate within 30 days, the signals behind it, and how often a failed gate was accepted
```

| Part | Runs in | Does |
| --- | --- | --- |
| [evidence.go](evidence.go) | `orchestrator-worker` | Stores what the person will see, in the step that delivers the change |
| [api.go](api.go) | `api` | Shows it, and records the decision |
| [keeper.go](keeper.go) | `integrations` | Copies the product's `main` to Forgejo, promotes, and follows every open pull request. Once a minute for each repository, and every 10 seconds or so while it has an open pull request |
| [row.go](row.go) | `integrations` | Makes the [prepared row](../../docs/architecture/promotion.md#the-prepared-row), publishes it as `candidate`, and brings the next pull request up to date |
| [internal/producthost](../producthost/README.md) | `integrations` | All calls to the host of the product: pull requests, comments, checks and its conditions |
| [feedback.go](feedback.go) | `integrations` | Decides which of them count, keeps them for the worker, and puts the change of a follow-up on the pull request |
| [change.go](change.go) | both | `Load` decides whether a change may be promoted |
| [required.go](required.go) | all three | What a change of the pipeline `work` had to show, the minimum that no definition can loosen, and what a person can accept |
| [review.go](review.go) | `api` | The result of the reviewer, without its words |
| [criteria.go](criteria.go) | both | What the person sees of the acceptance criteria, and how many they must confirm |
| [outcome.go](outcome.go) | `integrations` | Records what a merge put on main, and reads reverts and blames once an hour (ADR-0018) |
| [links.go](links.go) | `integrations` | Works out which merged change each revert and blame is about, and whether it counts (ADR-0018) |
| [items.go](items.go) | `integrations` | Reads which items of the backlog the merged pull requests of people name or complete, every five minutes (ADR-0038) |
| [look.go](look.go) | `integrations` | Looks every five minutes whether tada may deliver anything to a repository (ADR-0054), and whether without an approval (ADR-0040) |
| [edits.go](edits.go) | `integrations` | Records whether somebody changed the code between the approval and the merge |
| [outcome_api.go](outcome_api.go) | `api` | Shows the revert rate and the signals |

## What to know

- **One check, used twice.** `Load` runs before the approval and again before the promotion: every gate passed for this tree, a real model did the work, and what the person sees is stored. **No setting makes it weaker.** A run with the modes `fake` or `replay` is always refused; the tests of the success write the rows of a real run into a throwaway database.
- **A promotion has one of two grounds,** and names it: an approval, or the permission of the owner. `Change.byPermission` decides which one a waiting change can take. A change that a person has decided about never goes by the permission. `NeedsPerson` has what is missing, and `Went` says that its pull request is open already, so nothing is asked any more.
- **A changed test file in a language in which tada cannot tell tests apart always needs an approval** ([ADR-0045](../../docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)): `unreadTests` reads it from the requirements, and for `bugfix` from the result of the gate. What a reviewer says about this warning changes nothing, and does not make a draft of the change. One that is unfinished for another reason can still be a draft.
- **The change of a [review round](../pipeline/README.md#a-review-of-a-change-that-waits) always needs an approval:** `NeedsPerson` says so. `decide` takes the lock of `run_controls` first and ends a round that works on the change, so a change has either a decision or a successor.
- **Without an approval, the ground is asked again right before the pull request opens.** If it is gone, `takeBack` removes the branch and the promotion, and the change waits for a person. An open pull request stays.
- **An approval can accept a gate that failed** ([ADR-0046](../../docs/adr/0046-what-a-person-can-approve.md)), if its row says `for_person`. `Load` puts it in `Open` and not in `Problems`. The approval has to name exactly these gates, with a reason, and `obstacles` compares them again at the promotion. The pull request has the names and the reason, which `harmless` makes plain text, and never the text of a gate.
- **The tree is compared at the last moment:** that of the run's branch on Forgejo before the push, and that of the branch on GitHub before the pull request opens. The commit is always the same: the approved tree on `runs.base_commit`, where the run began.
- **Each change stands alone** ([picture](../../docs/architecture/promotion.md#each-change-stands-alone)). A problem with one does not stop the others. `fits` tries the change on the `main` of now, and withdraws it if both changed the same place. An open pull request is left open when `main` moves.
- **The row is made anew in each round** from `main` and the branches as they are, and nothing in it is remembered but the answers of the gates. The same input gives the same commits, so nothing is pushed or tested twice. [internal/pipeline](../pipeline/row.go) runs the gates; the two meet in the tables `row_places` and `row_checks`.
- **An update never forces and never loses a commit.** The merge commit has the old head of the branch as its first parent. With the app, GitHub makes it, so that it is signed: tada sends the files with `refs/tada/update/<run>`, which is no branch and goes away again, and then moves the branch forward. If somebody pushed meanwhile, both ways fail, and the next round tests their commit.
- **The commit says `Update of tada run <id> for <item>: merge main`.** Its tree is git's own merge of its two parents, so it has nothing of its own.
- **At most ten pull requests of a repository are open.** [internal/runcontrol](../runcontrol/runcontrol.go) counts them, together with the runs and changes that can still become one, before it lets a run begin. The keeper looks again before it opens one.
- **A keeper works for one product host,** and only on the repositories with its name. `integrations` runs one for each.
- **There is no workflow.** The state is in Postgres and on the two hosts, and every step can be repeated. A service that stops goes on with the next round. A lock in Postgres lets one process work on a repository, and a unique index allows one active promotion for each run.
- **Nothing of a change reaches the product before its ground,** not even a branch.
- **Nothing here can merge, approve or switch on auto-merge.** `TestNothingMerges` reads all code of tada, and `TestMain` of `make promotion-test` fails if a call changed anything at the product but tada's own branches and pull requests.
- **An approver can take an approval back** until the change is merged, with `tada reject`. tada then closes its pull request.
- **A pause of the repository or of everything holds promotions back:** no new one begins, and one that is under way opens no pull request until somebody [resumes it](../../docs/runbooks/stop-runs.md). A person can still approve or reject. The copy of `main` stays in step, open pull requests are followed, and withdrawn ones are closed.
- **What the page does not show, the approver confirms** ([ADR-0046](../../docs/adr/0046-what-a-person-can-approve.md)): a new or changed file that is not text, and the longest differences when all together have more than 1 MB. The number of these files is part of the approval, and the server refuses another one. `tada file` saves their content, or the difference if only that is too long.
- **A byte that is not text hides nothing.** git shows nothing of a script with one zero byte; tada decides itself what people can read, and shows it.
- **There is no limit here that refuses a change.** The limits are in [internal/changelimits](../changelimits/changelimits.go), for the commit and the gate, and `TestDescribe` proves that what passes them can be approved.
- **`main` on Forgejo is never pushed by force.** If it has something that the product has not, nothing new opens, open pull requests are still followed, and a person [decides](../../docs/runbooks/changes-side-by-side.md#the-product-was-rewritten).
- **A repository from before migration 00044 goes over** when no change waits in `staging/main` any more: `sideBySide` sets `repositories.side_by_side_at`, and no run begins before.
- **After the merge, tada only watches.** In the round of the keeper, once an hour, it reads the new commits on the product's `main` and the pull requests merged since the last look. Only fixed patterns count: `This reverts commit <sha>`, `Reverts #<n>` and `Caused-by: #<n>`. It keeps their hashes and numbers and the login of the author, and no text, so nothing of a signal can reach an agent; and `integrations` cannot start a run. GitHub never calls tada.
- **An edit by a person is found in the result, not in the branch.** `edits.go` merges the approved change alone into the `main` from before the merge, and compares that with what the merge gave. So "Update branch", a squash and a rebase are no edits, and a commit of a person or a conflict that somebody solved is one. It runs with the look at the product, once an hour, so a problem there never holds back a merge. What it cannot compare stays unknown and is tried again.
- **Only a certain link counts** in the revert rate: a revert of a commit of the merge, or of its pull request, and `Caused-by` or `Reverts` from an author who may write. Uncertain ones are shown with `tada outcomes`. A revert of a revert cancels the first one. The links are worked out again from all signals in each look, so a late merge record or a later revert is taken into account.
- **A person's pull request names an item** with the line `Item: MR-12`, or `Completes: MR-12`, which also makes it done. tada keeps the numbers and the login of the author, and no other text. [promotion.md](../../docs/architecture/promotion.md#work-of-people-without-tada) has the rules, and [internal/backlog](../backlog/README.md) enforces them.
- **The branch, the commit and the pull request of tada have the number of the item.** `promotions` keeps the name of the branch, so a promotion from before this rule goes on with its old one.
- **The closing note of the agent goes on with the approval or the merge** ([rules](../backlog/README.md#what-agents-may-write)). An approver sees the text in the evidence. The pull request, or the comment about a follow-up, shows it as its last part, in full or not at all, cleaned and scanned like the other texts of agents. `run_notes.shown` has what stood there, and `merged` passes exactly that on, for every run whose change is in the pull request. If tada finds a pull request that somebody else opened from its branch, only a text that has the note counts. A trigger hides the notes when `outcome_metrics` says that the change was reverted.
- **The agent's explanation is shown to the person, with the note that nobody has checked it.** It is not in the pull request, where its text could mention people or close issues.

- **`held` stands before everything that puts something on a product:** a new promotion, the push, the pull request, a follow-up and an update. It asks for a pause and for [the hard minimum](../../docs/admin/unattended.md#where-tada-delivers-nothing-at-all). A look that failed, is older than 30 minutes or never asked counts as not met. The change then waits, and no step of it is lost.
- **A look at the conditions ends no round.** If it fails, nothing new goes to the product until one has seen everything, and after 30 minutes [the permission](../../docs/admin/unattended.md) does not count any more.

## Follow-up

What people and CI say about an open pull request becomes work ([picture](../../docs/architecture/pipeline.md#when-somebody-comments-on-the-pull-request)). [internal/pipeline](../pipeline/README.md#a-follow-up-on-a-pull-request) starts the run, and the two meet in the tables `pull_watch`, `pull_followups` and `pull_feedback`.

- **`listen` runs for each open pull request in each round.** It reads the comments only when the pull request has changed, and the checks of a new commit once a minute until they have all ended.
- **Nothing of a stranger is stored but the number of the comment.** Postgres refuses a text in a row that does not count.
- **`PullRef` is where Forgejo has the newest commit.** It is a hidden reference and no branch, because the rule for all branches lets nobody delete one. The run compares the commit.
- **`renew` adds the change:** the tree of the run, on `pull_followups.head_commit`. If the pull request has another end by then, `tooLate` withdraws the change.
- **`tell` writes one comment for each run.** It begins with a hidden mark, and tada looks for the mark first, so a repeated round writes nothing twice.
- **The token that reads checks is another one** than that for promotions ([App.Reader](../producthost/github/app.go)). Without the rights for it, tada answers comments only, and `integrations check` says so.
- **`TestNothingMerges` allows one line with the address of the reviews,** and only with GET. With POST, that address approves.

## What a change had to show

`judge` in [required.go](required.go) decides which gates count. `deliver` in [internal/pipeline](../pipeline/README.md) writes the record into `runs.requirements`, only for the pipeline `work`.

| Run | What it needs |
| --- | --- |
| Without a record: `bugfix`, and older runs | All of `gates.All`. A review that is missing or blocks refuses the change |
| With one | Each gate that applied, the minimum of its type, and a review that passed |

- **The minimum goes by the check and not by the name of the gate,** and by `runs.work_type`, which a person confirmed. An unknown type counts as a bug fix.
- **A record that this code cannot read is an error,** and never a reason to ask for less.
- **`Reviews` and `Reviewed`** count how many reviews the tier of the change asks for and how many there are. More can only be asked for: with `Reviews` 0 or 1, a review must still have passed.
- **`judge` does not get the tier** ([tier.go](tier.go)), so no tier can loosen it. The page and the pull request show the tier. One of another tree is a problem and is not shown; a run without one is from before 21.13 [Risk tiers].
- **`reviewer:blocked`, `reviewer:missing` and `reviewer:second`** stand in `Open` with the gates that failed, so the same exact list covers them. They differ, so a yes to one is no yes to another.
- **This package never reads a finding or a plan** (threat T20). [review.ChangeAPI](../review/show.go) adds the words for the person, in the service `api` only. `TestNoWayToGitHub` guards it.

## Texts of agents on the pull request

[notes.go](notes.go) is the only way for them, and `orchestrator-worker` writes what it has into `runs.notes`.

- **Each text is one line of code in a list,** at most 400 characters, and at most ten of a kind. It has no link, mention, number of an issue, HTML or hidden character, also not in the message of a squash.
- **A text with a secret is left out,** and the pull request says so. The scan reads it as the agent wrote it and as it will be shown.
- **`pullRequest` cleans again** what is stored, and shows only notes about exactly the tree of the change.

## Drafts

[draft.go](draft.go) decides which change that is not finished may become one. `orchestrator-worker` asks when the run ends, and `Load` asks everything again before something goes to GitHub.

- **Safe to show** means that `changed_files`, `secrets` and `dependencies` ran and passed, for this tree. A warning is not enough.
- **Never as a normal pull request:** if GitHub has no drafts in the repository, the change goes to a person.
- **A draft stays out of the row** until a person marks it as ready. Then its gates must pass.

## Criteria without a test

The evidence has each acceptance criterion of the item with its tests and their results, from the gate [`criteria`](../gates/README.md#the-test-of-each-acceptance-criterion), and the opinion of a reviewer, if one judged this tree.

| Mode | A criterion that no test shows |
| --- | --- |
| `manual` | The approver confirms it. The number of these criteria is part of the approval, and the server refuses another one |
| `auto`, `plan` | Nobody has to confirm it. It is only listed |

- **`Change.mode` is the one place that gives the mode.** It is the mode of the run, or `manual` if a person has to approve the change for another reason, such as a missing permission. A run without a mode, or with an unknown one, counts as `manual`.
- **The pull request lists the numbers** of the criteria with and without a test, and who accepted that. It has no text of a criterion, because the backlog may not be for everybody who can read the product. A line of its own has the numbers of those that the reviewer doubts.
- **A change from before this gate** has no criteria in its evidence. The page says so, and nothing needs a confirmation.

## Limits

- **A change that is left out of the row waits for a person.** Only `tada status` says why; the pull request does not. The exception is [a conflict with `main`](../../docs/architecture/promotion.md#a-comment-on-the-pull-request).
- **A conflict is repaired only on an open pull request.** A change that does not fit before that goes to a person.
- **A failed check that somebody repeats** within the five minutes, and that passes then, still starts a run.
- **`code_edited` is about the last change of tada.** A commit of a person that a follow-up built on does not count as an edit.
- **A person of GitHub is not matched to one of tada.** The run after a comment belongs to who started the first one, and its input names the login at GitHub.
- **More than 1000 comments of one kind** on a pull request are not read.
- **A person's push to the pull request is tested, and the approval in tada does not notice it.** The rules on GitHub have to dismiss the approval there.
- **GitHub's CI does not run in advance.** It is what a person still waits for after each merge.
- A partial revert by hand has no fixed text; a person marks it with `Caused-by`. A bad change that is quietly repaired stays invisible.
- `main` is read only from the first promotion of a repository on. If its history is rewritten, it is read again from there.
- The stand-in lets only its admin read the rights of other people, so the tests of outcomes and items read it as the admin; GitHub lets the app do it. In the local stack, a line about an item therefore gives an error in each round.
- Nothing here has run against GitHub itself yet. The signed commits and the tokens of the app are tested only with made-up answers.

## Tests

```bash
go test ./internal/promotion            # texts, patterns, decisions
go test ./internal/producthost/...      # tokens and answers of each host, and what it may change
make promotion-test                     # some minutes: two real Forgejos, Postgres and MinIO
make promotion-test RUN=TestStops       # one test
make promotion-test RUN=TestSideBySide  # several pull requests, merged one after the other
make promotion-test RUN=TestRow         # the prepared row; the answers of the gates are made up
make promotion-test RUN='TestWithoutApproval|TestNeedsPerson|TestPermissionEnds|TestGroundOfAPromotion'  # without an approval
make promotion-test RUN='TestDraftOnGitHub|TestNeverADraft|TestNoDraftsThere'  # drafts
make promotion-test RUN='^TestAnswer|TestChecksThatFail|^TestConflict'  # comments, failed checks and conflicts
make promotion-test RUN=TestItems       # pull requests of people that complete items
make promotion-test RUN=TestOutcomes    # merges in three ways, reverts and blames
make github-contract-test               # by hand: a test repository at GitHub, with the app
```
