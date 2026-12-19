# Pipeline of tada (Think, Architect, Develop, Assure)

**What happens between an issue and a merged pull request, and where do people decide?** Nothing here is built yet, so every box is dashed. [How to read the diagrams](README.md#how-to-read-them).

## Bug fix

```mermaid
flowchart TB
  issue["Work item"]
  triage{"Triage:<br/>supported type?"}
  declined["Declined,<br/>with a fixed message"]
  info["needs_info<br/>no sandbox held"]
  criteria[/"Person confirms<br/>acceptance criteria"/]
  reproduce["reproducer<br/>writes a failing test"]
  fix["implementer<br/>fixes the bug"]
  gates{"Gates"}
  review{"reviewer<br/>other model family"}
  approve[/"Person approves"/]
  promote["Promote:<br/>pull request on GitHub"]
  ci{"GitHub CI<br/>and review"}
  followup["PR follow-up"]
  merged["Merged"]
  person[/"Person takes over"/]

  issue --> triage
  triage -->|"no"| declined
  triage -->|"unclear"| info
  info -->|"answer"| triage
  info -->|"no answer in time"| declined
  triage -->|"yes"| criteria
  criteria --> reproduce
  reproduce -->|"test is frozen"| fix
  fix --> gates
  gates -->|"failed, tries left"| fix
  gates -->|"refused files in the diff"| person
  gates -->|"no tries left"| person
  gates -->|"passed"| review
  review -->|"blocking finding"| fix
  review -->|"no blocking finding"| approve
  approve -->|"rejected, with a reason"| person
  approve --> promote
  promote --> ci
  ci -->|"failure, comment, conflict"| followup
  followup -->|"change: gates again"| gates
  followup -->|"no tries left"| person
  ci -->|"green and merged"| merged

  classDef planned stroke-dasharray:5 5
  class issue,triage,declined,info,criteria,reproduce,fix,gates,review,approve,promote,ci,followup,merged,person planned
```

Slanted boxes are people. tada's responsibility ends at the merge: release and deployment stay with the product.

| Step | Phase 1 | From phase 2 |
| --- | --- | --- |
| Triage | The maintainer who starts the run picks the type by hand | `requirements-analyst` proposes, fixed rules decide |
| Clarification, acceptance criteria | By hand | In the pipeline |
| Failing test first | Required for a bug fix | Also enforced by a gate |
| Gates | Basic checks; the approver looks for refused files | The full set, including the check of changed files |
| Independent reviewer | – | Yes |
| Approval | Always | May be skipped for low-risk changes of a repository with a good record, with random audits |
| PR follow-up | – | Yes |

**Not decided yet:** which gates phase 1 runs, how many tries each loop gets, and where a rejected approval goes. The diagram sends it to a person.

## Work item states

```mermaid
stateDiagram-v2
  [*] --> draft
  draft --> needs_info: information is missing
  needs_info --> draft: requester answers
  needs_info --> declined: no answer in time
  draft --> declined: type not supported
  draft --> ready: criteria confirmed
  ready --> later: a run starts
  later: States during and after a run (not designed yet)
  declined --> [*]
```

The plan names `draft`, `needs_info`, `ready` and `declined`. A running agent can also ask a question; the run then waits in `needs_info` without a sandbox. A large item is split into new ones, and unsuitable work goes to a person. Replace the box `later` when the schema of `work_items` is written.

Sources: plan sections [3](../../plans/01-platform-plan-v3.md#3-intake-triggers-and-scope), 4, [6](../../plans/01-platform-plan-v3.md#6-verification-and-gates) and 16, [ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md). How code moves between the repositories is in [promotion.md](promotion.md).
