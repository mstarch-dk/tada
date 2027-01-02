# Products on other git hosts: where tada is tied to GitHub, and what a provider would hold

Study of 2027-01-01, at commit adb0d85c. It asks what tada (Think, Architect, Develop, Assure) needs in order to deliver finished work to another git host than GitHub, such as GitLab, Gitea, Forgejo or Azure DevOps.

**The design below is a proposal.** The epic 68 [Product hosts] turns it into tasks, and each change of an ADR still needs the owner's yes. [A trial on a real Forgejo](product-hosts-forgejo-trial.md) followed on the same day, and its results are marked here.

*Product host* means the git host of the real repository, which tada calls the *product*. It is both ends of the work: runs start from its `main`, and finished work goes back to it as a pull request.

## The answer

1. **A provider for each product host works, in the same form as the [language providers](../languages.md).** GitHub becomes one of them.
2. **Most of tada does not know GitHub.** Runs, gates, sandboxes and staging stay as they are.
3. **The calls of the API are the small part. The rules around them are the large one.** That tada never merges rests on rules that GitHub enforces ([ADR-0025](../adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md)). Each host needs its own rules, and its own proof.
4. **The stand-in for GitHub in the tests is a Forgejo, but tada cannot use a real one yet.** tada's account there may not read what the promises depend on.

Decided by the owner on 2027-01-01:

