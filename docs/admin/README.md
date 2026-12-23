# Contents for administrators

For everybody who runs tada (Think, Architect, Develop, Assure) for others. There are two kinds of rights, and one person can have both:

- **The role `admin` in tada** gives people roles, resumes after a pause, approves tools, and sets the models.
- **A server administrator** has access to the machines, the secrets and the database.

*Guides for access, connecting a repository, the routine work and all alerts are being written (TASK-35.3 [Guide for administrators]). Some runbooks still say "operator" for the server administrator.*

## Understand

1. [What tada is](../introduction.md): how the work goes, and what works today
2. [What runs where](../architecture/overview.md#the-platform): the platform in one picture
3. [Deployment](../architecture/deployment.md): which machine holds what, and what can reach it
4. [The pilot](../../deploy/pilot/README.md): its files, its rules, and what is still open

## Set up

1. [Order and set up the two servers](../runbooks/set-up-pilot.md): costs, accounts, keys, and the proof
2. [Make tada's GitHub App](../runbooks/github-app.md): the only credential for GitHub
3. [Certificates for Temporal](../runbooks/change-temporal-certificates.md#make-them)
4. [Settings of each environment](../environments.md): what differs between compose, kind and a cluster
5. [Helm charts](../../deploy/helm/README.md): for a cluster. There is no staging or production cluster yet

## Give access

1. [People and roles](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md#people): how login and roles work. `tada people`, `tada role grant` and `tada role revoke` change them
2. [Assistants](../assistants.md): what the token of an assistant may do, and how it ends

## Connect a repository

1. [Add its environment, and read the report](../../internal/environment/README.md#add-a-repository)
2. [Who may see its code](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md): the data level
3. [Protected paths](../../internal/protection/README.md): set and compare the rules on Forgejo and GitHub
4. [Approve the tools for agents](../../internal/backlogtools/README.md#a-new-environment)
5. [Set the models](../dev-setup.md#set-the-models): one for each role, and another for a repository if needed
6. [Let tada start released items by itself](../runbooks/stop-runs.md#let-tada-start-released-items)

## Do regularly

1. [The weekly round](../supply-chain.md#the-weekly-round): vulnerabilities and updates
2. [Update the servers](../runbooks/update-pilot.md): once a week, after the round
3. [Check the audit log](../runbooks/check-audit-log.md)
4. [Try the restore](../runbooks/restore-pilot.md#try-it-twice-a-year): twice a year

## Change something

1. [A secret of the pilot](../runbooks/change-pilot-secrets.md)
2. [The key for run tokens](../runbooks/change-run-token-key.md)
3. [The key of the GitHub App](../runbooks/github-app.md#change-the-key)
4. [Certificates for Temporal](../runbooks/change-temporal-certificates.md#renew-them)
5. [Definitions of agents, pipelines and gates](../runbooks/platform-config.md): release a version, or change the key
6. [How long data is kept, and who may read it](../runbooks/recorded-data.md#change-a-period-or-the-role)
7. [A limit](../runbooks/stop-runs.md#change-a-limit); [all limits](../limits/README.md) says which one counts

## When something is wrong

| What | Go to |
| --- | --- |
| **Runs have to stop now** | [Stop everything](../runbooks/stop-runs.md), also [when the command does not work](../runbooks/stop-runs.md#when-even-the-command-does-not-work) |
| A run waits, failed or was cut | [From a symptom to the limit](../limits/README.md#from-a-symptom-to-the-limit) |
| tada paused a repository | [Why, and how to resume](../runbooks/stop-runs.md#when-tada-paused-a-repository-itself) |
| An update failed, or tada does not start | [When something is wrong](../runbooks/update-pilot.md#when-something-is-wrong) |
| The platform server is lost | [Restore it](../runbooks/restore-pilot.md) |
| Staging is damaged | [Repair it](../runbooks/repair-staging.md) |
| `ProtectionDiffers`, `RulesetChanged` or `ProtectionUnknown` | [The rules of a git host differ](../runbooks/protected-paths.md) |
| `GitHubUnusable` or `GitHubUnknown` | [GitHub does not accept tada](../runbooks/github-app.md#when-githubunusable-or-githubunknown-fires) |
| `AuditLogNotCopied` or `AuditLogUnknown` | [Check the audit log](../runbooks/check-audit-log.md) |
| Another alert | It has no instructions yet. Its text in [alerts.yaml](../../deploy/pilot/platform/config/alerts.yaml) says what it means |
| A secret was recorded | [Remove it](../runbooks/recorded-data.md#a-secret-was-recorded) |
| A key was stolen | [Run tokens](../runbooks/change-run-token-key.md#if-the-key-was-stolen), [GitHub App](../runbooks/github-app.md#if-the-key-was-stolen), [definitions](../runbooks/platform-config.md#the-key-was-stolen), [other secrets](../runbooks/change-pilot-secrets.md) |
