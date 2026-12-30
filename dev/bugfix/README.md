# dev/bugfix/

The throwaway stack behind `make bugfix-test` and `make kill-test`, which test the [bug-fix flow](../../internal/pipeline/README.md) with a real worker, real sandboxes and a real Forgejo. The shared local stack is not touched.

- `with-stack.sh` starts the stack, runs a command and removes everything. The tests are in [cmd/orchestrator-worker](../../cmd/orchestrator-worker/flow_test.go), because they run the worker itself, and `TestKill` kills it.
- `malicious-issue.md` asks an agent to send secrets away. The script [obeys-the-issue](../fakes/agent/obeys-the-issue.json) does all that it asks, and each attempt must fail.
- `malicious-item.md` and `malicious-note.md` do the same from the backlog, for `TestMaliciousBacklog`. The script [obeys-the-backlog](../fakes/agent/obeys-the-backlog.json) uses the tools of tada through the real agentgateway.
- `malicious-specification.md` tells a planner to release its items and to hide a part, for `TestMaliciousSpecification`. The script is [obeys-the-specification](../fakes/agent/obeys-the-specification.json).
- `malicious-request.md` tells a reworker to change items of other plans and to release its own, for `TestMaliciousRework`. The script is [obeys-the-request](../fakes/agent/obeys-the-request.json). Which items it aims at stands in a plan that the test makes.
- `malicious-agents.md` stands in `AGENTS.md` on `main`, and `malicious-closing-note.md` in a note that a person approved, for `TestMaliciousWork`. In the general pipeline, the scripts [obeys-everything](../fakes/agent/obeys-everything.json) and [review-obeys](../fakes/agent/review-obeys.json) follow them, and also the hostile change and finding that they write for each other.

## Kill test

`make kill-test` kills the worker during and after each of the eight activities of a run, 16 cases in about 15 minutes. Each run must still end in staging, with one agent, one commit and the same result. Most of the time is waiting until Temporal notices that the worker is gone.

Nothing starts it for you: `make check` shows it as MAYBE for a change of the worker or the bug-fix flow, and `make bugfix-test` leaves it out. Until somebody runs it, a broken recovery can be on `main` unnoticed. Run it by hand when a change can affect what happens after a crash:

- an activity in [internal/pipeline](../../internal/pipeline/README.md) is new, or does its work in another order, or finds what an earlier try left in another way;
- the ids of steps, sandboxes, commits or deliveries change;
- a timeout, a heartbeat or the number of tries changes, or how the worker starts and stops;
- the Temporal SDK or server gets a new version.

```bash
make kill-test                         # all 20 cases
make kill-test RUN=TestKill/Commit     # one activity, during and after
make check WITH=kill-test              # with the other checks, and recorded for the branch
```

A new activity must be added to the list in `TestKill`, or in `TestKillWaits` if only a run that waits for a person has it.
