# Product owner review: what others have and tada lacks

Desk review of 2026-12-28. It compares tada (Think, Architect, Develop, Assure) with other tools that let agents do software work, as a starting point for further research. **Nothing here is decided, and no task was created from it.**

## How sure this is

- **The claims about other products come from their vendors,** and none was tested.
- For GitHub, the beta of GitLab, Warp and the study on context files, only summaries from a web search were read, not the pages.
- No controlled results were found that show that any framework for the full lifecycle works better.

## Candidates

In order of priority.

| # | Candidate | What tada lacks today | What others do | Size |
| --- | --- | --- | --- | --- |
| 1 | **Check that an epic reached its goal:** test the parts together, show each criterion as met or not, and draft what is missing | [User story 13](../user-stories.md#13-know-when-a-goal-is-reached) is missing, and no task was found for it | Factory [runs QA](https://docs.factory.com/features/missions/overview) on a whole mission | Epic |
| 2 | **Scheduled maintenance:** look for newly known vulnerabilities in `main`, and draft upgrades for a person to release | [ADR-0044](../adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md) says that these are not found. The task type for upgrades is allowed but not built | GitHub [assigns alerts to agents](https://github.blog/changelog/2026-04-07-dependabot-alerts-are-now-assignable-to-ai-agents-for-remediation). GitLab has a [beta](https://about.gitlab.com/blog/dependency-scanning-auto-remediation/) | Epic |
| 3 | **Security check of the changed code:** a gate with static analysis, and a security brief for the reviewer | The gates cover secrets and packages, not insecure code | [GitLab](https://docs.gitlab.com/user/duo_agent_platform/) and [Factory](https://factory.com/product/software-factory) both offer it | Task |
| 4 | **Design step before the plan:** options, quality needs and risks, accepted by a person | The planner goes from the specification straight to items | [OpenSpec](https://github.com/Fission-AI/OpenSpec) keeps a design file with each change | Task |
| 5 | **Browser evidence for work on pages:** screenshots or a recording for the approver | Work that is judged by eye is refused. The plan has this in phase 6, without a task | [Warp](https://docs.warp.dev/agent-platform/capabilities/computer-use/artifacts-in-prs/) attaches both to pull requests | Epic |
| 6 | **Learn from rejections:** turn the reasons and the edits of people into proposed guidance for the repository | Closing notes exist, but nothing learns across runs. The plan has this in phase 5, without a task | Devin added [memory](https://docs.devin.ai/release-notes/2026.md) in October | Epic |
| 7 | **Keep documentation true:** find text that no longer matches the code, and draft the repair | Work on documentation only is refused | [GitHub Agentic Workflows](https://github.blog/changelog/2026-10-28-github-agentic-workflows-generally-available) and Factory cover it | Task |

**The top three are 1, 2 and 3.** The first completes the promise to the product owner. The other two close gaps in safety that matter more once tada works unattended.

**None should go ahead of 12.21 [First real bug fix] and 21.24 [Security review of the pipeline].** tada has not delivered a real change yet, and most of the list builds on the general pipeline.

## What the owner has to decide first

- **5 and 7** need a change of [ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md), and **4** probably one of [ADR-0051](../adr/0051-a-planner-turns-a-specification-into-drafts.md).
- **3** adds a gate, and probably needs an ADR of its own.
- **6** should be measured before anybody relies on it. One [study](https://arxiv.org/html/2602.11988v1) found that context files tended to lower success and to raise cost by over 20%, although files written by developers helped slightly.

## Left out

- **Decided against:** deployment and incident response ([ADR-0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md)), and the import of issues from GitHub.
- **Has a task:** reacting to failed CI and to review comments, in 21.19 [PR follow-up].
- **Planned, but no task was found:** a merge queue, fallback between model providers, and testing the reviewer with seeded defects.

## To pick this up

1. Choose a candidate, and search the backlog again for tasks that cover it by then.
2. Read the linked pages in full, and try the product where the claim matters.
3. Get the owner's decision on the ADR, where one is named above.
4. Write the epic or task, with a link to this page.
