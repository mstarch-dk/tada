# Shared memory, lead agents and tiers of models: what tada could take over

Desk research of 2026-12-28. It continues the [product owner review](product-owner-review.md) of the same day, and asks how tada (Think, Architect, Develop, Assure) should plan, do and review work, given what others report about shared memory, lead and worker agents, orchestrators and tiers of models. **Nothing here is decided, and no task was created from it.** It proposes four epics to refine.

## The answer

*Epic A is TASK-56. The owner decided on 2026-12-31 that the merge passes a closing note on, if the pull request showed it in full. So what this page says about notes in unattended work is how it was before.*

1. **Keep one agent that writes each change.** Several agents help on long work with independent parts. On short fixes, which is what tada does, they often do worse and cost more.
2. **Put the lead above the items, not inside a run.** tada already has the parts: a planner, items with an order, and a sandbox for each. What is missing is somebody who looks again after each finished item.
3. **tada's shared memory does not fill in unattended work.** An agent's closing note reaches later agents only after an approval in tada. A change that goes to GitHub without one keeps its note hidden for good.
4. **The cheapest gain from tiers is a stronger second try,** not a cheap worker beside an expensive planner. tada has the signal that this needs: its gates and its reviewer.
5. **Review is the narrow place, for agents and for people.** The second review for risky changes uses the same model and the same instructions as the first, so it can miss the same fault.

**Suggested order:** A1 and D1 first, because they are small and the rest builds on them. Then C2 and D2. Epic B comes last. **None should go ahead of 12.21 [First real bug fix] and 21.24 [Security review of the pipeline].**

## How sure this is

