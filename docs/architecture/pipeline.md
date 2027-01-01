# Pipeline of tada (Think, Architect, Develop, Assure)

**What happens between a work item and a merged pull request, and where do people decide?** The poster [The way of the work](overview.md#the-way-of-the-work) shows the whole way at a glance, and this file has the details. Built is the way from a work item to a pull request: agent, gates and a limited number of tries ([internal/pipeline](../../internal/pipeline/README.md)), in the order of a [definition](#how-the-workflows-run-a-pipeline), then the approval by a person and the [promotion](promotion.md). After that, a comment or a failed check on the pull request [starts the work again](#when-somebody-comments-on-the-pull-request). Triage is planned. The general pipeline [work](../../definitions/pipelines/work.yaml) also has an independent [reviewer](../../internal/review/README.md) after the gates. It leads all four types of work to a pull request, but refuses a real model until 21.24 [Security review]. [How to read the diagrams](README.md#how-to-read-them).

## Bug fix: intake

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  issue["Work item"]
  triage{"Triage"}
  criteria["Person confirms<br/>criteria"]
  build["Build and deliver"]
  info["needs_info"]
  declined["Declined"]

  issue --> triage
  triage -->|"supported"| criteria
  criteria --> build
  triage -->|"unclear"| info
  info -->|"answer"| triage
  triage -->|"refused"| declined
  info -->|"no answer"| declined

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class criteria person
  class triage,build,info service
  class issue,declined external
  class triage,criteria,info,declined planned
```

`needs_info` holds no sandbox. A refusal sends one of the fixed messages of ADR-0006.

## Bug fix: build and deliver

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart TB
  reproduce["reproducer<br/>writes a failing test"]
  fix["implementer<br/>fixes the bug"]
  gates{"Gates"}
  staging["Change<br/>on its branch"]
  review["reviewer<br/>other model family"]
  approve["Person approves"]
  promote["Promotion<br/>pull request"]
  ci{"GitHub CI"}
  merged["Merged"]
  person["Person takes over"]
  draft["Draft on GitHub<br/>says what is missing"]

  reproduce -->|"test is frozen"| fix
  fix --> gates
  gates -->|"try again"| fix
  gates -->|"tests reached the time limit:<br/>once more"| gates
  gates -->|"passed,<br/>review due"| review
  gates -->|"passed,<br/>none due"| staging
  review -->|"finding that blocks:<br/>try again"| fix
  review -->|"no such finding,<br/>last try, or<br/>no usable review"| staging
  staging --> approve
  approve --> promote
  promote --> ci
  ci -->|"a check failed, a comment,<br/>or a conflict with main:<br/>at most 5 times"| fix
  ci -->|"green"| merged
  gates -->|"give up"| person
  gates -->|"give up, but<br/>safe to show"| draft
  draft --> person

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class approve,person person
  class gates,staging,promote service
  class reproduce,fix,review sandbox
  class ci,merged,draft external
  class reproduce planned
```

Yellow boxes are people, red ones are agents in a sandbox. The ways from the gates and from the reviewer back to `implementer` are open twice together, so an agent has three tries in a run. A pull request can come back at most five times. Only the pipeline `work` has the reviewer; in `bugfix`, and if the review policy asks for no review, a change that passed the gates goes straight to the person who approves.

**The type of work chooses the gates.** The person who releases an item, or starts a run by hand, confirms it. An administrator chooses for each repository whether released items go through `bugfix`, which does only bug fixes, or through `work`, which does all four types ([how](../runbooks/stop-runs.md#let-tada-start-released-items)).

**The review policy says whether the reviewer works** ([ADR-0039](../adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md#when-a-reviewer-looks)). The choice of a person for the item comes first, then the rules of the repository, then its default. The run stores its policy, and the activity `ReviewDue` reads it when the gates have passed, together with the risk tier. From then on it is too late to change it. A change without a due review is marked as that and never as passed. If it alters a test that existed, or if a gate warned, it waits for a person in every mode. [How to choose it](../guide/runs.md#choose-who-reviews-the-change).

**The reviewer never lets a change pass by accident.** A finding that blocks is a failed try, and the next agent gets it. It can also leave its change as it is and say in its plan why the finding is wrong; then the gates and the reviewer look again. If the reviewer leaves nothing that tada can use, it works once more in a new sandbox. After the last try, or without a usable review, the change still goes on to the person, and the run keeps `blocked` or `none` instead of `passed`. A person can [approve such a change](promotion.md#who-decides-and-on-what) only by naming that, with a reason.

**Tests that only reached their time limit gave no verdict** ([ADR-0034](../adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md#how-they-judge)). tada then runs the gates once more on the same change, once in a run and before an agent works again. If they hang again, the next agent looks for the cause in its change. It can also leave the change as it is and say why in its plan, and the gates judge it again. That uses up a try. The approver reads that the gates were repeated, because the change can be the cause of a hang that comes only sometimes. If a test also failed, this does not apply.

**A person takes over** when no tries are left and a gate failed that nobody can accept ([which ones](#gates-of-phase-1)), when the diff contains files of a refused type, or when the approval is rejected. After a comment, a failed check or a conflict with `main`, the new change passes the gates and the reviewer again. In the modes `auto` and `plan`, a change that is not finished but safe to show becomes [a draft](promotion.md#without-an-approval), and the same goes for one with a finding that blocks or without a review. tada's responsibility ends at the merge: release and deployment stay with the product.

| Step | Phase 1 | From phase 2 |
| --- | --- | --- |
| Triage | The maintainer who starts the run picks the type by hand | `requirements-analyst` proposes, fixed rules decide |
| Clarification, acceptance criteria | By hand | In the pipeline |
| Failing test first | By the same agent. A gate checks that a new test fails without the fix | By `reproducer`, and frozen |
| Gates | [Ten](#gates-of-phase-1), including the checks of changed files, new packages, changed tests and the test of each acceptance criterion | The full set |
| Independent reviewer | – | In the pipeline `work`, if the review policy asks for it |
| Approval | Always | May be skipped for low-risk changes of a repository with a good record, with random audits |
| PR follow-up | Yes, for comments, failed checks and conflicts with `main` | The same |

**Runs do not wait for each other.** Each change is made and judged on the product's `main` alone, and has [its own pull request](promotion.md#each-change-stands-alone). At most ten are open in a repository; then no new item begins. After its run, the gates also test each change together with those that will be merged before it, in the [prepared row](promotion.md#the-prepared-row).

**The closing note of the agent** stands beside the change: what it did, what it decided and why, and what it did not check. If there is none, the page says so. The pull request shows it too. The approval passes it on to later agents, and so does the merge of a pull request that showed it in full. A rejection, a closed pull request, a revert or an approver hides it.

**A rejected approval goes to a person.** The change is withdrawn, its reason is stored, and the work item becomes `needs_person`. The agent does not try again by itself, because a person must first say what was wrong with the text or the result. The next run on the item gets [this reason](agent-run.md#from-start-to-end).

## Planner

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  specification["Person starts<br/>tada plan"]
  planner["planner<br/>cuts the work"]
  check{"Check<br/>by code"}
  drafts["Epic with drafts"]
  decide{"Person reads<br/>the plan"}
  reworker["reworker<br/>changes the drafts"]
  ready["Items are ready,<br/>nothing is released"]

  specification -->|"numbered parts"| planner
  planner -->|"whole plan"| check
  check -->|"each version,<br/>faults first"| drafts
  check -->|"faults,<br/>to correct"| planner
  drafts --> decide
  decide -->|"request,<br/>tada rework"| reworker
  reworker -->|"small steps"| check
  decide -->|"approves"| ready

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  class specification,decide person
  class check,drafts,ready service
  class planner,reworker sandbox
```

A pipeline of its own turns a specification into an epic with drafts. It changes no code, so it has no gates, no pull request and no approval. The check looks whether each part of the specification has an item or a reason why not, whether items are small and have criteria, and makes refused work a task for a person. A plan with faults is stored too, with the faults first, and the agent can correct it until its run ends ([rules](../../internal/backlog/README.md#what-agents-may-write)). Nothing is released: each item goes the way of every other one, from the start.

Until a person approves the plan, they can send a second agent to change it, any number of times. Each round is a run of the pipeline `rework`. It can change only the drafts of that one plan, and the approval ends that at once.

## Gates of phase 1

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  main["Tests of main,<br/>recorded once"]
  commit["Commit of<br/>the agent"]
  files{"changed_files"}
  secrets{"secrets"}
  packages{"dependencies<br/>new packages,<br/>some days old"}
  integrity{"test_integrity<br/>tests of main are<br/>not loosened"}
  plan["Plan of the agent<br/>names a test and<br/>a criterion"]
  type["Type that a person<br/>confirmed"]
  whole{"build, lint,<br/>tests"}
  before{"reproduction<br/>old code, new tests"}
  existing{"existing_tests<br/>new code, old tests"}
  shown{"criteria<br/>a test for each<br/>criterion"}
  list["Quarantine list,<br/>kept by a person"]
  approve["Person approves"]
  again["Next try,<br/>three in all"]
  person["Person takes over"]

  commit --> files
  files -->|"passed"| secrets
  files -->|"passed"| packages
  files -->|"passed"| integrity
  plan -->|"may allow one test"| integrity
  plan -->|"leaves out that test"| existing
  type -->|"only a bug fix"| before
  secrets -->|"passed"| whole
  packages -->|"passed"| whole
  integrity -->|"passed, or warned: tests<br/>cannot be told apart"| whole
  integrity -->|"warned: always<br/>a person"| approve
  main -->|"known failures"| whole
  list -->|"unstable tests"| whole
  list -->|"unstable tests"| existing
  whole -->|"passed"| before
  whole -->|"passed"| existing
  whole -->|"passed"| shown
  plan -->|"names the tests"| shown
  shown -->|"passed, or only<br/>warned"| approve
  before -->|"passed"| approve
  existing -->|"passed"| approve
  files -->|"refused"| person
  secrets -->|"failed"| again
  packages -->|"failed"| again
  integrity -->|"failed"| again
  whole -->|"failed"| again
  before -->|"failed"| again
  existing -->|"failed"| again
  again -->|"none left"| person
  again -->|"none left, and only lint,<br/>test_integrity, reproduction or<br/>existing_tests failed"| approve

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class approve,person,list,type person
  class files,packages,integrity,shown,again service
  class main,secrets,whole,before,existing sandbox
  class commit,plan external
```

Each red box is a new sandbox that the agent never saw; tada judges the results outside. The blue checks need none: tada reads the files from git. `dependencies` asks deps.dev, through the package mirror, about each new version, and stops one that is only some days old, unless only it repairs a known vulnerability ([ADR-0044](../adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md)). It also stops a changed file that names packages of a language that tada cannot read, such as `Cargo.toml`, and a .NET project whose packages do not fit its lock file. What tada knows about each language, such as these files, is in its providers, and all of them count in every repository ([ADR-0053](../adr/0053-a-core-that-names-no-language-and-a-provider-for-each-ecosystem.md)). `test_integrity` compares the tests before and after the change: none may be deleted, skipped or loosened, unless the plan names it with an acceptance criterion of the item. Where the provider of the language cannot tell tests apart, a test file that lost or changed something is a warning: it costs no try, and a person has to approve in every mode. A refactoring has no such exception ([ADR-0045](../adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)). `existing_tests` leaves out the same tests, and no others. `criteria` looks whether each test that the plan names for an acceptance criterion exists and passed. A criterion without one stops nothing: the approver must confirm it. A new name of something in the product may also be in its tests, if nothing else in them differs. Every gate stores its result with the tree hash, the evidence and what it did not check.

A gate has two parts ([ADR-0034](../adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md)): a check in tada gives a typed result, and the rule in [definitions/gates](../../definitions/gates) decides from it. A failure of a test on the quarantine list ends as `quarantined`: the change goes on, and the approver sees the test and the reason. A gate whose definition says `on_failure: warn` ends as `warned` when its rule is not met: the change goes on too, and the reviewer and the approver see why.

**After the last try, a person can approve in spite of some gates** ([ADR-0046](../adr/0046-what-a-person-can-approve.md)). `lint`, `test_integrity`, `existing_tests`, `reproduction` and `unchanged_tests` say `on_failure: person`. In the last try the gates go on after such a failure, so that the person knows the rest. If nothing else failed, the change waits for the approval like every other one. The result stays `failed`. `changed_files`, `secrets`, `dependencies`, `build` and `tests` always block, and no definition can change that.

**The type of the work decides which gates apply** ([ADR-0039](../adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). A definition can have a second rule, `when`. tada asks it without the plan of the agent and then with it, and one yes is enough, so a plan can only add a gate. The report says which gates did not apply, and why.

| Gate | Applies to | In the pipeline `bugfix` |
| --- | --- | --- |
| `reproduction` | Bug fix | Yes |
| `changed_lines`: at most 400, without tests, lock files and generated code. **Only warns** | Small feature | No |
| `only_tests`. **Only warns** | Test addition | No |
| `unchanged_tests` | Refactoring | No |
| `criteria`. **Only warns** | An item with acceptance criteria | Yes |
| All others | Every type | Yes |

Which gates there are, and why, is in [ADR-0034](../adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md); how they work is in [internal/gates](../../internal/gates/README.md).

## The risk tier of a change

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  tree["Tree of the change"]
  measure["tada measures it:<br/>files, lines, packages,<br/>altered tests"]
  rules["Rules in the pipeline,<br/>kept by a person"]
  tier{"Highest tier<br/>that matches"}
  high["high"]
  other["docs_test_only,<br/>low, medium"]
  due{"Review due by<br/>the policy?"}
  first["Reviewer"]
  second["Second review,<br/>in a new sandbox"]
  approve["Person decides, sees<br/>tier and rule"]

  tree -->|"after the gates"| measure
  measure --> tier
  rules --> tier
  tier -->|"no rule, or<br/>not measurable"| high
  tier --> high
  tier --> other
  high --> due
  other --> due
  due -->|"yes"| first
  due -->|"no"| approve
  first -->|"passed, and high"| second
  first -->|"passed, others"| approve
  second -->|"passed"| approve

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  class rules,approve person
  class measure,tier,high,other,due service
  class first,second sandbox
  class tree external
```

The tier says how much attention a change needs. The rules are `tiers` in [the pipeline](../../definitions/pipelines/work.yaml), and `bugfix` has the same ones.

- **Nothing that an agent says counts.** The rules read numbers that tada measured, and patterns of names.
- **What cannot be known is high:** no rule matches, a rule ends with an error, or a gate did not measure the change.
- **It belongs to one tree.** Each time the gates judge, tada works it out again.
- **It takes no check away.** It comes after the gates, no gate can read it, the language has no field for it, and the promotion asks for the same gates and reviewer in every tier. All that a tier can do is to ask for a review, if the policy is `high_risk`, and for a second one after the first.
- **The second review adds no stop for a person.** It is the same reviewer without the findings of the first, and only after that one passed. If it finds a fault that blocks, that is a failed try. If it cannot be used, the change is not finished: a draft in `auto` and `plan`, and a decision with a reason in `manual`.
- **The pipeline `bugfix` has no reviewer,** so there the tier only informs.
- The person sees tier and rule on the page of the run, with `tada review` and on the pull request.

## How the workflows run a pipeline

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant P as Pipeline
  participant A as AgentStep
  participant R as ReviewStep
  participant W as Activities
  participant I as integrations

  Note over P: the models of all roles<br/>were fixed and checked<br/>when the run was created
  P->>W: Definition, once for the run
  P->>W: Start, Baseline
  loop loop_until, a round for each try
    P->>A: step agent (references)
    A->>W: Implement, again if the sandbox is lost
    Note over W: reads its inputs, writes the<br/>artifacts diff and plan
    opt there is a new change
      A->>W: Commit
    end
    A-->>P: commit, a refused file,<br/>or an end without a change
    Note over P: after a question, a split or<br/>nothing to do, End follows at once
    P->>W: step gate: Judge, with the gates of the step
    Note over W: reads diff,<br/>writes gate-results
    W-->>P: verdict
    opt the first time in a run that<br/>tests only reached their time limit
      P->>W: Judge again, the same change
    end
    opt only work, and the gates passed.<br/>ReviewDue asks the policy first.<br/>Twice if the tier asks for it and the first one passes
      P->>R: step agent of the reviewer
      R->>W: Review, once more without a usable review
      Note over W: reads diff, gate-results and plan,<br/>writes review-findings
      R-->>P: how many findings block,<br/>or that there is no review
    end
    Note over P: after 5 rounds,<br/>continues as new
  end
  P->>W: step human_approval: Deliver
  P->>W: step promote: End of the run
  Note over I: waits for the approval,<br/>then opens the pull request
```

The order comes from [bugfix.yaml](../../definitions/pipelines/bugfix.yaml). `Pipeline`, `AgentStep` and `ReviewStep` are workflows in Temporal, and activities do all work outside of them. The pipeline, its agents, prompts, gates and guides come from the newest [signed version](promotion.md#how-a-definition-gets-to-tada) of the definitions. The history keeps its number and the steps, so a run keeps both when the worker is updated or a newer version comes; everything else in it is a reference or a short message. Steps hand their work over as typed artifacts, which the workflows never see, and the budgets of the definitions can only lower the limits of a run ([ADR-0032](../adr/0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md)). The steps of `pr_followup` belong to [another run](#when-somebody-comments-on-the-pull-request): no workflow waits for GitHub. Runs from before this change end with the old workflow `BugFix`, which has the same order as fixed code.

**An agent can have guides:** texts of tada with advice for a type of work, as files in the sandbox next to the repository. The task lists them, the agent decides, and no gate depends on them. So far only the agent of `work` has some.

**The agent leaves a plan next to its change:** the types of its work, which test shows each criterion or why none does, its assumptions, the existing tests that it changed, and what it did not do. tada reads it while the agent works and keeps each version with the time. A plan is a claim. It can add gates, and allow a test to change that it names with a criterion. One that is missing or wrong is replaced by an empty one, so it takes no check away. An agent can also end the run without a change, with a question, a proposal to split the item, or the reason why nothing has to be done ([ADR-0039](../adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md), [internal/pipeline](../../internal/pipeline/README.md#the-plan-of-the-agent)).

## When somebody comments on the pull request

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  subgraph github["GitHub: product"]
    says["Comment, failed check,<br/>or conflict with main"]
    pull["Pull request"]
  end
  integrations["integrations<br/>may the author write?"]
  subgraph postgres["postgres"]
    feedback[("pull_feedback")]
  end
  worker["orchestrator-worker<br/>starts a run"]
  agent["agent<br/>answers each point"]
  gates{"Gates and<br/>reviewer"}
  answer["integrations<br/>adds a commit,<br/>writes a comment"]
  person["Person"]

  says --> integrations
  integrations --> feedback
  feedback -->|"five minutes<br/>of quiet"| worker
  worker --> agent
  agent -->|"a change"| gates
  gates -->|"passed"| answer
  agent -->|"only an answer"| answer
  answer --> pull
  gates -->|"three tries,<br/>or five runs"| person

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  class integrations,worker,answer,gates service
  class feedback store
  class says,pull external
  class agent sandbox
  class person person
```

- **Only people who may push to the repository count.** tada asks GitHub when it reads the comment. A check counts if it failed on the newest commit, all checks have ended, and it does not fail on `main` too. On a draft, only comments count.
- **All that was said goes into one run,** after five minutes in which nobody added anything. What comes while a run works waits for the next one.
- **The run is one of its own on the same item,** with the models, the mode and the limits of the first one. It begins at the newest commit of the pull request, so it keeps commits of people, and its gates judge everything that differs from `main`.
- **The change waits for an approval or not, like the first one.** With the permission of the owner and in `auto` or `plan`, it goes to the pull request by itself.
- **For a conflict with `main`, the run begins with both merged,** on its own branch on Forgejo. git's marks are in the files, and the agent gets their names. A mark that is left is a failed try. The gates compare the result with this newer `main`, so work of others that the agent undid shows up as part of the change.
- **A conflict is tried in one run,** and again only after a commit or a comment of a person. Not tried, but given to a person: a protected file, a file that is not text, and one that a side deleted or moved. git leaves no mark in the last two.
- **The agent can also only answer** or ask something back. tada writes that in one comment for each run.
- **It ends when somebody merges or closes the pull request,** also in the middle of a run. After five runs, or when a run fails, the item goes to a person and the pull request stays open.

## When a run waits for a person

The mode of a run says where it waits: in `auto` nowhere, so a question ends it; in `plan` after its plan; in `manual` also at each question, and for the approval of its change. It comes from the release or the start, or else from the default of the repository, and can change while the run works. **The gates are the same in all three, and the review policy does not depend on the mode.**

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant P as Person
  participant A as api
  participant S as Postgres
  participant W as orchestrator-worker
  participant F as forgejo

  Note over W: the agent has ended with a plan<br/>or a question, its sandbox is gone
  W->>S: run waiting, item needs_info,<br/>place and deadline given up
  W->>F: block the run's user, close the branch
  Note over W: the workflow sleeps, without a time limit
  P->>A: page Waiting for me, or tada show
  A-->>P: plan, questions, version of the item
  P->>A: answer or go, with that version
  A->>S: answer stored, run queued again
  W->>S: a place is free: run running, item in_progress
  W->>F: has main moved?
  opt main moved
    W->>F: bring the branch forward
    W->>W: baseline again
  end
  W->>W: a new agent, with new credentials,<br/>the plan and the answers
```

**While it waits, a run has no sandbox, no credentials and no place among the runs,** and no limit on time counts. All that is left are rows in Postgres, its branch and a workflow that sleeps, so it can wait for days, also over an update of the worker. The answer to a question can come through the assistant of a person, and a yes to a plan cannot. An answer is text of a person, and the agent still gets it inside marks that say it is data ([T32](../threat-model.md#t32-misled-assistant-of-a-person)). The rules are in [internal/pipeline](../../internal/pipeline/README.md#a-run-that-waits-for-a-person).

### When a person pauses a run

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant P as Person
  participant A as api
  participant S as Postgres
  participant W as orchestrator-worker
  participant F as forgejo

  P->>A: pause, with a reason
  A->>S: a pause is wanted, and an entry in the audit log
  S-->>W: read every 2 seconds
  alt an agent changes code
    W->>W: stop the agent, take its patch,<br/>remove the sandbox
    W->>F: push the patch to the run's branch
  else gates or a reviewer work
    W->>W: finish the step
  end
  W->>S: run waiting, place and deadline given up
  W->>F: block the run's user, close the branch
  Note over W: the workflow sleeps, without a time limit
  P->>A: go on, perhaps with a message
  A->>S: run queued again
  S-->>W: a place is free
  W->>W: the next step, on the same main.<br/>A new agent goes on with the work
```

From then on, a paused run is one that waits: it holds as little, and survives as much. Its item stays `in_progress`. The gates and the reviewer judge the work of all agents together, as always. A new agent that finds nothing missing leaves the work as it is, and that is a change too.

### When a person takes a run over

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant P as Person
  participant G as Clone of the person
  participant A as api
  participant S as Postgres
  participant W as orchestrator-worker
  participant F as forgejo

  P->>A: tada takeover
  A->>S: a takeover is wanted, and an entry in the audit log
  Note over S,W: the run stops as for a pause, or waits already
  W->>S: run waiting, the item belongs to the person
  W->>F: read the branch of the run
  W->>S: the change so far, as a patch
  A-->>G: patch and base commit
  G->>G: a branch with one commit of tada
  P->>G: commits
  P->>A: tada hand-back
  A->>S: patch of the person, item back to tada,<br/>run queued again
  S-->>W: a place is free
  W->>F: push the patch to the run's branch
  alt tada cannot take it
    W->>S: waiting for the person again, with the reason
  else
    W->>W: the gates and the reviewer
  end
```

**The person gets the change, and no access to `forgejo` or a sandbox.** What they hand back is a patch, like that of an agent: only the worker writes to the branch, with the same limits on size and protected files, and it compares the files with those in the clone. The gates run again from the first one, without an agent before them. If they find something, an agent repairs it with the tries that are left. When none is left, the run goes back to the person instead of ending. A takeover while a plan waits for a yes is no yes: a run that comes back without a change asks again.

## When somebody asks for a review

A change waits for a decision, and a person wants the reviewer to look at it first ([guide](../guide/decide.md#let-a-reviewer-look)). An assistant may ask only where a person has allowed it.

**The assistant of a person is no reviewer.** It can hand in what it found, and `api` shows that to the approver [as advice](../guide/decide.md#advice-from-an-assistant). Nothing in this pipeline reads it ([ADR-0037](../adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md)).

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant P as Person
  participant A as api
  participant S as Postgres
  participant W as orchestrator-worker
  participant F as forgejo

  P->>A: what would a review cost?
  A-->>P: model, provider, highest price
  P->>A: start it, for this tree
  A->>S: a new run on the same item, and an entry in the audit log
  Note over P,S: the change before still waits.<br/>A decision about it stops the review
  S-->>W: a place is free
  W->>F: the change before, on the branch of the new run
  W->>W: the gates, then the reviewer
  loop a finding blocks, at most three tries in all
    W->>W: an agent repairs it, then the gates and the reviewer
  end
  alt the run has a change
    W->>S: it takes the place of the change before
    Note over P,S: it waits for a person, in every mode
  else
    W->>S: the run has failed, and the change before still waits
  end
```

A change gets at most two such reviews. It is a run like every other one: it takes a place, and has the same limits.

## Work item states

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
stateDiagram-v2
  direction LR
  [*] --> draft
  draft --> needs_info: unclear
  needs_info --> draft: answer
  needs_info --> declined: no answer
  draft --> declined: refused
  draft --> ready: criteria confirmed
  ready --> in_progress: run is started
  in_progress --> ready: agent asks for a yes
  in_progress --> needs_info: agent has a question, or its plan waits for a yes
  needs_info --> in_progress: a person answers the run that waits
  needs_info --> needs_person: the run that waits is stopped
  in_progress --> declined: agent finds nothing to do
  in_progress --> needs_person: no tries left, limit, stop, rejected, split proposed
  in_progress --> done: merged
  needs_person --> ready: new run
  needs_person --> declined: given up
  done --> [*]
  declined --> [*]
```

The plan names `draft`, `needs_info`, `ready` and `declined`. An agent that needs a yes or a no asks for it: its run ends, and its item is `ready` again and waits for the answer. With any other question the item goes to `needs_info`: the run ends, or [waits there](#when-a-run-waits-for-a-person) if it may. If the agent finds that nothing has to be done, the item is `declined` with the reason. The page *Waiting for me* shows it to the person who released it or started its run, until they agree or open it again. A large item is split into new ones: the agent proposes drafts, and a person decides about them, and unsuitable work goes to a person. The states are those of `work_items` in the [database schema](schema.md); today, `tada item` makes a `draft`, which a person can start at once, the start of a run makes it `in_progress`, and a run that fails or is stopped by a person makes it `needs_person`.

**The items are a shared backlog** with hierarchy, dependencies, priority, requests and releases ([ADR-0038](../adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)). People plan with it on the [pages](../../web/README.md), which show a map of the work, or through `tada item`. Their assistants use `tada item` or MCP, with a token that can release, start and approve nothing ([Work with an assistant](../assistants.md)). Its rules are in [internal/backlog](../../internal/backlog/README.md). An item that is made there is `ready` to be planned with, or a `draft`; neither starts anything. **Only a release by a person lets tada start an item by itself,** as shown [below](#when-a-run-begins). A person can also take an item, which makes it `in_progress` too, and then no run can start on it. The merge of their pull request with the line `Completes: MR-12` makes it `done` ([promotion.md](promotion.md#work-of-people-without-tada)).

**Decided and not built yet:** One general pipeline replaces the flow for bugs. It [runs](../../definitions/pipelines/work.yaml) when a person starts it by hand, where it is the default, and does not lead to a pull request yet ([ADR-0039](../adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)).

## When a run begins

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  release["Operator<br/>releases items"]
  start["Operator<br/>starts a run"]
  free{"Blockers done,<br/>requests have a yes"}
  answer["Person answers<br/>a request"]
  waits["Run waits"]
  allowed{"Not paused,<br/>place free,<br/>money for the day"}
  works["Run works"]
  ended{"Several failures<br/>in a row"}
  paused["Repository<br/>is paused"]
  resume["Admin resumes"]

  release --> free
  free -->|"no"| answer
  answer --> free
  free -->|"yes: highest<br/>priority first"| allowed
  works -->|"needs a decision:<br/>ends, and asks"| answer
  start --> waits
  waits --> allowed
  allowed -->|"no"| waits
  allowed -->|"yes"| works
  works -->|"ends"| ended
  ended -->|"yes"| paused
  paused --> resume
  resume --> waits

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  class release,start,answer,resume person
  class free,waits,allowed,ended,paused service
  class works sandbox
```

**A released item starts by itself** ([internal/pipeline/released.go](../../internal/pipeline/released.go)). `orchestrator-worker` looks every few seconds, and one worker at a time chooses, so an item starts once. Runs that a person started and that wait go first. The run counts as started by the person who released the item, with the rights that they have at that moment, also the right to pull packages. If they may not release any more, the release ends. An item that fails goes to a person and holds up only what depends on it. In a repository where no administrator has switched this on, nothing starts by itself ([runbook](../runbooks/stop-runs.md#let-tada-start-released-items)).

**The models are fixed before the run exists.** The first of these counts for each role: the choice of the operator, the setting for the repository, the setting for all, the definition. tada then checks that they are known, that the data level allows them, and that agents which must be independent have models of different families. A combination that is not allowed starts nothing and costs nothing. A later change of a setting counts only for new runs ([ADR-0043](../adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)).

**A check comes before the release** ([ready.go](../../internal/backlog/ready.go), [refused.go](../../internal/backlog/refused.go), [estimate.go](../../internal/backlog/estimate.go)). It has fixed rules and no model: what is missing in the item, work of a refused type, likely duplicates, and the probable cost from earlier runs. The first two hold back the release, and refused work also holds back a start by hand. A person can say that a rule is wrong; the gate `changed_files` still looks at the change.

**Requests come early.** The page of the release shows those that hold the items back, and those that tada foresees by fixed rules. A need that shows only during the work ends the run and raises one request; after a yes, tada begins again.

A stop of a repository or of everything leads to the same pause. The numbers and their reasons are in [ADR-0026](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md), and the commands in the [runbook](../runbooks/stop-runs.md).

## Why a run failed

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  ended["Run has ended"]
  failed{"Failed?"}
  other["Change, plan, question,<br/>split, nothing to do,<br/>draft, stopped"]
  rules{"Fixed rules"}
  model["Model proposes,<br/>if one is set"]
  person["Person confirms<br/>or corrects"]
  named["Class of the run<br/>and its cause"]
  counts["tada failures,<br/>tada scoreboard"]

  ended --> failed
  failed -->|"no"| other
  failed -->|"yes"| rules
  rules -->|"certain"| named
  rules -->|"unknown"| model
  model -->|"proposal"| named
  model -->|"unsure"| person
  named -->|"sample"| person
  person -->|"last word"| named
  named --> counts
  other --> counts

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef sandbox fill:#fde8e1,stroke:#cf6a45,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class person person
  class ended,failed,rules,counts service
  class named,other store
  class model sandbox
```

This happens after the run and changes nothing in it. `orchestrator-worker` looks at every failed run, also older ones. Each class has one cause: the model, the item, tada, the provider or the environment, and only the first counts against a model. The rules read only what tada and `model-gateway` noted, and no text of an agent or a repository. The model answers from a sandbox, once for each run at most. A proposal that takes the blame off a model counts only after a person has confirmed it ([internal/failures](../../internal/failures/README.md)). `tada scoreboard` puts the causes together with what became of the changes, for each model and role ([internal/scoreboard](../../internal/scoreboard/README.md)). It only informs, and changes no model.

Some ends are no failure: a proposal to split, nothing to do, and a draft. An item that was too hard is a failed run, but does not count for the pause of the repository.

Sources: plan sections [3](../../plans/01-platform-plan-v3.md#3-intake-triggers-and-scope), 4, [6](../../plans/01-platform-plan-v3.md#6-verification-and-gates) and 16, [ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md), [ADR-0034](../adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md). How code moves between the repositories is in [promotion.md](promotion.md).
