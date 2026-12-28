# What tada is

**tada (Think, Architect, Develop, Assure) lets AI agents do software work that you describe, checks the result, and brings you a change that you can decide about.** You keep one backlog for your product, and say what tada may do. It works in the background. Nothing gets into your product unless a person merges it.

## How the work goes

[![The way from an idea through the backlog, the release, the work of tada and the approval to the merge, with each place where a person decides](architecture/flow.svg)](architecture/flow.svg)

1. **Ideas become items.** You write an item in your own words, your assistant writes one for you, or an agent cuts a longer specification into drafts. An item says what is wanted and how to see that it is done. Nothing starts from an item alone.
2. **A person releases items to tada.** Only then may tada begin. It asks what it can foresee before you leave.
3. **An agent works in a sandbox:** a closed place without a way to GitHub and without credentials of yours. When it needs a decision, it stops and asks.
4. **Gates check the change.** They build it, run old and new tests, and look for secrets and forbidden files. A failed check goes back to the agent, which has three tries. After that, a person can accept some of them with a reason.
5. **A person approves the change,** and sees what it does, what was checked, and what was not.
6. **A person merges the pull request on GitHub.** tada cannot.

## Who does what

| | Does | Role in tada |
| --- | --- | --- |
| **Product owner** | Decides what is built, in which order, and what is dropped | `operator` |
| **Operator** | Releases work, answers questions, follows progress | `operator` |
| **Approver** | Decides about a finished change | `approver` |
| **Developer** | Works on the same product, often with an assistant that shares the backlog | `operator` |
| **Administrator** | Gives access, connects repositories, sets limits | `admin` |
| **Server administrator** | Looks after the servers. This is access to machines, and not a role in tada | none |

Each role includes the ones before it: `viewer`, `operator`, `approver`, `admin`. One person can be all of them. Then tada marks an approval as an exception when the same person started or steered the run.

## What tada does not do

- **It does not merge, release or deploy.** Its job ends at the merged pull request ([ADR-0018](adr/0018-tada-ends-at-the-merged-product-pull-request.md)).
- **It refuses work that its checks cannot judge:** database migrations, infrastructure, changes across several repositories, layout that must be judged by eye, and security-sensitive code such as logins ([the full list](adr/0006-supported-and-refused-task-types-for-the-mvp.md#refused)). A person does these, and they can have their place in the backlog.
- **It does not start from an empty repository.** The product needs tests that pass.
- **It does not promise a right change.** In a trial without tada, 3 of 12 patches of an agent gave wrong results although all tests passed ([baseline](research/success-criteria.md#what-the-baseline-says)). A second agent that looks for such faults is built, and no pipeline uses it yet. So read a change before you approve it.

## What works today

*As of 2026-12-28. [User stories](user-stories.md#the-stories) has the state of each part.*

| | |
| --- | --- |
| **Works in the local stack** | The backlog with its pages and command line, plans from a specification, runs that fix bugs, gates, approval, and assistants |
| **Works for bugs only** | Only bug fixes can go to GitHub. The [general pipeline](guide/runs.md#which-pipeline) for small features, tests and refactorings is built up to the approval, but may use a real model only in a repository [that the owner names](admin/repositories.md#a-real-model-in-the-general-pipeline). None is named yet |
| **Runs on two servers, the pilot** | The platform with its pages, the service that opens pull requests, and the sandboxes. No change of a real product so far. Tools for agents are there, tried once, and blocked until the owner lets agents have them |

## Go on

- You want software built: [contents for users](guide/README.md)
- You run tada for others: [contents for administrators](admin/README.md)
- You want to see how it is built: [four posters](architecture/overview.md)
- You want to know why it is built this way: [plan](../plans/01-platform-plan-v3.md) and [decisions](adr/README.md)
