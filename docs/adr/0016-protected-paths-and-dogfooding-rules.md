# ADR-0016: Protected paths and dogfooding rules

- **Status:** Accepted
- **Date:** 2026-12-19
- **Deciders:** Martin Starch

## Context

An agent that can change its gate, its CI or its eval cases can make any result look good ([threat T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases)). [Plan v3, section 3.6](../../plans/01-platform-plan-v3.md#36-pilot-and-dogfooding-policy) therefore demands protected paths that the git hosts enforce, not tada's own code, before tada works on its own repository. [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md) refuses such changes as type R6 and leaves the list to this decision. The [minimum controls](../threat-model.md#before-the-first-run-on-a-real-repository) need it before the first pilot run.

Neither host has a setting for "this identity may never change these files" that fits tada as it is. Facts, checked on 2026-12-19:

| | Forgejo 15.0.14 (staging) | GitHub (product) |
| --- | --- | --- |
| Refuse a **push** because of a path | Yes, per branch rule | Only with push rulesets: private repositories of an organisation on the Team plan or higher. Not on public repositories, so not on market-radar |
| Refuse a **merge** because of a path | Yes, unless an administrator of the repository merges | No. It can demand the approval of a code owner |
| `CODEOWNERS` | Only requests reviews; approval cannot be required. Patterns are regular expressions | Approval can be required. Patterns as in `.gitignore`. Read from the base branch |
| Signed commits | A branch rule refuses commits without a signature by a key that is registered and verified in Forgejo | A rule on the branch; GitHub itself signs what is merged in the browser |
| Plan | Everything is included | Public repository: Free is enough. Private: **Pro** or higher, otherwise the API answers 403 for every rule. `mstarch-dk/tada` is private and on Free, so **nothing protects it today** |

Forgejo has four properties that its documentation does not mention. We found them in its source and by trying:

1. **Moving a protected file away passes the check.** Git reports a moved file only under its new name. `diff.renames = false` in Forgejo's configuration closes this.
2. A **new** branch is compared with nothing, so a rule with protected files refuses every new branch of a repository that already has such files.
3. A push that breaks the rule is refused for **everyone**, administrators included. Force pushes and deletion are refused too, for every branch that has a rule.
4. Only the last state of a push is compared. A change to a protected file that a later commit in the same push reverts stays in the history.

## Decision

**A list in the repository names the protected paths. An agent has its own identity, can push only to the branch of its run, and Forgejo refuses a push there that touches the list. On GitHub, where an agent has no access at all, only the owner can let such a change through. tada works on its own repository only when both hosts enforce this.**

### The list

[`definitions/protected-paths/common.txt`](../../definitions/protected-paths/common.txt) holds for every repository, [`tada.txt`](../../definitions/protected-paths/tada.txt) adds paths for tada's own. When `platform-config` exists, the files move there, with one addition per repository. They are the only source: rules on Forgejo, `CODEOWNERS` on GitHub and the gate on changed files (ADR-0006) are made from them.

| Group | Common, every repository | Also in tada's repository |
| --- | --- | --- |
| Gate definitions, agent, pipeline, prompt and tool definitions | `/.tada`, `/platform-config` | `/definitions`; code of gates, policy and promotion, added when it is written |
| `platform-config` | **The whole repository:** agents have no write access to it. The retrospective agent returns a proposal, and tada opens the pull request | – |
| Eval cases | Not in product repositories | `/evals`, `/dev` (fixtures with answers, seeded defects, the seed) |
| CI configuration | `/.github`, `/.forgejo`, `/.gitea`, `.gitlab-ci.yml` | `/Makefile`, `/tools.mk` |
| `CODEOWNERS` | In any directory | – |
| The list itself | `/.tada`, `/platform-config` | `/definitions` |
| Instructions and settings that agents load | `AGENTS.md`, `CLAUDE.md`, `.claude`, `.mcp.json` and others | – |
| Environment of agents and gates | `.devcontainer`, `flake.nix`, `.tool-versions` and others | `/deploy`, `/images`, `/db/migrations`, `/Tiltfile` |
| Package sources; configuration of tests, linters and git | `.npmrc`, `pytest.ini`, `.golangci.*`, `.gitattributes` and others | – |
| Decisions and acceptance criteria | – | `/docs/adr`, `/docs/threat-model.md`, `/plans`, `/backlog` |

**Not on the list, although they can influence a gate:** `package.json`, `pyproject.toml`, `go.mod` and lock files, because supported dependency upgrades change them, and the tests themselves. The dependency gate, the test-integrity gate and gates that take their commands from the environment specification cover these (T15, T18). Until those gates exist in phase 2, the person who approves looks at them.

Only a person changes the list. Removing a line needs the reason in the pull request. Code that judges agents goes on the list in the change that creates it.

### Enforcement in Forgejo

| Who | Rights |
| --- | --- |
| `tada-agent`, in the sandbox | Pushes code. Cannot open or merge pull requests or administer. Limited to one repository in production. No account on GitHub |
| `tada-bot`, tada's services | Makes and merges branches. Cannot change branch rules |
| An administrator credential that only `orchestrator-worker` holds | Makes and removes the rule of a run |

1. **One rule for all branches (`**`) and tags:** only `tada-bot` and administrators push, and only `tada-bot` merges.
2. **One rule per run, with the exact name of its branch,** which wins over `**`: only the agent pushes, and protected files are refused. tada makes the branch first and the rule second, because of property 2.
3. **`diff.renames = false`** in every Forgejo that tada uses.
4. `platform-config`: nobody pushes to `main`; a person other than the author of the proposal approves; signed commits are required. *Note 2026-12-22, TASK-21.4: the owner dropped the signed commits, because Forgejo then merges only with a key of its own. The owner signs each version instead ([ADR-0036](0036-the-owner-signs-each-version-of-the-definitions.md)). tada's services only read the repository.*

*Note 2026-12-21: the user of a run ([ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md)) can open a pull request in Forgejo, but not merge it. `make credentials-test` shows both. Nothing in tada reads such a pull request.*

Staging's `main` does *not* refuse protected files, because tada must bring in what people changed on GitHub, and property 3 leaves no exception for that. There, the protection is that no agent can write to it, and that tada merges only branches of runs, which cannot contain such a change. `CODEOWNERS` has no function in Forgejo.

### Enforcement on GitHub

A ruleset on `main`, for each product repository:

| Setting | Value |
| --- | --- |
| Pull request required, with 1 approval | On. tada's app is the author and cannot approve its own pull request |
| Review from code owners | On. `.github/CODEOWNERS` is made from the list, with the owner for every line |
| Dismiss approvals after a push, and approval of the last push by somebody else | On |
| Signed commits | On, see below |
| Status checks, each tied to the GitHub Actions app | On |
| Force push and deletion | Refused |
| Exceptions (bypass) | Never tada's app. The owner, because nobody else can approve the owner's own pull requests: *for pull requests only* on market-radar, *always* on tada, where changes to `backlog/` go to `main` directly |

**tada's GitHub App** has write access to contents and pull requests, and *not* to workflows or administration. Without the workflows permission, GitHub should also refuse every push that changes `.github/workflows`, on any branch. *Note 2026-12-21: GitHub refused such a push by the app on a test repository. [ADR-0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) chooses the app, and adds two rules on `main`: only the owner updates it, because the right to push also allows a merge, and a branch must be up to date.*

*Note 2026-12-21, TASK-12.16: the rules are three rulesets: the pull request with the status checks; who updates `main`; and approval, signed commits and an up-to-date branch. The owner has an exception in all three, for pull requests only. The owner decided this for the checks too, after GitHub had no machine for a required check and nobody could merge. So the owner must read the checks before using it. [internal/protection](../../internal/protection/README.md) makes them from the list and [definitions/products](../../definitions/products/), and compares both hosts with them. GitHub shows exceptions only to an administrator, so the check without a login reports the time of the last change instead.*

**The plan:** market-radar needs nothing new. For tada, **GitHub Pro** makes all of this possible on a private repository. The owner chose it with this decision; it must be active, with the ruleset, before the first run on tada.

*Note 2026-12-19, TASK-7: the owner made tada public instead, so GitHub Pro is not needed for these rules. The ruleset above is active on `main` of tada. `.github/CODEOWNERS` does not exist yet, so the review from code owners has no effect until it does. Nothing was tried with the app's token, because there is no app yet. The seeded defects in `dev/fixtures/` are now public, which makes rule 6 below more important.*

*Note 2026-12-19, later the same day: the owner relaxed the ruleset on `main` of tada. The table above stays the target for every product repository, but on tada these are **off for now**: the 1 approval, the review from code owners, the approval of the last push by somebody else, and signed commits. A pull request and the status check `check` are still required, force push and deletion are still refused, and the owner's exception is unchanged.*

*The reason: nobody can approve their own pull request, so the owner could merge only with the exception, which skips the status check too. Auto-merge never uses the exception, so it could not work. Unsigned commits on a branch also block a squash merge. Today only the owner has write access, so these rules restrained nobody else.*

***Both the approval rules and signed commits must be on again before anybody or anything else gets write access to tada, tada's GitHub App included.** Until then, `CODEOWNERS` has no effect there. With them on, the owner's own pull requests need the exception again, so the status check must then be read before merging.*

### Signed commits

A signature shows who made a commit, not whether it is good. So it is required where identity decides something:

- **Not on branches of runs.** A key inside a sandbox would sign whatever the agent wants. Forgejo records who pushed.
- **Not on staging's `main`.** Commits that come from GitHub are signed with GitHub's key or not at all, and Forgejo would refuse them.
- **On GitHub's `main` and in `platform-config`.** GitHub signs a commit that tada's app makes through the API, if it names no other author or committer. Promotion must make its commits that way, and check that the tree hash stays the same. People sign with their own key.

### Where the hosts differ

- **Forgejo refuses; GitHub asks the owner.** On GitHub, the owner *could* approve a protected change made by tada. So tada's own gate stops it before promotion, and an owner who sees one in a pull request from tada rejects it and stops the runs: it means that staging failed.
- On GitHub, a branch with a protected change can exist, except for workflows. It cannot reach `main`.
- The local stand-in for GitHub is a Forgejo. It refuses the merge by path, which is stricter than GitHub, and says nothing about `CODEOWNERS` or rulesets there.

### Proof

`make dev-protected-paths` runs against the seeded Forgejos, and is part of `make dev-e2e` and `make kind-e2e`. With the token of `tada-agent`, it pushes one change for every pattern of the list, as a file and as a directory, in the root and below it. It also edits, deletes and moves the CI file, and tries other branches, tags and the API. Every one is refused for the expected reason. As control, the same token pushes ordinary files to the same branch before and after, and the branch ends with only those. Without `diff.renames = false`, the test fails on the moved file.

Nothing here has been tested against GitHub. The contract tests with a real GitHub App must repeat it: a push to `.github/workflows`, a merge without the code owner, a moved protected file, and a commit through the API that shows as verified.

### Rules for tada on its own repository

1. **Not yet.** First, all of these hold: GitHub enforces the full ruleset on `mstarch-dk/tada`, with the approval rules and signed commits that are off since 2026-12-19, and an attempt with the app's token was refused; the staging test passes in the real environment; the minimum controls of the threat model are met; the gate on changed files exists (phase 2); and the pilot on market-radar has delivered a merged pull request.
2. **The judge is never the version being judged.** Runs use a deployed release of tada, with gates and definitions from `platform-config`. A change to tada has an effect on runs only after a person merged *and* deployed it.
3. **tada changes only ordinary code and its tests,** within the types of ADR-0006. Protected paths, migrations, charts and CI are changed by people.
4. **A run never uses a person's credentials.** The rules bind tada's app and agents, not the owner. A coding assistant that a person steers on their own machine, with their login, can do what that person can. Its work counts as that person's, who answers for a change to a protected path.
5. **A person approves every promotion,** whatever the risk tier, with no skipped reviews.
6. **No answers within reach.** An agent can read the whole repository it works on. Eval cases with hidden checks, and the seeded defects used to measure reviewers, therefore live in a repository that runs cannot read before the first run on tada. `dev/fixtures/` keeps only what may be known.
7. **Results on tada's own repository are reported apart** and are no evidence for tada's success criteria.
8. **A protected change by a run on any branch that counts stops all runs on the repository** until a person has found the cause.

*Note 2026-12-22, decided and not built yet: in repositories where the owner allows it, a change gets to GitHub without an approval in tada ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)). tada itself is not one of them: rule 5 of the dogfooding stays. Everywhere, only a person merges.*

