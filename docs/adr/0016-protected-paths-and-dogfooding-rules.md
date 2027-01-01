# ADR-0016: Protected paths and dogfooding rules

- **Status:** Accepted
- **Date:** 2026-12-19
- **Changed:** 2026-12-28, TASK-34.2: the rules on GitHub are in ADR-0025; TASK-49: which pull request counts for rule 1
- **Deciders:** Martin Starch

## Context

An agent that can change its gate, its CI or its eval cases can make any result look good ([threat T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases)). So the git hosts have to stop it, and not only tada's own code.

Neither host has a setting for "this identity may never change these files" that fits as it is:

| | Forgejo 15 (staging) | GitHub (product) |
| --- | --- | --- |
| Refuse a **push** because of a path | Yes, per branch rule | Only in private repositories of an organisation on a paid plan |
| Refuse a **merge** because of a path | Yes, unless an administrator merges | No. It can demand the approval of a code owner |

Forgejo has four properties that its documentation does not mention. We found them in its source and by trying:

1. **Moving a protected file away passes the check,** because git reports it only under its new name. `diff.renames = false` in Forgejo's configuration closes this.
2. A **new** branch is compared with nothing, so a rule with protected files refuses every new branch.
3. A push that breaks the rule is refused for **everyone**, administrators included. So are force pushes and deletion, for every branch that has a rule.
4. Only the last state of a push is compared. A change that a later commit in the same push reverts stays in the history.

## Decision

**A list in tada's repository names the protected paths. Each run has its own identity, can push only to its own branch, and Forgejo refuses a push there that touches the list. On GitHub, where an agent has no access at all, only the owner can let such a change through. tada works on its own repository only when both hosts enforce this.**

### The list

[`common.txt`](../../definitions/protected-paths/common.txt) holds for every repository, and [`tada.txt`](../../definitions/protected-paths/tada.txt) adds paths for tada's own. They are the only source: the rules on Forgejo, `CODEOWNERS` on GitHub and the gate `changed_files` ([ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md)) are made from them. The list has:

- definitions of gates, agents, pipelines and prompts, and the list itself
- CI configuration, and `CODEOWNERS` in any directory
- instructions and settings that agents load, such as `AGENTS.md` or `.claude`
- the environment of agents and gates, package sources, and the configuration of tests, linters and git
- in tada's own repository also code that holds credentials or judges agents, such as the gates, `/evals`, `/dev`, `/deploy`, `/db/migrations`, `/docs/adr`, `/plans` and `/backlog`

**Not on the list, although they can influence a gate:** `package.json`, `pyproject.toml`, `go.mod`, lock files and the tests themselves, because supported work changes them. The gates `dependencies` ([ADR-0044](0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md)) and `test_integrity` ([ADR-0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)) cover them.

Only a person changes the list. Removing a line needs the reason in the pull request. Code that judges agents goes on the list in the change that creates it.

### Enforcement in Forgejo

| Who | Rights |
| --- | --- |
| The user of a run, `run-<id>-<number>` ([ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md)); locally also `tada-agent` | Pushes code to the branch of the run, or only reads if tada takes no change from its agent. Can open a pull request in Forgejo if it may push, which nothing in tada reads, and cannot merge. No account on GitHub |
| `tada-bot`, tada's services | Makes and merges branches. Cannot change branch rules |
| `tada-run-admin`, whose token only `orchestrator-worker` holds | Makes and removes the rule of a run |

1. **One rule for all branches (`**`) and tags:** only `tada-bot` and administrators push, and only `tada-bot` merges.
2. **One rule per run that may push, with the exact name of its branch,** which wins over `**`: only the user of the run pushes, and protected files are refused. tada makes the branch first and the rule second, because of property 2.
3. **`diff.renames = false`** in every Forgejo that tada uses.
4. **`platform-config`,** the repository of the definitions, refuses pushes to `main`. Only the owner approves and merges, and tada's services only read. What counts is the owner's signature on each version ([ADR-0036](0036-the-owner-signs-each-version-of-the-definitions.md)).

