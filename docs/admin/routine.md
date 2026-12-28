# Routine work

What a server administrator of tada (Think, Architect, Develop, Assure) does regularly. The servers do much by themselves: a backup each night, copies of the audit log, checks of the rules on the git hosts, and [alerts](alerts.md) by mail.

**Nobody is told when a run needs a person, or when tada pauses a repository.** So somebody has to look.

## Each day with runs

- [ ] **Mails:** no alert is open.
- [ ] **Runs:** `tada status` shows nothing paused that should run ([when tada paused a repository itself](../runbooks/stop-runs.md#when-tada-paused-a-repository-itself)).
- [ ] **Decisions:** the page *Runs* or the backlog shows what waits for a person.

## Each week

- [ ] **[The weekly round](../supply-chain.md#the-weekly-round):** `make supply-chain` scans for vulnerabilities and proposes updates. `make check` fails when nobody did it for 14 days. Look also at the advisories of [silo](../supply-chain.md#flaws-that-no-scanner-knows) and [agentgateway](../supply-chain.md#agentgateway).
- [ ] **[Update both servers](../runbooks/update-pilot.md),** after the round and when no run is active. It takes 10 to 30 minutes, ends with the proof, and also sets the clock of the sandbox server.
- [ ] **Grafana:** all services are green, and disk and memory have room.
- [ ] **`tada failures`:** why runs failed, and `tada failures check` for those that a person should look at ([how](../guide/runs.md#why-runs-fail)).
- [ ] **What was spent** at the model providers fits what tada shows.

## Each month

There is no fixed duty. These are worth a look, and nothing reminds you of them:

- [ ] **[The audit log](../runbooks/check-audit-log.md)** equals its copy.
- [ ] **[Who has access](access.md):** `tada people`, the VPN, and the SSH keys.
- [ ] **`tada scoreboard`,** or the page *Models*: which models did good work, and what it cost ([how to read it](models.md#see-which-models-did-good-work)). Is another model better for a role?
- [ ] **`tada outcomes`:** were changes reverted? Is one check accepted again and again although it failed? Then its rule needs a look. The same counts for `reviewer:blocked`, `reviewer:missing` and `reviewer:second`, the words for a change without the yes of the reviewer.

## Twice a year

- [ ] **[Try the restore](../runbooks/restore-pilot.md#try-it-twice-a-year),** when no run is active, and write down the time. The first was on 2026-12-21.

## Once a year

- [ ] **[The key of the GitHub App](../runbooks/github-app.md#change-the-key).**
- [ ] **[The certificates for Temporal](../runbooks/change-pilot-secrets.md#certificates-for-temporal).** They last one year, and an alert comes three weeks before the end.

## When something happens

| Event | Do |
| --- | --- |
| Somebody leaves | [Take their access away](access.md#take-a-role-away) |
| A known, exploited vulnerability | [Act within 2 days](../supply-chain.md#when-the-scan-finds-something) |
| You changed something by hand on the platform server, or in the firewall at Hetzner | Run `pilot proof`. tada does not notice such a change |
| A server restarts with another kernel | Run `pilot proof`. No sandbox starts before |
| A task in the runbooks was done for the first time, or took much longer | Write it into the runbook, with the date |