| Source | How it was used |
| --- | --- |
| Articles by Cursor, Cognition and Anthropic, and Anthropic's cost guide | Read, the longer ones in the parts on these topics. **They sell what they describe** |
| Nine papers on arXiv | Only the abstracts were read |
| Studies by Side Of My Desk and Vals AI | The summary pages were read, not the full papers. Side Of My Desk ran each tool twice, Vals AI each setup once |
| [Comparison of studies by Codacy](https://blog.codacy.com/are-agent-swarms-worth-it/) | Read. Figures marked † come from it, and were not checked in the paper itself. Codacy sells code checks |
| Projects on GitHub | Star counts from the GitHub API on 2026-12-28, claims from their README. **Nothing was installed or tried** |
| Issues of Claude Code and threads on Hacker News | The most supported ones. They show what people want and feel, not what works |
| Reddit | **Missing.** It refuses automated reading |

Stars show attention, not quality. Some counts are surprisingly high for young projects.

## What others do

### Projects with many stars

| Project | Stars | What matters for tada |
| --- | --- | --- |
| [superpowers](https://github.com/obra/superpowers) | 345k | A design that a person accepts, then a plan, then a fresh agent for each task with a review after each. It gives [rules for the choice of model](https://github.com/obra/superpowers/blob/main/skills/subagent-driven-development/SKILL.md): the weakest that can do the role, and a stronger one when repairs keep failing |
| [spec-kit](https://github.com/github/spec-kit), [OpenSpec](https://github.com/Fission-AI/OpenSpec) | 157k, 78k | The specification is the source for the work |
| [Paperclip](https://github.com/paperclipai/paperclip), [Multica](https://github.com/multica-ai/multica) | 125k, 62k | A shared board on which people hand issues to agents, like tada's backlog |
| [claude-mem](https://github.com/thedotmack/claude-mem) | 124k | A second agent takes notes during the work, and the next session starts with a short index of them |
| [ruflo](https://github.com/ruvnet/ruflo), [oh-my-claudecode](https://github.com/Yeachan-Heo/oh-my-claudecode) | 86k, 41k | Swarms and teams, with models by difficulty. The second claims 30 to 50% fewer tokens, and shows no measurement in its README |
| [Beads](https://github.com/gastownhall/beads), [Gas Town](https://github.com/gastownhall/gastown) | 30k, 19k | Work items with dependencies as the memory of agents. On top of it a lead, workers, watchers and a merge queue |
| [vibe-kanban](https://github.com/BloopAI/vibe-kanban), [agent-orchestrator](https://github.com/OrchestratorInc/agent-orchestrator) | 29k, 16k | A board of parallel sessions. The second sends failed CI, comments and conflicts back to the agent that owns the branch |
| [Symphony](https://github.com/openai/symphony) by OpenAI | 29k | A [specification](https://github.com/openai/symphony/blob/main/SPEC.md) close to tada: read a tracker, one closed workspace for each issue, a limit on parallel work, and a hand-over to a person |
| [Compound Engineering](https://github.com/EveryInc/compound-engineering-plugin) | 27k | After each change, write down what was learned, and read it before the next plan |

**The common shape is already tada's:** a tracker as the source, one isolated workspace for each item, and a check before a person. The differences are in the four topics below.

### Shared memory

**Good experience helps a little. Automatic memory mostly does not deliver it.**

- **[VibeMemBench](https://arxiv.org/abs/2609.23570)** tested both. Experience that was proven useful raised the share of solved tasks by 1.1 to 4.5 points for four of five models, and saved steps for all five. When four existing memory systems had to find that experience themselves, 11 of 12 combinations were no better than no memory.
- **[SWE-ContextBench](https://arxiv.org/abs/2602.08316)** agrees: summaries that are accurate and well chosen help, most on harder tasks. Unfiltered ones help little or do harm.
- **[Guidance files such as `AGENTS.md`](https://arxiv.org/abs/2602.11988)** did not raise success in general, and cost over 20% more. Agents do follow the instructions in them, so they suit unusual rules and not descriptions of the repository.
- **On Hacker News,** in a [thread with 214 comments](https://news.ycombinator.com/item?id=50779419), people report memory that [floods each session](https://news.ycombinator.com/item?id=50779783), or that [treats a passing idea as an agreement](https://news.ycombinator.com/item?id=50792161). One asks for [a person who confirms facts](https://news.ycombinator.com/item?id=50780303).
- **Cursor** reports early promise for a [guide that agents write themselves](https://cursor.com/blog/agent-swarm-model-economics), with a limit on its lines and only for surprises. It gives no figures.
- **Teams ask for it:** [shared team memory](https://github.com/anthropics/claude-code/issues/38536) is an open request for Claude Code.

### A lead with workers

**It pays for long work with independent parts. For short work it mostly adds cost.**

| Evidence | Result |
| --- | --- |
| [Side Of My Desk](https://research.sideofmydesk.com/edition-2/), three apps at once | Two tools were 1.2 to 2.0 times as fast as one plain session, at 1.2 to 1.6 times the cost, and passed about as many tests. Gas Town spent 53 to 56% of its budget on supervision and did not finish |
| [Vals AI](https://www.vals.ai/blogs/multi-agent-vibe-code-bench), 50 web apps | Teams cost 1.8 to 5.1 times as much. One of four comparisons was clearly better |
| [Parallel subagents](https://arxiv.org/abs/2611.33893), whole programs | 1 to 5 points more tests passed, at up to 3.8 times the cost. A fresh session for one agent also gave faster early progress |
| [Li et al.](https://arxiv.org/abs/2610.10263), 354 tasks | Long tasks: 21% solved with subagents, 7% without†. **Short bug fixes: 59% with, 83% without**† |
| [CooperBench](https://arxiv.org/abs/2601.13295), two features in one codebase | Two agents that talk succeeded about 30% less often than one that did both |
| [Google and others](https://arxiv.org/abs/2512.08296), 260 setups | The better one agent already is, the less others add. Without a central check, errors spread more |

Those who build such systems agree on the shape:

- **[Cognition](https://cognition.ai/blog/multi-agents-working)** wrote "Don't Build Multi-Agents" in 2025. Now it says that several agents work if only one writes, and the others add judgement. For larger goals, a manager splits the work, children do it, and the manager puts it together. It calls free swarms "mostly a distraction".
- **[Cursor](https://cursor.com/blog/self-driving-codebases)** failed with equal agents around a shared file. What worked were planners that never code, and workers that do not talk to each other and hand back a report. One agent with every role was overwhelmed.
- **Cursor's [later rules](https://cursor.com/blog/agent-swarm-model-economics)** for planners: no two parts may decide the same question, and decisions stand in shared documents.
- **Conflicts are common.** Of pairs of pull requests that one kind of agent had open in the same repository, [19.8% conflicted](https://arxiv.org/abs/2607.04697).
- **Many people stay with little.** Among the most discussed answers to ["What's your current AI agentic setup?"](https://news.ycombinator.com/item?id=50366117) are [several](https://news.ycombinator.com/item?id=50367037) who [went back](https://news.ycombinator.com/item?id=50380973) to the plain tool. [Others](https://news.ycombinator.com/item?id=50375606) run 200 tasks side by side.

### Tiers of models

**The saving depends on the shape of the work, and three patterns are easily confused.**

| Pattern | Evidence | For tada |
| --- | --- | --- |
| **Cheap first, stronger after a failure** | [Anthropic](https://platform.claude.com/docs/en/about-claude/models/optimizing-for-cost-and-intelligence): low effort first and high effort for the failures solved about 97% for $0.17 a task. High effort for all solved 95.3% for $0.29. It needs a check that notices failures. The numbers are for effort within one model, not for a change of model | **Fits best.** The gates and the reviewer are that check |
| **Strong planner, cheap workers** | [Cursor](https://cursor.com/blog/agent-swarm-model-economics) rebuilt SQLite for $1,339 instead of $10,565, with all tests passed. The comparison is with the same swarm on expensive models, not with one agent. In a [smaller test by one developer](https://akitaonrails.com/en/2026/04/25/llm-benchmarks-vale-a-pena-misturar-2-modelos/), no mix beat one strong model on both quality and cost | **Possible today,** because each role has its model. Only a measurement is missing |
| **Cheap agent asks a strong adviser** | Anthropic: 1.7 points more for 2.1 times the cost, at the edge of chance. Cognition: works between two strong models, not yet with a weak one that asks. Claude Code [ends its adviser](https://code.claude.com/docs/en/advisor) for most users on 2027-01-05, against [protest](https://github.com/anthropics/claude-code/issues/118732) | **Leave it** |

- **The cheapest model can cost more.** superpowers warns that it often needs two to three times as many turns.
- **Users want a model for each agent,** also for [data that must not leave](https://github.com/anthropics/claude-code/issues/38698). In Claude Code, one [report](https://github.com/anthropics/claude-code/issues/43869) says that the choice was silently ignored. tada stores the model of each step and is ahead here.

### Review

- **Cognition:** a reviewer finds more if it starts without the context of the author. Its reviewer finds two faults on average in each pull request of its own agent.
- **Cursor:** no single kind of review finds everything, but different ones add up. They varied what the reviewer sees, and its model. Review costs much less than the work.
- **[Anthropic](https://www.anthropic.com/engineering/harness-design-long-running-apps):** an agent that judges its own work is too kind. Even a separate one had to be tuned against the judgement of a person. Author and judge agreed before the work what "done" means. With a better model, some of these parts were no longer needed.
- **People become the narrow place.** In [one company with 802 developers](https://arxiv.org/abs/2607.01904), the load for each reviewer doubled. A thread on this has [471 comments](https://news.ycombinator.com/item?id=50538303).

## How tada works today, in this light

### Planning

| Today | Judgement |
| --- | --- |
| The planner cuts a specification into items with criteria and an order, and a person approves ([ADR-0051](../adr/0051-a-planner-turns-a-specification-into-drafts.md)) | **Right.** It is the planner that never codes |
| The plan is made once. After the approval, no agent may change it | **Gap.** Cursor found a fixed plan too rigid. What an item teaches does not reach the items after it |
| An item has no field for the parts of the code that it touches. Two items without an order can run side by side in the same files | **Gap,** small at two runs at a time |
| Nothing asks whether two items decide the same question | **Gap.** This caused Cursor's worst duplication |
| All items done means that the epic is done | **Gap,** already candidate 1 of the [product owner review](product-owner-review.md#candidates) |

### Doing the work

| Today | Judgement |
| --- | --- |
| One agent writes, and chooses its way ([ADR-0039](../adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)) | **Right,** and better supported now than when it was decided |
| Up to three tries. Each continues from the commits, with the findings | **Right** |
| All tries use the same model, fixed at the start ([ADR-0043](../adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)). `model-gateway` sets high effort for every model unless the agent names another | **Gap.** No tier can be used, neither by model nor by effort |
| An agent gets the results of the items that blocked its own, and can search others ([ADR-0038](../adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)) | **Right.** It is chosen experience, which is the kind that helps |
| A closing note counts only after an approval in tada | **Gap** in unattended work, where there is none ([how it is today](../admin/unattended.md)) |
| Notes of earlier tries do not count, and a rejected change takes its note with it. The [text for a new run](../architecture/agent-run.md) does not name the reason of a rejection | **Gap.** The next run on this item can repeat the mistake |

### Review

| Today | Judgement |
| --- | --- |
| Gates first, then a reviewer of another model family on the old version ([ADR-0037](../adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md)) | **Right.** Stricter than most projects above |
| The reviewer gets the plan of the author together with the change | **Open.** It is marked as a claim. Cognition's finding speaks for a first look without it |
| A high risk tier asks for a second review, by the same reviewer in a new sandbox | **Weak.** ADR-0039 says itself that both can miss the same fault |
| Nobody has measured the reviewer with a real model | **The largest gap here.** Every idea about review rests on it |
| At most ten open pull requests, and a person merges each | **Right.** But nothing measures the time that people spend: the column `owner_minutes` exists, and nothing fills it |

## The four epics

Sizes: S is one item, M is two to four, L is an epic of its own. The numbers are for this page only.

### Epic A: Knowledge that outlives a run

**Goal:** a later run knows what an earlier one learned, and no unread text of an agent steers it.

| # | Feature | Why | Size | Needs |
| --- | --- | --- | --- | --- |
| **A1** | **Notes count in unattended work too.** Show the closing notes that wait, on one page, and let a person accept several at once. A merge alone does not count, because the note was perhaps not read | Without it, the default mode collects nothing | S to M | Owner: [ADR-0038](../adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md) if the rule changes, and threats T25 and T31 |
| **A2** | **The next run on an item knows why the last one failed.** The reason of a person counts as their word. What an agent tried is marked as a claim | The most direct use of experience: same item, same code | S | Check first what a second run gets today. ADR-0038 |
| **A3** | **Lessons become proposed rules.** From rejections, edits before the merge and repeated findings, an agent drafts one short rule with its source. A person puts it into `AGENTS.md`, which is a protected path. The file has a limit on its lines | Candidate 6 of the review, made narrower: rules only, no descriptions | M | A1, A2, some months of real runs |
| **A4** | **Measure it.** The same items with and without notes | Four existing memory systems mostly failed this test | S | 21.28 [Comparison of the pipelines] |

**Leave out:** a vector database, memory that agents write unread, and notes about a repository in general. Plan v3 foresees a memory with pgvector for phase 5. This research gives no reason to bring it forward.

### Epic B: A lead for each epic

**Goal:** a larger goal stays coherent while its items are built one by one. The lead plans and compares. It never writes code, releases nothing, and talks to no worker.

| # | Feature | Why | Size | Needs |
| --- | --- | --- | --- | --- |
| **B1** | **The planner names the places that each item will touch,** and which item decides a question that several share. Code warns if two items without an order overlap | Fewer conflicts and double solutions. Useful without the rest | S | ADR-0051 |
| **B2** | **A look after each finished item.** The lead reads the result and the note, and proposes changes to the items that are not released. A person accepts them | A plan that cannot learn is the main gap in planning | M | A1. Owner: ADR-0051 allows no change after the approval, and [ADR-0052](../adr/0052-planning-asks-models-without-a-run-and-has-an-account-of-its-own.md) names such a planner as a reason to look again |
| **B3** | **Check at the end that the goal is reached.** Test the parts together, and show each criterion as met, not met or not checked | Candidate 1 of the review and [user story 13](../user-stories.md#13-know-when-a-goal-is-reached) | L | Can be built without B2 |

**Leave out:** several workers in one run, messages between agents, and more than one level of leads. Conflicts have a task already, 21.19 [PR follow-up].

### Epic C: Tiers of models and effort

**Goal:** pay for strong models where they change the result.

| # | Feature | Why | Size | Needs |
| --- | --- | --- | --- | --- |
| **C1** | **Effort for each role,** set and stored like the model | Vals AI and Anthropic both found that effort is worth trying before more agents or a second model | S | ADR-0043 |
| **C2** | **A stronger last try.** The owner names a second model or effort for the implementer. The last try uses it after a gate or the reviewer sent the change back | The best supported pattern, and tada has the signal | M | Owner: ADR-0043 rejected a change between tries, because the rule about model families could fail in the middle. **Checking both models at the start removes that reason.** The limits of [ADR-0026](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md) have to fit too |
| **C3** | **Measure a strong planner with a cheap implementer** | Needs no code, because each role has its model. The evidence disagrees | S | 21.28 [Comparison of the pipelines], and money |
| **C4** | **Advice from the scoreboard:** say when a model does better for one type of work. It changes nothing by itself | Reason to look again in ADR-0043 | S | Enough real items |

**The danger of C2:** in the baseline, [3 of 12 patches were wrong while all tests passed](success-criteria.md#what-the-baseline-says). A cheap first try that passes wrongly never reaches the stronger one. So D1 comes before C2.

**Leave out:** an adviser during the work, and a router that guesses the difficulty before the work.

### Epic D: Review that finds more and costs people less

**Goal:** the second look sees something else than the first, and people spend their time where it counts.

| # | Feature | Why | Size | Needs |
| --- | --- | --- | --- | --- |
| **D1** | **Measure the reviewer with a real model** on the 17 stored patches: 5 wrong, 4 with small defects, 8 right | Everything else about review is a guess until then | S | Partly in 21.28 [Comparison of the pipelines]. Money, and the owner's yes |
| **D2** | **A different second review** for the high tier. Options: without the plan, with instructions for security, or a third model family | Different looks add up, equal ones less | S to M | D1, to choose the option. Owner: ADR-0039 says "the same reviewer". A third family needs a provider that the data level allows |
| **D3** | **A review of the plan** in the modes `plan` and `manual`: does each criterion have a proof, and is something missing? The person sees it before the "go" | Author and judge agree on "done" before any code | M | [ADR-0040](../adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md). First see how often people change a plan |
| **D4** | **Show the load of people:** time to a decision and changes that wait, with the riskiest first | Review by people becomes the narrow place | S | Next to 33.5 [Limits on what may wait]. Decide first how to measure time without watching people |

Candidate 3 of the review, a security check of the changed code, fits here as a gate. A gate in code comes before another opinion of a model.

## How this changes the seven candidates

| Candidate | Now |
| --- | --- |
| 1 Check that an epic reached its goal | Stronger. It is B3, and can start without the rest of B |
| 3 Security check of the changed code | Unchanged. D2 can add a security view, and does not replace the gate |
| 4 Design step before the plan | Stronger. superpowers makes it a fixed step. B1 is its smallest form |
| 6 Learn from rejections | Narrower: A2 first, then A3 with rules only |
| 2, 5 and 7 | Not touched by this research |

## What the owner has to decide

1. **May a person accept notes without having seen the change?** A1 depends on it. *Recommended: yes, for notes of merged changes, each shown in full.*
2. **May a run change its model between tries,** if all models were checked at the start? C2 depends on it. *Recommended: yes, once D1 has shown that the reviewer finds wrong patches.*
3. **May an agent propose changes to an approved plan?** B2 depends on it. *Recommended: not yet. Decide after the first plans of a real model.*
4. **Is there money for the measurements** A4, C3 and D1? They can share runs with 21.28.

**What the measurements can show:** the baseline has 16 tasks and 17 patches. That shows only large differences. A change that looks 10% better on them proves nothing.

## To pick this up

1. Search the backlog again for tasks that cover a feature by then.
2. Take A1 and D1 first. Each is useful alone.
3. Get the owner's decision and the change of the ADR, where one is named.
4. Read the source of a claim in full before a task depends on it, above all those marked †.
5. Write the epic or task with a link to this page.
