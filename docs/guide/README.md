# Contents for users

For everybody who wants software built with tada (Think, Architect, Develop, Assure): product owners, operators, approvers, and developers with an assistant. You need no knowledge of how tada is built.

**On the pilot, some things of this guide are not there yet** (2026-12-23):

| Missing there | So |
| --- | --- |
| The pages | Use the command line. You cannot release items, answer requests or approve plans. [Answer a run](runs.md#on-the-command-line) with `tada answer`. Start each item with [`tada start`](runs.md#start), and decide with `tada review` and `tada approve` |
| The service that opens pull requests | An approved change waits |

## Begin

1. [What tada is](../introduction.md): how the work goes, who does what, and what tada refuses
2. [Get started](getting-started.md): access, login, and the first item until its decision
3. [Glossary](../glossary.md): what the words mean

## Work with tada

1. [The backlog](backlog.md): good items, their order, plans by an agent, releases and requests
2. [Runs](runs.md): follow, steer and stop, and what to do when something waits or fails. In a hurry: [stop](runs.md#stop)
3. [Decide about a change](decide.md): what to look at, approve or reject, and what happens then
4. [Work with an assistant](../assistants.md): let Claude Code or another one use the backlog for you, tell you what waits for you, and give you the page where you decide, without your session

## Look something up

1. [All commands](commands.md), with the role that each needs
2. [Which work tada takes](../adr/0006-supported-and-refused-task-types-for-the-mvp.md#decision): the types, the size limit, and what to do with the rest
3. [From a symptom to the limit](../limits/README.md#from-a-symptom-to-the-limit): why something stopped or is incomplete
4. [The gates](../architecture/pipeline.md#gates-of-phase-1): what is checked before you see a change
5. [How far each part is](../user-stories.md#the-stories): what works, and what is planned

## Which role may do what

| You want to | Role |
| --- | --- |
| Read items, runs, results and evidence; have tokens for your assistants | `viewer` |
| Write items, release them, answer questions; start, steer and stop runs; read transcripts | `operator`, and for transcripts a higher one if the repository requires it |
| Approve or reject a change | `approver` |
| Resume after a pause, delete items, approve tools, [set the models](../admin/models.md), [allow work without an approval](../admin/unattended.md), give people roles | `admin` |

Each role includes the ones before it. `tada whoami` shows yours, and an administrator gives you another.