The copy of the product's `main` does *not* refuse protected files, because tada must bring in what people changed on GitHub. No agent can write to it.

### Where the hosts differ

- **Forgejo refuses; GitHub asks the owner** ([the rules there](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md#the-rules-on-github)). So tada's own gate stops a protected change before promotion. An owner who sees one in a pull request of tada rejects it and stops the runs: it means that staging failed.
- On GitHub, a branch with a protected change can exist, except for workflows. It cannot reach `main` without the owner.
- The local stand-in for GitHub is a Forgejo. It refuses the merge by path, which is stricter than GitHub.

### Proof

`make dev-protected-paths` pushes one change for every pattern of the list with the token of an agent, and also edits, deletes and moves files, and tries other branches, tags and the API. Every one must be refused for the expected reason, while ordinary files pass. `make github-contract-test` shows what the token of tada's app cannot do on GitHub. `protection check` compares the rules on both hosts with the list, on the pilot every 15 minutes with an alert ([runbook](../runbooks/protected-paths.md)).

### Rules for tada on its own repository

1. **Not yet.** First, all of these hold: GitHub enforces the full rules on `mstarch-dk/tada`, an attempt with the app's token was refused there, the staging test passes in the real environment, the minimum controls of the threat model are met, and the pilot has delivered a merged pull request. The one on `mstarch-dk/tada-rehearsal` counts: it went the whole way, from the run to the merge that tada recorded, although its code holds nothing of value.
2. **The judge is never the version being judged.** Runs use a deployed release of tada. A change to tada has an effect on runs only after a person merged *and* deployed it.
3. **tada changes only ordinary code and its tests,** within the types of ADR-0006. Protected paths, migrations, charts and CI are changed by people.
4. **A run never uses a person's credentials.** A coding assistant that a person steers on their own machine, with their login, counts as that person, who answers for a change to a protected path.
5. **A person approves every promotion in tada,** in every mode. The permission of [ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md) to work without that approval is refused for this repository.
6. **No answers within reach.** An agent can read the whole repository it works on. So hidden checks live where runs cannot read ([ADR-0031](0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md)), and `dev/fixtures/` keeps only what may be known.
7. **Results on tada's own repository are reported apart,** and are no evidence for tada's success criteria.
8. **A protected change by a run on any branch that counts stops all runs on the repository** until a person has found the cause.

**The rules on GitHub are relaxed for tada itself since 2026-12-19:** no approval, no review from code owners and no signed commits. A pull request and the check are still required. Today only the owner can write, and nobody can approve their own pull request. *They must be on before anybody or anything else gets write access, tada's app included.*

## Consequences

- **After a person changes a protected file on GitHub, a running branch cannot take it over.** tada makes a new branch from the new base, with a new rule.
- Branches of deleted runs can only be deleted while the rule `**` is lifted for a moment ([ADR-0029](0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md)).
- `refs/` outside branches and tags have no protection in Forgejo. Nothing may read them. Forgejo Actions stays off in staging, since it would run the CI file of a branch.
- History can contain a protected change that was reverted (property 4). Promotion copies a tree, not the history.
- On tada itself, agents can do little: most of `dev/`, `deploy/` and `docs/` is closed to them.

## Alternatives considered

- **Only protect `main`:** enough to keep the judge safe. But an agent could write to the branch of another run, and a bad change would be noticed only at the merge.
- **One temporary repository per run:** no rule per branch and no clean-up problem. It changes the layers of [ADR-0010](0010-forgejo-as-staging-layer-with-github-as-product.md). The best second choice.
- **Only tada's own gate on changed files:** an error in tada, or a stolen token, would switch it off. It stays as a second check.
- **A hook of our own in Forgejo:** can express every rule, but breaks quietly at an update.
- **A GitHub organisation with a paid plan:** push rulesets refuse the push, as Forgejo does, but only in private repositories. Reconsider with a second person.

## Revisit trigger

- Forgejo is updated to a new major version, or its rules change. The test must pass before the update.
- An agent needs a protected path for a supported task more than three times in a month.
- A second person gets access. Then the exception for the owner ends, and somebody else approves.
- A protected change gets past either host.
