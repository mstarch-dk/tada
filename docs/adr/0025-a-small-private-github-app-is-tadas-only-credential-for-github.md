# ADR-0025: A small private GitHub App is tada's only credential for GitHub

- **Status:** Accepted
- **Date:** 2026-12-21
- **Changed:** 2026-12-28, TASK-21.19
- **Deciders:** Martin Starch

## Context

tada (Think, Architect, Develop, Assure) opens pull requests on GitHub. For that it needs a credential that can push a branch and open a pull request. It must not be able to merge, change a workflow or change the rules (threat T20), and it must be limited to chosen repositories.

1. **No permission separates "push a branch" from "merge".** The API merges with the permission *Contents: write*, which a push needs too. Only a rule on `main` can refuse the merge.
2. **Nobody can approve their own pull request.** So the author must be somebody else than the owner.
3. **An exception (bypass) follows a person.** A credential of the owner has the owner's exceptions.

| | Limited to one repository | Own identity | Workflows can be left out | Expires |
| --- | --- | --- | --- | --- |
| **GitHub App, private** | Yes, and each token again | **Yes** | Yes | Tokens after 1 hour; the key does not |
| Fine-grained token of the owner | Yes | No, with the owner's exceptions | Yes | At a chosen date |
| Fine-grained token of a second account | Not supported for a repository of another person | Yes | Yes | At a chosen date |
| Classic token of a second account | **No:** everything that the account reaches | Yes | Yes | At a chosen date |
| Deploy key | Yes | – | **No** | Never. It cannot open a pull request |

## Decision

**tada uses a private GitHub App without webhooks. Only the service `integrations` holds its key. Rules on GitHub take away what its permissions cannot.**

### The app

| Setting | Value |
| --- | --- |
| Permissions | *Contents* and *Pull requests:* read and write. *Checks*, *Actions*, *Commit statuses* and *Metadata:* read. **Nothing else**, so not workflows, administration or secrets |
| Webhook | Off. tada asks GitHub at intervals ([ADR-0018](0018-tada-ends-at-the-merged-product-pull-request.md)), so it needs no public address |
| Installed on | Only chosen repositories of this account, never *all repositories*. The private repository of the eval cases is never one of them ([ADR-0031](0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md)) |

- For each repository, `integrations` asks for a token that is limited to that repository and to the two write permissions. For what CI says, it asks for another token, which can only read.
- `integrations` refuses a personal token for github.com. Such a token works only with the local stand-in.
- Commits are made through the API without an author, because only then does GitHub sign them. tada checks the signature and the tree afterwards.

[github-app.md](../runbooks/github-app.md) has the steps to make, change and revoke the key.

### The rules on GitHub

Each product needs these rulesets before the app is installed there. The app never has an exception.

| Ruleset | What it demands | Exception |
| --- | --- | --- |
| `main` | A pull request, the status checks of GitHub Actions, no force push, no deletion | The owner, for pull requests |
| `tada: only people change main` | Nobody updates `main` | The owner, for pull requests |
| `tada: pull requests` | One approval by a code owner, by somebody else than the last to push, and dismissed after a push; signed commits; **a branch that is up to date** | The owner, for pull requests |
| `tada: only people push tags` | Nobody makes, moves or deletes a tag | The owner, always |

- **They are separate because an exception covers every rule of its ruleset.**
- **Only the second one stops the app from merging** after the owner's approval. The test below showed it.
- **An up-to-date branch** closes a gap that tada cannot close itself: a commit to `main` after the pull request was tested.
- **Tags,** because the right to push a branch covers them, and a tag can start a workflow that publishes.
- **`CODEOWNERS`** is made from the list of protected paths, with the owner for every line ([ADR-0016](0016-protected-paths-and-dogfooding-rules.md)).
- **Signed commits** are required where identity decides something: on `main` here. Not on branches of runs, where a key in the sandbox would sign whatever the agent wants.
- **The owner's exception includes the checks,** because GitHub sometimes has no machine for a required one. So the owner reads them before using it.

[internal/protection](../../internal/protection/README.md) makes the rules and compares them. On tada's own repository the exception of the owner holds always, see ADR-0016.

### Result of the test

`make github-contract-test`, with the app on a test repository and the rules above:

| The app tries to | GitHub's answer |
| --- | --- |
| Open a pull request with a commit that GitHub signs | Accepted, and the tree is the same |
| Merge it without an approval | Refused |
| **Merge it after the owner's approval, with the check passed** | **Refused, only by "only people change main"** |
| Push to `main`, or move it through the API | Refused |
| Push a branch that adds a workflow | Refused: no permission for workflows |
| Make a ruleset, or a tag | Refused |

## Consequences

- **`integrations` compares the rules every five minutes** with the right to read metadata, for the permission to [work without an approval](../admin/unattended.md). GitHub hides from it who else has an exception. The check on the pilot sees that with a token of the owner that can only read, which no service of tada has.
- **Whoever steals the key can still do this until it is revoked:** push branches other than `main`, open, edit and close pull requests, and read the code and the logs of CI. CI runs for such a branch, so [T11](../threat-model.md#t11-agent-code-runs-in-github-ci) must hold.
- **tada also pushes to an open pull request,** to bring it up to date, to answer comments and failed checks, and to repair a conflict, and the branch only moves forward. That takes the approval away, so a person approves each one when it is its turn ([ADR-0010](0010-forgejo-as-staging-layer-with-github-as-product.md)).
- A person has to make the app, because GitHub has no API for that.
- A free account can have rulesets only on public repositories. A private product needs GitHub Pro.
- On a public product, **a promotion publishes the change.** `tada review` says so before the approval.
- While pull requests are open, tada uses at most 1800 of the 5000 requests that GitHub allows in an hour.

## Alternatives considered

- **A fine-grained token of the owner** needs the least work. But the owner would be the author of each pull request, could not approve it, and would merge with the exception, which skips the checks too. A stolen token would also have the owner's exceptions.
- **A second account with a classic token** has its own identity, but the token reaches everything that the account does.
- **A deploy key** cannot open a pull request.

## Revisit trigger

- tada works for repositories of an organisation, where a fine-grained token of a second account is possible.
- tada needs webhooks.
