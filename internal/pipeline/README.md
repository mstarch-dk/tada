# internal/pipeline

The pipelines of tada (Think, Architect, Develop, Assure): `work` for every type of work, the older `bugfix` only for bug fixes, and `planner` and `rework` for plans. A pipeline that changes code leads one work item to a change that waits for a decision, or to a person. The picture is in [pipeline.md](../../docs/architecture/pipeline.md).

```bash
go run ./cmd/tada run --pipeline bugfix acme/go-stockroom issue.md
```

The order comes from the definition [bugfix.yaml](../../definitions/pipelines/bugfix.yaml), and no model decides about it. The workflow `Pipeline` in [pipeline.go](pipeline.go) runs it with [internal/interpreter](../interpreter/README.md), and each step of an agent is a workflow of its own, `AgentStep` or, for a reviewer, `ReviewStep` ([ADR-0032](../../docs/adr/0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md)). The steps `implement` and `gates` have their names from the definition; the others belong to tada:

| Step | What happens |
| --- | --- |
| (waiting) | The run is only a row in the database. The worker lets it begin when nothing is paused and the limits allow it ([runcontrol](../runcontrol/runcontrol.go)) |
| `Definition` | Takes the newest signed version of the definitions for the whole run, and returns its number and the pipeline, or says why the run cannot begin ([definitions.go](definitions.go)). Every later step reads the version with this number |
| `Start` | Asks whether sandboxes may start, fixes the commit of `main` on which the run works, a copy of the product's, finds the snapshot, and makes the branch `run/<run id>` |
| `baseline` | The gates look at `main` without the change |
| `implement` | An agent works in a sandbox ([agentrun](../agentrun/README.md)), with the prompt, inputs and budget of its definition. Its result is a patch, and the artifacts `diff` and [`plan`](#the-plan-of-the-agent). It can also end the run without a change |
| `ask` | Only in a run that [may wait](#a-run-that-waits-for-a-person). `Wait` puts it aside, and `Resume` (the step `resume`) brings it back |
| `commit` | tada applies the patch in its own clone and pushes it to the branch of the run |
| `gates` | Judges the commit with the gates and stages of the definition, and writes the artifact `gate-results`. Failed: the agent tries again with the results, as often as `max_rounds` says: 3 tries in all. If their tests only reached the time limit (`Verdict.TimedOut`), the workflow [repeats them](#gates-without-a-verdict). After the last one, a change also goes on if a person can approve in spite of all gates that failed, or if it can become a [draft](#drafts-and-notes) |
| `review` | Only in the pipeline `work`. [A reviewer](#the-reviewer) looks at the change that passed the gates |
| `deliver` | The step `human_approval`. The change is the end of the run's branch, with the tree that passed. It stands alone: other changes and a newer `main` do not matter here. Stores what the [person who decides](../promotion/README.md) will see: the difference, the last words of the agent, and each acceptance criterion with its tests and the opinion of a reviewer, if there is one |
| `End` | After `promote`, or when a person has to take over. Ends the run and its credentials, and pauses the repository after several failures. An item that was too hard is none: its tries were used up, the gates refused the change, or it reached a limit. The work item stays `in_progress` until the merge, or goes to `needs_person`. If the agent ended the run without a change, its plan decides about the state |

## The pipeline work

`tada start --type <type>` runs [work.yaml](../../definitions/pipelines/work.yaml) for a bug fix, a small feature, added tests or a refactoring. It is the default of `tada start` and `tada run`; `--pipeline bugfix`, or `bug`, takes the other one. In a request to the API, in the settings of a run and in `auto-start`, no name still means `bugfix`, so recorded runs and repositories stay as they were. `auto-start … on pipeline=work` chooses it for released items.

- **The person who starts it confirms the type of work.** It is stored in `runs.work_type`, and the [gates](../gates/README.md#which-gates-apply) of the run go by it. Without `--type`, the type from the release of the item counts. If there is none, the run does not start.
- **The implementer and the reviewer need models of two families,** or the run does not start. Each role can also have its own executor and its own script: `--executor reviewer=fake:review-passes`, `--script reviewer=review-agent-pass`.
- **It refuses a real model** in a repository until an administrator [allows it](../../docs/admin/repositories.md#a-real-model-in-the-general-pipeline), which is in `repositories.real_model_in_work`. Without it, the modes `live` and `record` do not start (`Settings.realModel`), by hand or by itself. Only the start asks: a run that exists goes on.
- **`deliver` stores what the change had to show** in `runs.requirements`: the gates that applied, the others with the reason, and that a reviewer had to look. [internal/promotion](../promotion/README.md#what-a-change-had-to-show) goes by it.

## Gates without a verdict

Tests that reach their time limit say nothing for or against the change. `Verdict.TimedOut` names such gates if nothing else failed ([internal/gates](../gates/README.md)).

- **The workflow runs the gates once more** on the same commit, before an agent works. That is another attempt of the step `gates` with its own report, and no try. `Progress.Repeated` allows it once in a run.
- **After that, the next agent may leave its change as it is,** as after a finding that it finds wrong. The try ends as `unchanged`, and the gates judge the same change again. It counts as a try, so one change is judged at most four times.
- **The report of a repeat says why,** under what was not checked: `StepInput.TimedOut`.
- **The workflows `BugFix` and `RowGates` repeat nothing** like this.

## The reviewer

The step `review` is an agent that judges the change and makes none ([review.go](review.go), [internal/review](../review/README.md)). It gets a token for its model, and none for git.

| What it leaves | What the run does | `runs.review` |
| --- | --- | --- |
| No finding that blocks | Goes on to `deliver` | `passed` |
| A finding that blocks | It is a failed try, like a gate that fails. The next agent gets the input `review-findings` | – |
| The same, after the last try | Goes on to `deliver`. The finding stands | `blocked` |
| Nothing that tada can use: any outcome other than `finished` | The reviewer works once more in a new sandbox. Then the run goes on to `deliver`, and the implementer does not work again | `none` |

- **Only `passed` speaks for the change.** With `blocked` and `none`, [internal/promotion](../promotion/README.md) needs an approval that names this, with a reason.
- **The tier of a change can ask for another review** ([rules](../gates/README.md#the-tier-of-a-change)). The same reviewer then works again in a new sandbox, after the first one passed and without its findings. `Review.Another` has the result. A finding that blocks counts like one of the first. If it cannot be used, `runs.review` stays `passed` and `Requirements` says that one of two is there: that is not finished either.
- **`deliver` puts both reviews together:** all findings, and the answer that doubts where they differ.
- **An agent can find the reviewer wrong.** It leaves its change as it is and says why in its plan. This try ends as `unchanged`: nothing is committed, and the gates and the reviewer look at the same change again, with the new plan.
- **Old findings are marked.** If the gates sent back a newer change, the next agent still gets the last findings, with a line that they are about the work before.
- **The run keeps which tree the reviewer saw.** When `main` moves, neither the gates nor the reviewer look again, because the change stays as it is. If a run waited meanwhile and goes on from a newer `main`, its earlier review no longer counts.
- **The workflow knows only how many findings block.** The findings are in the artifact.
- **The definition** may have one reviewer, directly after a step with gates, and no agent that changes code after it.

## Drafts and notes

- **After the last try, `deliver` also gets a change that is not good enough,** if the checks in `gates.Shown` passed for its tree. It asks [promotion.Draft](../promotion/draft.go) whether the change can be a draft. If not, nothing is delivered, and the run fails as before.
- **`Progress.Shown` in [pipeline.go](pipeline.go) is the tree that may be shown.** A new commit or a refused one takes it away. If the limit cuts off a later try, the change of the try before can still become a draft.
- **What a person would have to accept is unfinished without one.** In `auto` and `plan`, a warning of a gate that the reviewer did not accept, a finding that blocks, or no usable review makes a draft. In `manual`, a person decides about all of them.
- **[notes.go](notes.go) collects the texts of agents for the pull request** from the plan, the findings and the gates. `promotion.NewNotes` cleans and limits them, and gitleaks scans each one in a sandbox. They go into `runs.notes`.
- **No other try begins once the run has an unusual cost.** The first one always does.

## The guides of an agent

If the definition of an agent names guides, tada writes them to `/workspace/guides` before the agent starts, and the task lists them ([guides.go](guides.go)). They are texts of tada, so they are not marked as data. They are outside of the repository, so they are never part of a change. Nothing looks at whether the agent read one.

## The plan of the agent

An agent with the output `plan` writes `/workspace/plan.json` ([plan.go](plan.go), [schema](../artifact/schemas/plan.v2.schema.json)): the types of its work, how each criterion is shown, its assumptions, each existing test that it changed with the criterion that asks for it, and what it did not do. The next try gets it and writes it again.

- **It is a claim and takes no check away.** Whoever reads it may only add checks because of it, with the one exception of [ADR-0039](../../docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md): the gates `test_integrity` and `existing_tests` let a test differ that the plan names with a criterion of the item ([rules](../gates/README.md#tests-that-exist)). The gate step reads the plan for that and for the [gates that apply](../gates/README.md#which-gates-apply), and takes the type and the criteria of the item from the backlog. Of the plan itself, tada checks the form only. Whether a criterion has a test that passed is a question for the gate [`criteria`](../gates/README.md#the-test-of-each-acceptance-criterion).
- **A step always writes the artifact.** If the file is missing or wrong, tada writes an empty plan with the field `problem`, and the change goes on to all gates. So nobody reads the plan of an earlier try by mistake.
- **tada sets the times.** It looks at the file while the agent works, at most every 10 seconds, and at the end. `plan_versions` has each version that it saw, at most 100 and always the last one. What the agent writes and takes back in between is not seen. `plan_assumptions` says when each assumption was first there.
- **Secrets and characters that nobody sees are removed** before anything is stored.

The field `end` says how the work ended. Without a change, nothing is committed or judged, the run is `stopped`, and `runs.end_kind` says which end it was (`not_needed` for `nothing_to_do`):

| `end` | The item | Only if |
| --- | --- | --- |
| `change` | Goes on to the gates | There is a change |
| `question` | `needs_info`, with the questions on it | – |
| `split` | `needs_person`, and the reason names the drafts | Each one is a draft that an agent proposed for this item |
| `nothing_to_do` | `declined`, with the reason | No try of the run has made a change |

If the condition does not hold, the run fails and a person gets the item. Such an end is no failure of the repository, so it does not count for the pause. A change that an agent leaves next to its question is kept like that of a run that failed.

## A follow-up on a pull request

The last step of both pipelines, `pr_followup`, belongs to other runs ([followup.go](followup.go), [picture](../../docs/architecture/pipeline.md#when-somebody-comments-on-the-pull-request)). `startFollowups` makes one when `pull_feedback` has something that nobody has answered and five minutes were quiet. `part` gives each run its half of the pipeline.

- **`Plan.Head` is the end of the pull request,** where the agent begins. `Plan.Base` is the newest commit of `main` in there, so the gates judge the whole pull request.
- **The input `pr-feedback`** has the texts between marks. The agent also gets the plan of the change before, because its own must be about the whole pull request.
- **Its run ends without a change** by `nothing_to_do` or `question`. The item then stays as it is, and `runs.notes` has the answer for the comment. It cannot split the item, ask by a tool, or become a draft.
- **It takes a place, costs money and counts like every run.** It gets the settings of the run before, and starts only if the person who started that one still may, and if a real model still may work there.
- **Nobody can start another run on an item** while its pull request is open.

## A review of a change that waits

A person, or an assistant where that is allowed, asks the reviewer about a change that waits for a decision ([round.go](round.go), [picture](../../docs/architecture/pipeline.md#when-somebody-asks-for-a-review)). Such a round is a new run on the same item, with a row in `review_rounds`.

- **`roundOf` decides whether one can begin,** for `PreviewReview` and again under the locks for `AskForReview`: in the order `run_controls`, backlog, run, so no decision and no other round comes in between.
- **`Plan.Change` is the change of the run before,** and `Plan.Base` its base. The step `take_up` puts it on the branch of the round and hands over the difference, the words of the agent, its plan and its closing note. `Progress.Skip` then lets the agent do nothing, as after a takeover. Older histories have no `Plan.Change`, so they still replay.
- **The agents keep their models, and the reviewer gets the one that is set now.** Its review is always due, whatever the policy says.
- **The change before is replaced in the transaction that ends the round with a change** (`endRound` in [internal/runcontrol](../runcontrol/runcontrol.go)). If the round ends in another way, nothing happens to it, and the item stays `in_progress`.
- **A decision about the change before stops the round** (`StopRound`), in the transaction of the decision.
- **Who may ask** is in [internal/backlog](../backlog/askers.go). [internal/promotion](../promotion/README.md) makes the result wait for a person.

## A run that waits for a person

`runs.mode` says where a run waits ([wait.go](wait.go)): `auto`, `plan` or `manual`, as in [ADR-0040](../../docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md). It is only a column that the activity `Wait` reads at each point, so whoever changes it changes what the run does from then on. The step `ask` of the definition, an `await_input`, is the place. `StartRun`, the release and `backlog.ChangeMode` set it; a run that changes no code has none. The gates never read it, and `TestSameGatesInEachMode` compares them.

1. **The first agent only plans.** What it changes in the code is thrown away, and its plan or its questions are kept.
2. **`Wait` lets go of everything in one transaction:** the run is `waiting`, without a place, a deadline or a sign of life, its item is in `needs_info` with the questions, and its release stays. Its tokens end because it is not active, and it gives up its Forgejo user. The rule of its branch goes too, so only tada can push there. The sandbox is already removed.
3. **The workflow sleeps without a timer,** until the signal `wake`. It survives an update of the worker, and costs nothing. The signal says nothing: `Resume` looks in the database whether there is an answer, so a stray one has no effect.
4. **`AnswerRun` stores the answer and puts the run back in line.** It must name the version of the item that the person read. The assistant of a person may answer a question, but give no yes to a plan. The run then waits for a place like every other one, and `Begin` sends the signal. If that is lost, the next look sends it again.
5. **`Resume` looks whether `main` moved.** Then it fixes the new commit, brings the branch forward, by a merge if there is work on it, and has the baseline made again. A conflict goes to a person.
6. **A new agent works,** in a new sandbox with new credentials. The input `answers` has the questions, the answers, the names of the files that differ, and the order to check the plan again.

The time and the money of a run are limits on its work. The time starts anew after a wait, and the money that it has spent counts on. An agent in a run that waits has no tool `ask`, which would end the run.

| `mode` | After the plan | A question before the work | A question during the work |
| --- | --- | --- | --- |
| `auto` | Goes on in the same session | Ends the run | Ends the run |
| `plan` | Waits | Waits | Ends the run, unless `main` moved since the plan |
| `manual` | Waits | Waits | Waits |

### A pause

A person can pause a run at any step ([pause.go](pause.go), [runcontrol/hold.go](../runcontrol/hold.go)). Once it is in effect, it is a wait of the kind `pause`, and all of the above holds, except that its item stays `in_progress`.

1. **`PauseRun` stores a row in `run_holds`.** That is what a person wants, and nothing has happened yet. A run that has no place gets none while the row is there.
2. **`Implement` looks for the row every 2 seconds,** and interrupts its agent with the mark `for_pause`. An interrupt of a person takes the mark away again, and ends the run. `AgentStep` commits the patch of a paused agent, and the workflow then calls `Pause`. What an agent changed that had only to plan is thrown away, as always.
3. **Gates and a reviewer finish.** `StartQueued` sends the signal `pause`, and the workflow looks for it before each step. As with `wake`, the signal says nothing and the database decides. Older histories have no such signal, so they still replay.
4. **`Pause` turns the row into the wait,** and `ResumeRun` ends that. `Resume` leaves the base, the head and the snapshot as they are.
5. **`StepInput.Unfinished` says that the head has work which no agent has finished.** The next agent is told so. If it finds nothing missing, it leaves the repository as it is: `takePlan` then writes the artifact `diff` from what is there, and the gates get it. A patch that git refuses is lost, and the next agent begins again.

A pause does not count as a try. The next agent has the limits of a new step, and the money and the tries of the run count on.

### A takeover

A person takes a run over, changes the code in their own clone and hands it back ([takeover.go](takeover.go), [runcontrol/takeover.go](../runcontrol/takeover.go), [cmd/tada/takeover.go](../../cmd/tada/takeover.go)). It is a wait of the kind `takeover`, and its item belongs to the person meanwhile.

1. **A run that works stops as for a pause,** with `run_holds.takeover`. A run that waits for something else gets another kind in place, so its plan or question never counts as answered. A run whose workflow sleeps before it has a place waits again.
2. **`Resume` prepares the change** while the run still waits, because only the workflow knows the base and the head. `StartQueued` wakes the workflow for that. The change is in `takeovers`, compressed.
3. **`HandBackRun` stores the patch of the person** in the same row. `Resume` compares it with the tree that they have and writes the artifact `diff`, and `Commit` puts it on the branch with `StepInput.Handed`. The commit has no name of the person: the audit log has it.
4. **The handler answers `Restart`,** so the round begins again and is not counted. `Progress.Skip` lets the agent of that round do nothing, so the gates come first.
5. **What tada cannot take goes back with `GiveAgain`,** and so does a change that is still not good enough after the last try, or that a gate refuses for good (`Progress.Lent`). A person who then resumes without a change gets one more try of an agent.

## The planner

`tada plan` starts a run with the pipeline [planner.yaml](../../definitions/pipelines/planner.yaml), which stands in the settings of the run. It has the steps `Definition`, `Start`, `plan` and `End`: no baseline, commit, gates or delivery, because no change is taken from its agent. For the same reason its login for git, and that of a reworker, can only read (`IssueReadOnly`). The agent stores its result with the tool `backlog/plan` ([rules](../backlog/README.md#what-agents-may-write)), and the activity `Drafted` looks for it in the database. Without a plan the run has failed, whatever the agent says. If the agent fails after it stored one, the run has failed too, but the plan stays and the reason names it. `supportedPlanner` refuses a definition that gives it more. After either end the item is `needs_person`.

`tada rework` starts a run with the pipeline [rework.yaml](../../definitions/pipelines/rework.yaml), which has the same steps. Its item is the specification, also when a person names the epic. The request of the person is stored with the round when the run begins. The agent gets it as the artifact `request`, and the plan with its faults and the earlier rounds as `drafts`. A run that changed nothing has failed.

## What to know

- **Only an operator starts a run, or releases an item,** which the worker then starts by itself ([released.go](released.go)) with the settings from `auto-start` ([runbook](../../docs/runbooks/stop-runs.md#let-tada-start-released-items)). `runcontrol.Next` chooses under a lock, makes the run and admits it in one transaction, so an item starts once.
- **The model of each role is chosen when the run is created** ([models.go](models.go), [ADR-0043](../../docs/adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)), from the operator, the settings of `tada models` or the definition, and stored in the run. Family, data level and price are checked before the run exists, and `Start` checks them again with the version of the definitions that the run follows.
- **The right to pull packages** is looked up when a run begins, from the roles that its person has then. It is stored in the run, and sandboxes and gates follow it.
- **The agent gets** the text of the item, its criteria, its parent, the results of what blocked it, a list of the other items that it is linked to, the answers to its requests and questions, and what became of earlier runs, as they are at that moment ([what agents may read](../backlog/README.md#what-agents-may-read)). This is stored in the run, so a later edit has no effect. An agent with the [tools](../backlogtools/README.md) can look up other released and finished items, propose drafts and leave a closing note. `Deliver` puts the note of the agent that made the change into the evidence.
- **The text is data.** The [prompt](../../definitions/prompts/implementer.yaml) says so, and [prompt.go](prompt.go) puts the text between two marks with a hash that the text cannot know, and removes characters that nobody sees. The person gets a list of those that were removed, before the run starts. This does not stop an injection; the limits of the sandbox do.
- **A step reads only its declared inputs,** as typed artifacts that are fixed when it begins ([handover.go](handover.go), [ADR-0033](../../docs/adr/0033-a-step-gets-its-inputs-when-it-begins.md)). What an agent writes is marked as untrusted, and so are the results of the gates about it.
- **Temporal keeps references, not contents.** Patches, results and prompts are in object storage, and no credential is ever the input or result of an activity.
- **Every activity can be repeated.** The id of a step follows from the run, the name and the attempt, so a repeated call finds the same step, sandbox, commit and delivery. `make kill-test` kills the worker during and after each of them; [run it by hand](../../dev/bugfix/README.md#kill-test) after a change of this.
- **The stop is checked in each activity,** every 5 seconds. After a [stop](../../docs/runbooks/stop-runs.md) no step begins, and one that works is cancelled.
- **Limits come from the table `run_controls`,** and a run keeps those that it was started with ([ADR-0026](../../docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md)). The budgets of the pipeline and the agent can lower them, and never raise them. At a limit the patch of the agent is kept, and a person gets the work item with the reason.
- **Git data comes only from tada's own clone** ([gitclone](../gitclone/gitclone.go)): without hooks, submodules and LFS. The branch of a run is written by tada and never by the agent.
- **A protected file** is refused by Forgejo when tada pushes. The agent is told which file it was, as `gate-results` of the commit, and it counts as a try.
- **A run has one trace.** Its id is the id of the run without hyphens ([tracing](../tracing/tracing.go)).
- **A worker without sandboxes** (no `SANDBOX_NAMESPACE`) ends a run at once with a message for a person. So does a sandbox server that must [pass its proof](../dockerproxy/README.md#the-proof-of-the-server) first, also in the middle of a run.
- **In a cluster** the snapshot comes from a registry ([environment](../environment/README.md#where-snapshots-are)). A pod that disappears leads to a new agent in a new pod, at most `maxLost` times in a run.

## The gates for the prepared row

After a run has ended, its change is tested once more together with the changes that will be merged before it ([picture](../../docs/architecture/promotion.md#the-prepared-row)). `WatchRows` in [row.go](row.go) is a loop in the worker: it takes the first state of a row that nobody has tested, writes a row in `row_checks`, and starts the workflow `RowGates`.

- **The gates are those of the change's pipeline in its version of today,** and which of them apply follows from the type, the criteria and the plan, as in the run. What the approver accepted counts here too. No reviewer works.
- **The run stays as it ended.** It gets the steps `row-baseline` and `row-gates`, which the page of the run shows. No agent works, so this costs time and sandboxes and no model.
- **One state at a time in the whole installation.** A unique index sees to it, also with two workers.
- **The work ends as soon as the row does not need the answer any more,** or when the repository or everything is paused.
- **A refusal counts after the second one.** If the gates could not work, the state is tried again after an hour.

## What a stop or a pause means after `deliver`

The [promotion](../promotion/README.md) follows these rules, and so must everything else that acts on a run that has ended:

- **A pause of the repository or of everything lets nothing new begin.** No new pull request opens on GitHub while one of them holds. The promotion asks `GetPause` in [run_controls.sql](../../db/queries/run_controls.sql) before each step that others can see, and goes on after the pause.
- **What is outside already stays.** An open pull request is not closed, and following it goes on: it costs nothing and cannot harm.
- **A run with a change has ended and cannot be stopped.** Whoever does not want its change rejects it at the approval.
- **A stop never approves and never reverts anything.**

## Change the workflow

- **The fixed flow `BugFix` in [workflow.go](workflow.go) is only there for runs that began with it.** Do not change it. `workflow_test.go` runs each scenario on both workflows, and they must do the same.
- **A definition can only have what `supported` allows,** and the run ends before it begins if there is more. A new output of an agent needs code that takes it out of the sandbox, and a new input needs words in `inputText`.
- **`Plan.Typed` is false in runs from before artifacts and budgets.** Such a run keeps the old way to its end.
- **After a change of the prompt `implementer`,** change the two texts in [testdata](testdata/README.md) too: a test compares them.

Temporal repeats a workflow from its history, so a change of the order can break runs that are under way. `TestReplay` repeats the recorded histories in [testdata](testdata/README.md), also in CI. When it fails, use `workflow.GetVersion` and keep the old histories.

## Tests

```bash
go test ./internal/pipeline                  # the order with fake activities, and the replay
make bugfix-test                           # about 7 minutes: real worker, sandboxes and Forgejo on a throwaway stack
make kill-test                             # by hand, about 15 minutes: kill the worker during and after each step
make bugfix-test RUN=TestMaliciousIssue    # one test
make bugfix-test RUN=TestWaits             # a run waits, the worker dies, and main moves
make backlog-test RUN=TestWaiting          # places, versions, assistants and stops of a run that waits
make backlog-test RUN=TestModels           # which models a run gets, and what is refused
make bugfix-test RUN='TestWork|TestReview'  # each type of work, and what a reviewer can do to a run
make bugfix-test RUN=TestWorkInOtherLanguages  # the same types in C# and TypeScript
make backlog-test RUN=TestPlannerRun       # how a planner starts and ends, in the database; TestReworkRun for a round
```
