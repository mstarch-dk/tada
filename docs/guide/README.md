# Contents for users

For everybody who wants software built with tada (Think, Architect, Develop, Assure): product owners, operators, approvers, and developers with an assistant. You need no knowledge of how tada is built.

*A guide of its own is being written (TASK-35.2 [Guide for users]). Until then, some links lead to the development setup. Its commands start with `go run ./cmd/tada`; with the installed client, write `tada` instead, and leave out `--mode fake` and `--script`, which replace the model for tests.*

## Understand

1. [What tada is](../introduction.md): how the work goes, who does what, and what tada refuses
2. [Glossary](../glossary.md): what the words mean
3. [Which work tada takes](../adr/0006-supported-and-refused-task-types-for-the-mvp.md#decision): the types, the size limit, and what to do with the rest

## Begin

1. [Log in](../dev-setup.md#log-in): in the browser and with the command line. An administrator has to give you a role first
2. [Work with an assistant](../assistants.md): let Claude Code or another one use the backlog for you, without your session

## Describe work

1. [Use the backlog](../dev-setup.md#use-the-backlog): write, order, connect and decline items, on the pages or the command line
2. [Turn a specification into items](../dev-setup.md#plan-a-specification): an agent proposes an epic with drafts
3. [Change a plan](../dev-setup.md#change-a-plan): ask for another round, as often as needed, and approve it

## Let tada work

1. [Start and follow a run](../dev-setup.md#start-a-run): also send the agent a message, or interrupt it
2. [When a run begins](../architecture/pipeline.md#when-a-run-begins): what a release does, and why something waits
3. [Stop a run, a repository or everything](../runbooks/stop-runs.md)
4. [From a symptom to the limit](../limits/README.md#from-a-symptom-to-the-limit): why something stopped or is incomplete

## Decide

1. [The gates](../architecture/pipeline.md#gates-of-phase-1): what was checked before you see a change
2. [Show, approve or reject a change](../../internal/promotion/README.md): what an approval allows, and what can go wrong afterwards
3. [Read what an agent did](../runbooks/recorded-data.md#read-what-an-agent-did): the transcript, for 30 days

## Which role may do what

| You want to | Role |
| --- | --- |
| Read items, runs, results and evidence | `viewer` |
| Write items, release them, answer questions; start, steer and stop runs; read transcripts | `operator`, and for transcripts a higher one if the repository requires it |
| Approve or reject a change | `approver` |
| Resume after a pause, delete items, approve tools, [set the models](../dev-setup.md#set-the-models), give people roles | `admin` |

Each role includes the ones before it. `tada whoami` shows yours.
