# Let a repository work without an approval

tada (Think, Architect, Develop, Assure) opens a pull request only after a person approved the change in tada. The owner can allow a repository to work without that, for example at night. A person still merges every pull request on GitHub ([ADR-0040](../adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).

**Not in use yet:** the permission, its conditions and the public items below are built. Every change still needs an approval, until the rest of TASK-30.2 is done.

## What must hold

tada looks at GitHub every five minutes, also in repositories without the permission. `tada unattended` shows for each one what is missing.

| Condition | How tada knows |
| --- | --- |
| **Agent code in CI reaches nothing.** No workflow that a branch or pull request of tada can start names a secret or may write | It reads the workflows on `main`. One that starts only on `main`, on a tag, by hand or by the clock does not count |
| **The rules at GitHub are complete,** so tada's app cannot merge or push a tag | It compares them with [the list](../../internal/protection/README.md#the-rules-on-github). The repository needs a file in `definitions/products` |
| **In a public repository, agents get only public items** | It does this by itself, from the moment of the permission |
| **Only administrators have an exception from the rules** | **You look:** *Settings → Rules → Rulesets* on GitHub |
| **The token of GitHub Actions may only read by default** | **You look:** *Settings → Actions → General → Workflow permissions* |

**If tada does not understand a workflow or a trigger, it counts as reachable.** The repository of tada itself is always refused.

## Allow it

You need the role `admin` and a login of the last hour. Look at the two places on GitHub, then:

```bash
tada unattended allow --exceptions-checked --token-checked <owner/name> "why"
```

**Before you do this for a public repository,** mark the items that agents may read. All others are out of their sight from then on, also finished ones, and released items without the mark do not begin. `tada unattended` counts those.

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

Agents get only public items as long as the permission is there, also while it does not count.

## End it

An operator can do this:

```bash
tada unattended end <owner/name> "why"
```

The audit log records each step as `unattended.allowed`, `unattended.ended` and `unattended.conditions_changed`.