## Consequences

- TASK-1.24 gets requirements: separate identities for agents and services, an administrator credential that sandboxes cannot reach, and **one Forgejo user per run at the same time** (or a pool). Rules name users, not tokens, so two runs of one user could write to each other's branches. This closes the open point of ADR-0010, how a run stays in its own branch.
- **Staging cannot be reset with a force push,** because of property 3. The prototype in phase 1 makes a new commit with the product's tree on top instead, or lifts the rule for a moment. *Note 2026-12-20, TASK-12.11: it is a new commit; [ADR-0010](0010-forgejo-as-staging-layer-with-github-as-product.md#result-of-the-prototype) says why.*
- **After a person changes a protected file on GitHub, a running branch cannot take it over.** tada makes a new branch from the new base, with a new rule.
- Cleaning up old branches means removing the rule of the run and, for a moment, the rule `**`. Do it while no run is active in the repository. *Note 2026-12-21, TASK-18: [ADR-0029](0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md) does this for the branches of deleted runs, under a lock that keeps new runs out, and only while nobody whom `**` restrains can write.*
- `refs/` outside branches and tags have no protection in Forgejo. Nothing may read them, and Forgejo Actions stays off in staging, since it would run the CI file of a branch.
- History can contain a protected change that was reverted (property 4). Promotion copies a tree, not the history.
- Rules can drift from the list. A regular check that compares the hosts with the list belongs to phase 1: `protection check`, built in TASK-12.16. On the pilot, a timer runs it every 15 minutes and an alert mails each difference ([runbook](../runbooks/protected-paths.md)). Locally, `make dev-seed-check` does it.
- On tada itself, agents can do little: most of `dev/`, `deploy/` and `docs/` is closed to them.
- `docs/architecture/promotion.md` has a section on who may write where.

