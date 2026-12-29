# Contents for administrators

For everybody who runs tada (Think, Architect, Develop, Assure) for others. There are two kinds of rights, and one person can have both:

- **The role `admin` in tada** gives people roles, resumes after a pause, approves tools, sets the models, and changes four limits up to a ceiling.
- **A server administrator** has access to the machines, the secrets and the database.

## Understand

1. [What tada is](../introduction.md): how the work goes, and what works today
2. [What runs where](../architecture/overview.md#the-platform): the platform in one picture
3. [Deployment](../architecture/deployment.md): which machine holds what, and what can reach it
4. [The pilot](../../deploy/pilot/README.md): its files, its rules, and what is still open
5. [Security review before the first real run](security-review.md): what is safe to rely on, and the steps that only the owner can do

## Set up

1. [Order and set up the two servers](../runbooks/set-up-pilot.md): costs, accounts, keys, and the proof
2. [Make tada's GitHub App](../runbooks/github-app.md): the only credential for GitHub
3. [Certificates for Temporal](../runbooks/change-temporal-certificates.md#make-them)
4. [Settings of each environment](../environments.md): what differs between compose, kind and a cluster
5. [Helm charts](../../deploy/helm/README.md): for a cluster. There is no staging or production cluster yet

## Give access

1. [Give and take access](access.md): the first administrator, roles, and what to do when somebody leaves
2. [Assistants](../assistants.md): what the token of an assistant may do, and how it ends

## Connect a repository

1. [Connect a repository](repositories.md): the whole order, from "does it fit" to the first run
2. [Its environment and the report](../../internal/environment/README.md#add-a-repository)
3. [Protected paths](../../internal/protection/README.md): the rules on Forgejo and GitHub
4. [The tools for agents](../../internal/backlogtools/README.md#a-new-environment)
5. [Who may see its code](repositories.md#6-decide-who-may-see-its-code): the data level
6. [The models](models.md): one for each role, and another for a repository if needed
7. [Work without an approval](unattended.md): what must hold, and which items agents then get

## Do regularly

1. [Routine work](routine.md): each day, week and year, in short lists
2. [The weekly round](../supply-chain.md#the-weekly-round): vulnerabilities and updates
3. [Update the servers](../runbooks/update-pilot.md)
4. [Check the audit log](../runbooks/check-audit-log.md)
5. [Try the restore](../runbooks/restore-pilot.md#try-it-twice-a-year)

## Change something

1. [A secret of the pilot](../runbooks/change-pilot-secrets.md)
2. [The key for run tokens](../runbooks/change-run-token-key.md)
3. [The key of the GitHub App](../runbooks/github-app.md#change-the-key)
4. [Certificates for Temporal](../runbooks/change-temporal-certificates.md#renew-them)
5. [Definitions of agents, pipelines and gates](../runbooks/platform-config.md): release a version, or change the key
6. [How long data is kept, and who may read it](../runbooks/recorded-data.md#change-a-period-or-the-role)
7. [A limit](../runbooks/stop-runs.md#change-a-limit), four of them on the page **Limits**; [all limits](../limits/README.md) says which one counts

## When something is wrong

| What | Go to |
| --- | --- |
| **Runs have to stop now** | [Stop everything](../runbooks/stop-runs.md), also [when the command does not work](../runbooks/stop-runs.md#when-even-the-command-does-not-work) |
| A run waits, failed or was cut | [From a symptom to the limit](../limits/README.md#from-a-symptom-to-the-limit) |
| tada paused a repository | [Why, and how to resume](../runbooks/stop-runs.md#when-tada-paused-a-repository-itself) |
| An update failed, or tada does not start | [When something is wrong](../runbooks/update-pilot.md#when-something-is-wrong) |
| The platform server is lost | [Restore it](../runbooks/restore-pilot.md) |
| `tada status` says `HELD`, a change does not move on in its `row`, or the history of a product was rewritten | [Changes side by side](../runbooks/changes-side-by-side.md) |
| The rules of a git host differ | [Set them again](../runbooks/protected-paths.md) |
| Nobody can log in | [Access](access.md#when-nobody-can-log-in) |
| A mail with an alert came | [All alerts](alerts.md): what each means, how urgent it is, and what to do first |
| A secret was recorded | [Remove it](../runbooks/recorded-data.md#a-secret-was-recorded) |
| A key was stolen | [Run tokens](../runbooks/change-run-token-key.md#if-the-key-was-stolen), [GitHub App](../runbooks/github-app.md#if-the-key-was-stolen), [definitions](../runbooks/platform-config.md#the-key-was-stolen), [other secrets](../runbooks/change-pilot-secrets.md) |
