# internal/backlogimport

Brings a backlog of Backlog.md into the shared backlog of tada (Think, Architect, Develop, Assure), as decided in [ADR-0038](../../docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md). **Only the trial run exists for users.** It writes nothing:

```bash
tada backlog import --trial <directory of the project>
```

It needs the command `backlog`, asks no server, and prints what an import would store and every value that has no place. It ends with an error if there is one.

In a git checkout, Backlog.md mixes in what other branches and worktrees have, also when it is not committed. For exactly one commit, unpack it outside git and try that directory:

```bash
mkdir /tmp/one-commit && git archive main backlog | tar -x -C /tmp/one-commit
```

| Function | What it does |
| --- | --- |
| `Read` | Gets a project through the JSON of Backlog.md. **Another version, or a field that is unknown or missing, stops it** |
| `Map` | Says how tada would store it, and what would be lost. A value without a place is left out and never shortened |
| `Write` | Stores it, in a transaction of the caller. Only tests use it until 29.11 [Export and move] |

## How values are mapped

- To Do is `ready`, In Progress `in_progress`, Done `done` and Draft `draft`. An archived task is `declined`, with its last status in the reason.
- **A finished task stays `done` after a clean-up,** although the JSON calls it archived. `declined` would block what waits for it.
- Names stay as text, also when a person in tada has the same one: a name in a file proves nothing. The reporter is in the history, as who created the item.
- The label `for-person` becomes the mark for that.
- One entry of the history of Backlog.md can become several, all with its time. It does not say who did something, so nobody is named.
- Nobody has taken an imported item, and nothing is released.

## What has no place

The trial run names these:

- **The JSON of Backlog.md does not have it:** the description of a milestone, the texts of a draft, the defaults of the definition of done. The import does not see whether a milestone has a description, so it names each one.
- **tada does not have it:** states, types and priorities of one's own, decisions and documents (only links to them), the link from a question to the decision that it became, and that a finished task was put away.
- **It does not fit:** too long texts, wrong dates, links to nothing, circles, numbers used twice.

It does not name these small differences, which an export will show:

- Assignees and dependencies have no order in tada.
- A task that was never changed gets its creation as the time of the last change.
- Backlog.md leaves out of its JSON what it does not know: other fields and sections in a file, and its own `field_updated_at`.

## Tests

`testdata/project` is a small project with every field, and `testdata/answers.json` what Backlog.md 2.0.5 says about it. If Backlog.md is installed, `TestRecording` compares both. After a change of the project:

```bash
go test ./internal/backlogimport -run TestRecording -update
```

`make backlog-test` imports the project into a throwaway Postgres, writes the JSON of Backlog.md from what is stored, and compares. The same for a real project, which is only read:

```bash
make backlog-test RUN=TestImport BACKLOG_PROJECT=/tmp/one-commit
```