- Hosts are providers, along the lines of the languages.
- Forgejo or Gitea is the first host after GitHub. This study suggests Forgejo, see [below](#forgejo-and-gitea-are-two-hosts).
- Each repository names its host, so one installation can serve several.
- tada refuses a host where its own account could merge, push to `main` or push tags. Other rules that are missing are shown, and then the approval in tada stays.

## How sure this is

| Source | How it was used |
| --- | --- |
| The code of tada | Read |
| The API of Forgejo 15.0.14 | The description that the local stand-in gives of itself, and the source for two calls. Then [tried by hand](product-hosts-forgejo-trial.md) |
| GitLab, Gitea and Azure DevOps | **Only their documentation was read. Nothing was tried** |

## Where tada is tied to GitHub

This is the state of 2027-01-01. Since 68.2 [Contract with GitHub and the stand-in], the first two rows and the signed commits are behind a [contract](../../internal/producthost/README.md), with a provider for each of the two. Since 68.4 [Abilities and the hard minimum], so is the look at the rules and at what CI can reach. Since 68.3 [Repository names its host], a repository has a host and a name, and [a file](../admin/repositories.md#several-product-hosts) lists the hosts.

| Area | Today | Place | Work |
| --- | --- | --- | --- |
| Pull requests | One type, `GitHub`, which the keeper uses directly. Eight places ask `standIn()` whether it is a Forgejo | [github.go](../../internal/producthost/github/github.go), [keeper.go](../../internal/promotion/keeper.go) | Medium |
| Comments and results of CI | The same type. Check runs, annotations and logs are of GitHub Actions | [checks.go](../../internal/producthost/github/checks.go) | Medium |
| Credential | A GitHub App, with tokens for one hour and one repository. A fixed token is refused for github.com | [main.go](../../cmd/integrations/main.go) | Medium for each host |
| Signed commits | GitHub makes the commit again and signs it | [github.go](../../internal/producthost/github/github.go) | Small: it can be missing |
| Rules on `main` and tags | Rulesets and `CODEOWNERS` | [github.go](../../internal/protection/github.go) | **Large for each host** |
| What CI can reach | Workflows of GitHub Actions, and the secrets that GitHub lists. The look for unattended work reads only `.github/workflows` | [secrets.go](../../internal/environment/secrets.go), [unattended.go](../../internal/environment/unattended.go), [look.go](../../internal/promotion/look.go) | Small for Forgejo, **large** for GitLab and Azure DevOps |
| Name of a repository | `product_name` is unique without a host, and is always `owner/name`. An environment is found by `https://github.com/` and that name | [schema](../../db/migrations/00003_core_schema.sql), [repositories.go](../../internal/repositories/repositories.go), [checks.go](../../internal/environment/checks.go) | Medium |
| Reverts and blame | The texts that GitHub writes, `#7` for a pull request, and the form of GitHub's logins | [outcome.go](../../internal/promotion/outcome.go) | Small for each host |
| Pilot | The firewall lets `integrations` reach GitHub only. Secrets, a timer and two alerts have its name | [pilot](../../deploy/pilot/README.md) | Medium |
| Words | 585 lines in 74 files of `docs`, without this folder. Also pages, commands and answers of the API | – | Medium, mostly mechanical |

**The login is another question.** People log in with GitHub through Dex ([ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md)). That can stay when a product is elsewhere.

## Why a real Forgejo does not work yet

[The trial](product-hosts-forgejo-trial.md) found a way for points 1 to 3: a second account whose token can only read. The owner accepted that on 2027-01-01.

1. **tada cannot ask who may write.** A comment counts only from somebody who may push. Forgejo answers that question only to an administrator of the repository, and to a person about themself ([source](https://codeberg.org/forgejo/forgejo/raw/branch/v15.0/forgejo/routers/api/v1/repo/collaborators.go)). [The tests](../../internal/promotion/without_forgejo_test.go) put the token of an administrator into that one call.
2. **tada cannot read the rules.** Forgejo shows them only to an administrator ([source](https://codeberg.org/forgejo/forgejo/raw/branch/v15.0/forgejo/routers/api/v1/api.go)), and an account with that right could also change them. A token for chosen repositories [can do nothing of an administrator](https://forgejo.org/docs/v15.0/user/token-scope/).
3. **So the hard minimum cannot be seen by the service that depends on it.** On the pilot, [another check](../../cmd/protection/main.go) with a token of its own compares the rules already. It could tell `integrations` what it saw. The trial has to settle this.
4. **Work without an approval is always refused there,** because `look.go` takes every Forgejo for the stand-in.
5. **Signing works differently.** The API of Forgejo has no call to make a commit from a tree, which tada uses at GitHub. Its server can sign [changes of files through the API](https://forgejo.org/docs/v15.0/admin/advanced/signing/). In the trial, a commit that tada signed with a GPG key of its own counted as verified.
6. **CI gives a state and no log.** The API of 15.0.14 has runs and tasks, but no address for the log of a job. tada can say that a check failed, and not why.

## The hosts compared

*Not stated* means that the pages that were read do not say it.

| | Forgejo 15 | Gitea | GitLab | Azure DevOps |
| --- | --- | --- | --- | --- |
| **tada's own account** | A user. Its token can be [limited to chosen repositories](https://forgejo.org/docs/v15.0/user/token-scope/) | A user. A token for chosen repositories is [not stated](https://docs.gitea.com/development/api-usage/) | [Token of a project](https://docs.gitlab.com/user/project/settings/project_access_tokens/), with a user of its own. It must expire. On GitLab.com only with Premium | [Service principal](https://learn.microsoft.com/en-us/azure/devops/integrate/get-started/authentication/service-principal-managed-identity?view=azure-devops), with a paid licence |
| **It cannot merge or push to `main`** | Lists of who may, in the rule of the branch | [The same](https://docs.gitea.com/usage/access-control/protected-branches/) | [Only maintainers may](https://docs.gitlab.com/user/project/repository/branches/protected/), and tada is a developer. Free | **Not stated** whether *Contribute* can be refused on `main` alone. That permission also [completes pull requests](https://learn.microsoft.com/en-us/azure/devops/organizations/security/permissions?view=azure-devops) |
| **It cannot push tags** | [A list](https://forgejo.org/docs/v15.0/user/repository/protection/), where empty means nobody | [The same](https://docs.gitea.com/usage/access-control/protected-tags/) | [A list of roles](https://docs.gitlab.com/user/project/protected_tags/). Free | A [permission of its own](https://learn.microsoft.com/en-us/azure/devops/repos/git/git-tags?view=azure-devops), which contributors have by default |
| **A branch must be up to date** | `block_on_outdated_branch` in the rule | Yes | Yes, with [semi-linear history](https://docs.gitlab.com/user/project/merge_requests/methods/). Free | No such rule found. A [build can expire](https://learn.microsoft.com/en-us/azure/devops/repos/git/branch-policies?view=azure-devops) when `main` moves |
| **The owner approves protected files** | Refuses the merge by path ([ADR-0016](../adr/0016-protected-paths-and-dogfooding-rules.md)). Code owners are only [asked for a review](https://forgejo.org/docs/v15.0/user/collaboration/pull-requests-and-git-flow/) | Code owners can be required | [Code owners](https://docs.gitlab.com/user/project/codeowners/) and [required approvals](https://docs.gitlab.com/user/project/merge_requests/approvals/) only with Premium | Required reviewers for chosen files |
| **Draft** | By the beginning of the title | [By the title](https://docs.gitea.com/usage/issues-prs/pull-request/) | Not looked at | [Yes](https://learn.microsoft.com/en-us/azure/devops/repos/git/complete-pull-requests?view=azure-devops) |
| **CI that tada has to understand** | Like GitHub Actions | Like GitHub Actions | A format of its own | A format of its own |
| **Name of a repository** | `owner/name` | `owner/name` | Groups can be nested | Organisation, project and repository |
| **Size of the provider** | Medium | Small after Forgejo | Large | Largest |

### Forgejo and Gitea are two hosts

They had the same origin, and most calls are the same. But they differ in what tada needs most: tokens for chosen repositories, and code owners that can stop a merge. **Forgejo should come first:** its tests exist, and its token can be limited. Gitea is then a provider that shares most of the code.

### What GitLab Free would mean

The hard minimum is met: merging, pushing and tags can be limited to maintainers. Nobody is made to approve, and protected files have no owner. So tada would show both as missing, and keep the approval in tada.

Variables of CI are the larger risk. One that is not marked as protected seems to [reach the pipeline of every branch](https://docs.gitlab.com/ci/variables/), and so the code of an agent ([T11](../threat-model.md#t11-agent-code-runs-in-github-ci)). That is concluded from the text and not tried.

## The proposal

A contract that names no host, one Go package for each, and the host in the record of each repository. The server administrator defines the hosts in the configuration, with address and credential. The database has only the name of the host, so nobody can send a credential of tada to another address through a page.

### The same as for languages

| Languages | Product hosts |
| --- | --- |
| [Contract](../../internal/language/language.go) in `internal/language` | `internal/producthost`, with types of its own for a pull request, a comment and a check |
| Packages `golang`, `python`, `dotnet` | Packages `github`, `forgejo` |
| Compiled in, no plugins | The same |
| [Capabilities](../../internal/language/capabilities.go) with levels, worked out and not written by hand | The same form |
| What is missing is shown, and never just green | The same |
| [A test](../../internal/language/languages/core_test.go) that the core names no language | The same for hosts |
| A provider judges agents, so it is a protected path | The same, also because it holds a credential |

### Different from languages

1. **One provider counts for a repository.** All languages count everywhere, because a guess could be wrong. Here the record says it.
2. **Some parts are required.** Without them there is no promotion: git, pull requests, comments, who may write, and the look at the rules.
3. **An ability has two halves:** what the provider can do, and what the host enforces for this repository now. The second can change each day, so tada looks again, as it does today for unattended work.
4. **Not everything needs the same credential.** Only `integrations` writes. The check of the rules and the look at the secrets of CI keep their own, smaller contracts.

### The abilities

| Ability | If it is missing |
| --- | --- |
| tada cannot merge, cannot push to `main`, cannot push tags | **tada refuses the host.** What it cannot see does not count as met |
| A branch must be up to date | Shown, and the approval in tada stays. Then a merged state can be one that nobody tested ([ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md)) |
| The owner approves protected files | Shown, and the approval in tada stays. The gate `changed_files` still stops them before |
| What CI can reach is known | Shown, and the approval in tada stays |
| Results of CI: none, only the state, or with logs | tada answers comments, and failed checks as far as it can read them |
| Signed commits | Shown |
| Drafts | Work that is not finished stays in tada, as it does today |

### Would the contract fit GitLab?

Forgejo resembles GitHub, so it proves the contract only in part. On paper, these differ at GitLab, and the contract must leave room for them:

- A merge request is `!7`, and `#7` is an issue. So the provider writes and reads references.
- Comments are in discussions, and not in three lists.
- CI is one pipeline with jobs, and not a list of checks.
- A name can have more than two parts, while the copy in staging has exactly two.

### Not proposed

| What | Why not |
| --- | --- |
| Providers as programs of others | They would hold a credential that can write to products |
| A ready library for many hosts | It would cover the calls, which are the small part, and not the rules |
| Webhooks | tada asks at intervals and needs no public address ([ADR-0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md)) |
| Another host for staging | Forgejo does that well, and no product depends on it |

## ADRs that would change

| ADR | What |
| --- | --- |
| [0054](../adr/0054-a-core-that-names-no-product-host-and-a-provider-for-each.md), new and accepted on 2027-01-02 | A core that names no product host, and a provider for each |
| [0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md) | The product is on a product host, and GitHub is one. Support for another host is a reason that it names itself for looking at it again |
| [0016](../adr/0016-protected-paths-and-dogfooding-rules.md) | Where the hosts differ |
| [0025](../adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) | It stays true for GitHub. The goals of its rules move to the new one |
| [0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md), [0040](../adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md) | Words. A person still merges, on any host |

## Not known yet

- Does tada work in a fork at Forgejo? [The trial](product-hosts-forgejo-trial.md#working-from-a-fork) recommends it, because workflows on a branch in the product get all secrets.
- Can Azure DevOps refuse a merge into `main` to one account that may push elsewhere? If not, tada has to refuse it.
