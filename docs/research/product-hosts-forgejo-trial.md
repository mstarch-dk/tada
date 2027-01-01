# Trial: a real Forgejo as product

Trial of 2027-01-01 for 68.1 [Trial of Forgejo]. It asks whether the promises of tada (Think, Architect, Develop, Assure) hold on a Forgejo that gives tada no help, unlike [the stand-in in the tests](product-hosts.md#why-a-real-forgejo-does-not-work-yet).

It ran by hand on a throwaway Forgejo 15.0.14, the version in [dev/compose](../../dev/compose/compose.yaml), with its runner 13.3.0. tada's account could write, was no administrator, and had a token for one repository. No code of tada ran, and Gitea was not tried.

## The answer

1. **The hard minimum holds.** tada's account could not merge, push to `main` or push a tag.
2. **A second account that can only read shows tada the rules and who may write.** The owner accepted this way on 2027-01-01.
3. **CI is the weak place.** A workflow on a branch of tada gets all secrets of the repository, also a workflow that the branch brought itself.
4. **Working from a fork avoids that.** Then no secret reaches the code of an agent, and tada's account needs no right to write in the product at all.

## What tada's account could not do

The rule for `main` allowed nobody to push and only the owner to merge, also for administrators. The rule for the tags `*` allowed only the owner.

| Tried | Result |
| --- | --- |
| Merge: six ways of the API, with force, and when the checks succeed | Refused |
| `main` by git: push, force, delete | Refused |
| `main` by the API: one file, several files, a patch, delete, rename, another default branch | Refused |
| Tags by git (light and annotated), by the API, by a release | Refused |
| Publish a draft of a release with a new tag | Status 500, and no tag |
| Change the rules, people, keys, webhooks, secrets or variables | Refused |

As a control, the same account did merge, push to `main` and push a tag in a repository without rules. So the rules are what holds.

Two more rules worked for the owner too: a branch behind `main` and a change of a file in the list could not be merged. **With a rule that also holds for administrators, nobody can merge a change of a file in the list, the owner included**, as [ADR-0016](../adr/0016-protected-paths-and-dogfooding-rules.md) says of staging. In a product, the owner has to change the rule first.

## How tada can see who may write, and the rules

### With its own account

| Question | Answer |
| --- | --- |
| May I push to `main` or merge? | `GET /branches/main` has `user_can_push` and `user_can_merge`. They changed as expected with each setting of the rule that was tried. Three of them were compared with a real merge |
| Could I change the rules? | `permissions.admin` of the repository |
| Are the tags protected? | Not shown |
| Must a branch be up to date, and which files are protected? | Not shown |
| Who may write? | Not shown reliably, see below |

**The list of people who can be assigned is no list of who may write.** Forgejo describes it so, and it was right for the repository of a user. In an organisation it also had two people who may only read the code. tada must not use it, because a comment of such a person would start work.

### With a second account that only reads

The account is administrator of the repositories where tada works, and of nothing else. Its token has only the scope `read:repository`.

- It read the rules of branches and tags, and the true right of each person, also in an organisation.
- It could not change a rule, write a file, merge or push. Forgejo refuses each because of the scope.
- It could not read secrets, variables or the token that registers a runner.

Its limits:

- **It can read webhooks with their authorization header.** Who has such a header in a product has to know that.
- A token for chosen repositories cannot do this, because it has no right of an administrator. So the account must be administrator only where tada works.
- The password of the account could make a token that writes. Only the server administrator should have it.

### The accepted way

`integrations` gets both credentials. With its own, it asks whether tada can push or merge. With the one that reads, it asks for everything else. If one of them gets no answer, the minimum does not count as met.

The alternative was that [the check of the rules](../../cmd/protection/main.go) stores what it saw, and `integrations` reads that. Then the credential stays out of the service, but an answer is as old as the last check, and somebody who lost the right to write could still give tada work.

## CI

| Where the code of an agent runs | Secrets of the repository and its owner | What the token of the job could do |
| --- | --- | --- |
| On a branch in the product, workflow of `main` | **All** | Not tried separately |
| On a branch in the product, workflow of the branch itself | **All** | Not `main`, no tag, no merge. **It could write that a check passed** |
| In a pull request from a fork | **None.** Variables do reach it | The same, and it could write no check. It could write a comment |

- **A required check is no proof** when a workflow of the branch itself can run, because that can write the result.
- tada's token could push workflows. At GitHub, the app has no right to do that.
- A rule for `tada/**` with the folders of workflows as protected files did refuse them. But it also refused each new branch, because Forgejo compares one with nothing. Staging makes the branch before its rule, which needs an administrator.
- tada's account could start a workflow that has `workflow_dispatch`.

### Working from a fork

An account that may only read the product made a fork, pushed there and opened the pull request. One token for the two repositories was enough.

- It cannot merge or push in the product **even when no rule is there**, because it may not write.
- The workflows wait until a person approves them, once for each push or always for this account. Forgejo offers that on the page of the pull request, and its API describes no call for it.
- A check that needs a secret cannot pass.

**This study recommends the fork for Forgejo.** It needs the owner's yes together with 68.4 [Abilities and hard minimum].

## What Forgejo says about the work

| | What was seen |
| --- | --- |
| Failed checks | The name, `failure` and "Failing after 0s". No log and no annotation by the API, and the page of a private repository does not accept a token. So tada can say that a check failed, and not why |
| Name of a check | `/ fails (pull_request)` for a workflow without a name. The same job appears again for `push` |
| Address of a check | Without the host: `/owner/ci/actions/runs/2/jobs/1` |
| A run that waits for an approval | `pending`, "Blocked by required conditions" |
| Drafts | `WIP:` and `[WIP]` at the beginning of the title, and not `Draft:`. Nobody can merge one |
| Signed by the server | Only commits that Forgejo makes itself, such as a file by the API, and if the administrator gave it a key |
| Signed by tada | **A commit that tada signed with a GPG key of its account counts as verified.** The key can be registered by the API. An SSH key was not enough: registering it did not prove it |
| `require_signed_commits` | Holds: a branch with a commit that is not verified could not be merged |

The GPG key was registered with the password of the account. For the SSH key, the API refused a token. For the GPG key, a token was not tried.

## What the contract must allow for

1. **Two credentials for a host**, one that writes and one that only reads.
2. **"Not visible" as an answer of its own** for each rule, and never as "met".
3. **Who may write is a question to the provider**, and no list that the core makes.
4. **The branch of a pull request can be in another repository**, when tada works from a fork.
5. **Signing belongs to the provider.** GitHub makes the commit again. At Forgejo, tada would sign before it pushes, with a key that it has to keep.
6. **A check can have no reason**, and can wait for a person. Waiting is no failure.
7. **The provider says whether a branch can bring its own workflows**, because then a check that passed proves less.
8. **The mark of a draft belongs to the provider.**

## Not tried

- Gitea, and a Forgejo with other settings of the server than the defaults.
- The code of tada against such a Forgejo. That is 68.5 [Forgejo provider].
- Whether a site administrator should count as somebody who may write. One without a right of their own was `owner` in the answer about rights, and was missing in the list of people who can be assigned.
