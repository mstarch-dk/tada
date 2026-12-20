# Recorded histories

Histories of real runs, with which `TestReplay` checks that a changed workflow still understands runs that began before the change. They come from the fixture `go-stockroom` and a fake agent, so they have no secrets and no text of a person.

| File | What happened |
| --- | --- |
| `v1-fix.json` | The first try was good |
| `v1-second-try.json` | The gates refused the first try |
| `v1-never-good.json` | All tries failed, and a person got the run |

Keep the old files. After a change of the order, add new ones with the next number:

```bash
make bugfix-test RUN=TestHistory HISTORIES=$PWD/internal/bugfix/testdata HISTORY_VERSION=v2
```