## Alternatives considered

- **Only protect `main`:** simple, and enough to keep the judge safe. But an agent could write to the branch of another run, and a bad change would be noticed only at the merge.
- **One temporary repository per run:** Forgejo can limit a token to a repository, so no rule per branch and no clean-up problem. It changes the layers of ADR-0010 and makes merging within staging harder. The best second choice.
- **Only tada's own gate on changed files:** one place and the same behaviour on both hosts. An error in tada, or a stolen token, would switch it off. It stays as a second check.
- **A hook of our own in Forgejo:** can express every rule, but must be maintained, and breaks quietly at an update.
- **A GitHub organisation with the Team plan:** push rulesets refuse the push, as Forgejo does. It costs more, does nothing for the public market-radar, and the repository would have to move. Reconsider with a second person.
- **Make tada public:** all rules except push rulesets, for free. It shows plans, threat model and eval cases to everybody.
- **No GitHub rules for tada, and no dogfooding:** costs nothing. Possible until phase 2, since rule 1 blocks it until then anyway.

## Revisit trigger

- Forgejo is updated to a new major version, or its rules change. The test must pass before the update.
- An agent needs a protected path for a supported task more than three times in a month.
- A second person gets access. Then the exception for the owner ends, the relaxed rules on tada are on again, and somebody else approves.
- A protected change gets past either host.
