# Let a repository work without an approval

tada (Think, Architect, Develop, Assure) opens a pull request only after a person approved the change in tada. The owner can allow a repository to work without that, for example at night. A person still merges every pull request on GitHub ([ADR-0040](../adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).

**With the permission, the [mode](../guide/runs.md#where-a-run-waits-for-you) of each run decides.** In `auto` and `plan`, its change becomes a pull request by itself. In `manual`, it waits for an approval as before. `auto` is the default of every repository. To have approvals as a rule and choose the others for single items, set another default:

```bash
tada item settings --repo <owner/name> --default-mode manual
```

Without the permission, all three modes work too, and every change waits for an approval at the end.

## What must hold

tada looks at GitHub every five minutes, also in repositories without the permission. `tada unattended` shows for each one what is missing.

| Condition | How tada knows |
| --- | --- |
| **Agent code in CI reaches nothing.** No workflow that a branch or pull request of tada can start names a secret or may write | It reads the workflows on `main`. One that starts only on `main`, on a tag, by hand or by the clock does not count |
| **The rules at GitHub are complete,** so tada's app cannot merge or push a tag | It compares them with [the list](../../internal/protection/README.md#the-rules-on-github). The repository needs a file in `definitions/products` |
| **In a public repository, agents get only public items** | It does this by itself, from the moment of the permission |
| **Only administrators have an exception from the rules** | **You look:** *Settings → Rules → Rulesets* on GitHub |
| **The token of GitHub Actions may only read by default** | **You look:** *Settings → Actions → General → Workflow permissions* |

**If tada does not understand a workflow or a trigger, it counts as reachable.** The repository of tada itself is always refused. A line that begins with `not checked` is something that tada cannot see on this product host. It counts as missing.

### Where tada delivers nothing at all

Some of these rules are a **hard minimum**: tada's own account must not be able to merge, push to `main` or push tags ([ADR-0054](../adr/0054-a-core-that-names-no-product-host-and-a-provider-for-each.md)). Without them, or if tada cannot see them, **nothing goes to the product, also not with an approval**. This counts in every mode, and for repositories without the permission too. `tada unattended` says `REFUSED` and why.

- **On GitHub,** two rulesets do it: `tada: only people change main` and `tada: only people push tags`. tada looks at what the rulesets do, so they can have other names. Those of an organisation do not count.
- **Repair it on the product host.** Waiting changes go on by themselves after the next look, at most five minutes later.
- **What is open stays open,** and you can merge or close it. tada adds nothing to it meanwhile: no answer to a comment, and no newest `main`.
- **If the product host does not answer,** tada waits too, until a look has seen everything again.
- The audit log has each change of it as `repository.minimum_changed`.

`tada unattended` also shows lines with `for information`, such as commits that are not signed. They change nothing.

## Allow it

You need the role `admin`. Look at the two places on GitHub, then:

```bash
tada unattended allow --exceptions-checked --token-checked <owner/name> "why"
```

**Before you do this for a public repository,** mark the items that agents may read. All others are out of their sight from then on, also finished ones, and released items without the mark do not begin. `tada unattended` counts those.

## What then happens

- **tada opens the pull request by itself,** usually within a minute after the run. It says that nobody has looked at the change in tada. You merge or close it on GitHub, and that is the decision.
- **The gates ask for as much as before.** A run without a real model never gets there.
- **What needs attention stands first** on the pull request, also [texts of agents](../guide/decide.md#what-stands-first-on-the-pull-request). In a public repository everybody can read these.
- **A change that tada could not finish becomes a draft,** if it is safe to show: the gates `changed_files`, `secrets` and `dependencies` passed for exactly this change. [What to do with it](../guide/decide.md#a-draft-on-github). Otherwise nothing of it gets to GitHub. A private repository without a paid plan has no drafts on GitHub, so there such a change goes to a person too.
- **At most ten pull requests are open,** unless an administrator sets [another limit](../runbooks/stop-runs.md#change-a-limit), drafts included, and they stand in the [prepared row](../architecture/promotion.md#the-prepared-row) in their order.
- **Comments start work too.** What somebody who may push there [writes on the pull request](../guide/decide.md#ask-for-a-change), or a check that fails, makes tada change it again without an approval, at most five times. So the right to push at GitHub is also the right to steer tada there: look who has it.
- **The merge passes the closing note of the agent on to later agents,** as a claim that nobody has checked. The pull request shows it in full, so [read it before you merge](../guide/decide.md#the-closing-note-goes-on-to-later-agents). An approver can hide a note with `tada note hide`, and a revert hides it too. In a public repository, only notes of items that are marked as public are shown and passed on. Notes of changes that were merged before tada showed them stay hidden.
- **To end a change in tada,** reject it as always. tada closes its pull request.

**The change waits for your approval instead,** and `tada review` and the page of the run say why, if:

- the permission has ended or does not count at the moment;
- the run was started before you gave the permission;
- the item is not marked as public any more, in a public repository;
- the change has a file that tada cannot show as text;
- it changes or deletes a test file in a language in which tada [cannot tell tests apart](../languages.md#capabilities), whatever a reviewer says. Repositories with such tests wait for you more often;
- no reviewer has looked at the change, and it alters a test that existed, or a gate warned;
- somebody chose the [review policy](../guide/runs.md#choose-who-reviews-the-change) `by_hand` for it.

## Mark an item as public

A person with the role `approver` does it, on the page of the item under *Edit*, or with:

```bash
tada item edit --public <number>...
```

- **Read it first:** title, text, criteria, notes, summary, labels, questions with their answers, and the requests that it waits for. An agent can put any of that on GitHub.
- **The mark ends** when somebody without that role, an assistant or an agent changes one of these texts. Read the item again, and mark it again.
- **The epic and the items that it waited for** need their own mark. Without it, the agent does not learn that they exist.

## When it stops counting

The permission stays, but the repository needs approvals again, and `tada status` says `MANUAL` and why:

| Why | What to do |
| --- | --- |
| A condition is lost | Repair it on GitHub. The permission counts again after the next look |
| tada has not seen GitHub for 30 minutes | Look at the log of `integrations` |
| Somebody changed the rules on `main` | Look at the exceptions, and allow it again |
| The repository was private and is public now | Mark items, and allow it again |

Agents get only public items as long as the permission is there, also while it does not count. When it counts again, waiting changes go on by themselves, unless you allowed it anew: then runs from before need an approval.

## End it

An operator can do this:

```bash
tada unattended end <owner/name> "why"
```

**Pull requests that are open stay open,** and you decide about them on GitHub. One that was not open yet comes back and waits for your approval.

The audit log records each step as `unattended.allowed`, `unattended.ended` and `unattended.conditions_changed`, and a change that came back as `promotion.needs_approval`.
