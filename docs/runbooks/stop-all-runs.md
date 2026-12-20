# Stop all runs on the server

For tada (Think, Architect, Develop, Assure): how an administrator stops every run when nobody can log in, because GitHub, Dex or `api` does not work ([ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md#people)). It needs access to the server and no login in tada. There is no second way to *approve*.

In a cluster:

```bash
kubectl --namespace tada exec deployment/orchestrator-worker -- orchestrator-worker stop-all-runs "your name, and why"
```

In the local stack:

```bash
docker compose --file dev/compose/compose.yaml --profile core --profile app exec orchestrator-worker /tmp/air/service stop-all-runs "your name, and why"
```

It prints the id of each run that it stopped. When `orchestrator-worker` itself does not run, start the same command in a new container of the same image: it needs only `DATABASE_URL`.

## What it does

| | When |
| --- | --- |
| Every run that has not ended, also one that waits, gets the status `stopped`, with your text as the reason. Its running step too | At once |
| The audit log gets one event `run.stopped` for each. It has no person, because nobody logged in: that is why your name belongs in the text | At once |
| `model-gateway` refuses further calls | With the next call. A call that is under way is finished and paid |
| The Forgejo user of the run is blocked | Within about 30 seconds, if `orchestrator-worker` runs |
| The sandbox of the run is removed, and with it work that was not pushed | Within about a minute, if `orchestrator-worker` runs |

**It does not prevent new runs.** Somebody who is logged in can start one right after it. To prevent that too, stop `api`.

`make bugfix-test RUN=TestStop` tests it with an agent that works. TASK-12.14 [Limits and stuck runs] tests it for all stop switches.
