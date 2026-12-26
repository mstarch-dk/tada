# ADR-0025: A small private GitHub App is tada's only credential for GitHub

- **Status:** Accepted
- **Date:** 2026-12-21
- **Deciders:** Martin Starch

## Context

tada (Think, Architect, Develop, Assure) opens a pull request on GitHub for a change that a person approved. For that it needs a credential that can push a branch and open a pull request. It must not be able to merge, change a workflow or change the rules (threat T20), and it must be limited to the pilot repository. The plan had the GitHub App in phase 3, together with webhooks, and left open what phase 1 uses.

Three facts about GitHub decide this. They come from its documentation, read on 2026-12-20. *Note 2026-12-21: the app has passed `make github-contract-test` on a test repository; see [Result of the test](#result-of-the-test).*

1. **No permission separates "push a branch" from "merge".** The API merges a pull request with the permission *Contents: write*, which a push needs too. Only a rule on `main` can refuse the merge, whatever the credential.
2. **Nobody can approve their own pull request.** So the author must be somebody else than the owner, or the owner can only merge with an exception to the rules.
3. **An exception (bypass) follows a person.** A credential of the owner has the owner's exceptions.

| | Limited to one repository | Own identity | Workflows can be left out | Expires |
| --- | --- | --- | --- | --- |
| **GitHub App, private** | Yes, and each token again | **Yes** | Yes | Tokens after 1 hour; the key does not |
| Fine-grained token of the owner | Yes | No: pull requests are the owner's, with the owner's exceptions | Yes | At a chosen date |
| Fine-grained token of a second account | Not supported for a repository of another person | Yes | Yes | At a chosen date |
| Classic token of a second account | **No:** everything that the account reaches | Yes | Yes | At a chosen date |
| Deploy key | Yes | – | **No** | Never. It cannot open a pull request |

## Decision

**Phase 1 uses a private GitHub App without webhooks. Only the service `integrations` holds its key. Rules on `main` take away what its permissions cannot.**

### The app

| Setting | Value |
| --- | --- |
| Permissions | *Contents:* read and write. *Pull requests:* read and write. *Metadata:* read, which GitHub adds by itself. **Nothing else**, so not workflows, administration or secrets |
| Webhook | Off. tada asks GitHub at intervals (ADR-0018), so it needs no public address |
| Where it can be installed | Only on this account |
| Installed on | Only the chosen repository, never *all repositories* |

- For each repository, `integrations` asks for a token that is limited to that repository and to the two write permissions, even if the app has more by mistake.
- The key is a file, so a new key needs no restart. [github-app.md](../runbooks/github-app.md) has the steps to make, change and revoke it.
- `integrations` refuses a personal token for github.com. Such a token works only with the local stand-in.
- Commits are made through the API without an author, because only then does GitHub sign them. tada checks the signature and the tree afterwards.

### The rules on `main`

These are needed on each product repository before the app is installed there. They come in addition to those of [ADR-0016](0016-protected-paths-and-dogfooding-rules.md#enforcement-on-github), and the app is never on a list of exceptions.

1. **Ruleset "tada: only people change main"**, with one rule, *Restrict updates*, and the owner as the only exception. It should refuse the merge with the token of the app, which the ruleset below does not once a person has approved.
2. **Ruleset "tada: pull requests"**, with the rules of ADR-0016, and also *Require branches to be up to date before merging*. This last one has an effect only if **at least one status check is named**. It closes the gap that tada cannot close itself: a commit to `main` after the pull request was opened.

*Note 2026-12-26, TASK-46 [Tags on GitHub]: a third ruleset, "tada: only people push tags", is for all tags, with the owner as the only exception. The right to push a branch also covers tags, and a tag can start a workflow that publishes. `make github-contract-test` has the attempts; it has not run on GitHub yet.*

They are two rulesets because an exception covers every rule of its ruleset. With one, the owner would skip the status checks at each merge.

**The app is not installed on a real product before a test has shown, on a test repository, that its token cannot do the four things:** merge, also after an approval; push to `main`; push a change in `.github/workflows`; change a rule.

### Result of the test

`make github-contract-test` on 2026-12-21, with the app installed on a test repository only, and with the rules above:

| The app tries to | GitHub's answer |
| --- | --- |
| Open a pull request with a commit that GitHub signs | Accepted, and the tree is the same |
| Merge it without an approval | Refused: restricted updates, no approval, check not finished |
| **Merge it after the owner's approval, with the check passed** | **Refused, only by *Restrict updates*** |
| Push to `main`, or move it through the API | Refused |
| Push a branch that adds a workflow | Refused: no permission for workflows |
| Make a ruleset | Refused: no permission |

So without *Restrict updates*, nothing would have stopped the merge after an approval. tada cannot check that this rule is there. Each product needs it before the app is installed.

*Note 2026-12-25, TASK-30.2 [Pull requests without an approval]: the documentation of GitHub says that reading the rules needs only the right to read metadata, which every app has. So `integrations` now compares them every five minutes for [work without an approval](../admin/unattended.md), and also sees whether the app itself has an exception. Who else has one stays hidden. This has run against made-up answers only, not against GitHub itself.*

*Note 2026-12-22, decided and not built yet: a pull request can open without an approval in tada, if the owner allows it for the repository. The merge stays a person's decision in every mode, so the rules on `main` matter more ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).*

## Consequences

- The owner approves and merges a pull request of tada like that of another person. GitHub asks for a second approval for pull requests that Copilot opens without a person ([runbook](../runbooks/github-app.md#2-the-rules-before-the-app)). For the app, one approval was enough in the test. The merge by the owner itself has not been tried.
- **Whoever steals the key can still do this until it is revoked:** push branches other than `main`, open, edit and close pull requests, and read the code. CI runs for such a branch, so [T11](../threat-model.md#t11-agent-code-runs-in-github-ci) must hold.
- A person has to make the app, because GitHub has no API for that. It takes about ten minutes.
- Phase 3 adds the webhooks to the same app, and nothing is thrown away.
- *Note 2026-12-22, TASK-12.16:* the check of the protected paths on the pilot reads the rulesets with a fine-grained token of the owner. It can only read (*Administration* and *Contents*), and only the products. No service of tada has it, and it cannot open, push or merge anything. Without a login, GitHub hides who has an exception. It expires at a date that the owner chooses; then the check fails and an alert says so.
- GitHub's limits count for each installation. One look a minute with a few requests is far below them. *Note 2026-12-26, TASK-30.2:* while pull requests are open, tada looks every 10 seconds, or every 2 seconds for each open pull request if that is longer. That is at most 1800 of the 5000 requests of an hour.
- *Note 2026-12-26, TASK-30.2:* tada now also pushes to an open pull request, to bring it up to date. GitHub makes and signs the commit, and the branch only moves forward. The app is then the one who pushed last, so the rule *Require approval of the most recent push* should let the owner approve. **Not shown on GitHub yet;** `make github-contract-test` has the case.
- A free account can have rulesets only on public repositories. market-radar and tada are public; a private product needs GitHub Pro.
- market-radar is public, so **a promotion publishes the change.** `tada review` says before the approval that whoever can read the repository will see it.

## Alternatives

- **A fine-grained token of the owner** needs the least work. But the owner would be the author of each pull request, could not approve it, and would merge with the exception, which skips the checks too. A stolen token would also have the owner's exceptions.
- **A second account with a classic token** has its own identity, but the token reaches everything that the account does, and a person must look after a password and a second factor.
- **A deploy key** cannot open a pull request.

## Revisit when

- The test shows that *Restrict updates* does not refuse the merge by the app.
- tada works for repositories of an organisation, where a fine-grained token of a second account is possible.
- Webhooks are added in phase 3.
