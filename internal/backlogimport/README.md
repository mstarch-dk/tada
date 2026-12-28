# internal/backlogimport

Brings a backlog of Backlog.md into the shared backlog of tada (Think, Architect, Develop, Assure), and out again as files that Backlog.md reads, as decided in [ADR-0038](../../docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md).

| Command | What it does | Who |
| --- | --- | --- |
| `tada backlog import --trial <directory>` | Says what an import would store, and every value that has no place. Writes nothing and asks no server | everybody |
| `tada backlog import --accept-losses <number> <directory>` | Stores everything, or nothing if anything is wrong. The number is that of the trial run; without losses, leave it out | a person with the role `admin`, because it sets numbers, dates and names |
| `tada backlog export <new directory>` | Writes the whole backlog as files | a person with the role `operator` |

**The assistant of a person and a run are refused for both,** because the files can publish text of agents ([T12](../../docs/threat-model.md#t12-output-of-an-agent-attacks-the-reader)). The audit log has `backlog.imported` and `backlog.exported`. Reading a project needs the command `backlog`; an export does not.

- **Nothing is released by an import.**
- **A second import of the same project changes nothing.** If an item was changed or deleted in tada since, or if the project is another one now, it is refused as a whole and names up to 20 reasons. tada does not merge two backlogs. A milestone may have got its description meanwhile.
- **A project with a secret in it is stored only after the person confirms it,** once for the whole project ([how](../../docs/guide/commands.md#if-a-text-has-a-secret-in-it)). The trial run names the places.
- **An export is a copy.** tada does not follow changes in it. It is what to read when the server is down, so make one from time to time and keep it where only you can read it.

In a git checkout, Backlog.md mixes in what other branches and worktrees have, also when it is not committed. For exactly one commit, unpack it outside git and try that directory:

```bash
mkdir /tmp/one-commit && git archive main backlog | tar -x -C /tmp/one-commit
```

| Function | What it does |
| --- | --- |
| `Read` | Gets a project through the JSON of Backlog.md. **Another version, or a field that is unknown or missing, stops it** |
| `Map` | Says how tada would store it, and what would be lost. A value without a place is left out and never shortened |
| `Import` | Stores it with `Write`, or finds out that it is there already |
| `Unmap` | The way back of `Map`: what is stored, in the terms of Backlog.md |
| `Files` | Writes that as the files of a project, and names what is missing or not exactly the same |
| `Save` | Puts the files below a new directory, and refuses a path that leads out of it |
| `API` | The service `BacklogFilesService`, for both commands |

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

It cannot name what Backlog.md leaves out of its JSON: other fields and sections in a file, and its own `field_updated_at`, which has the time of the last change by field.

## Import, export and import again

**The backlog of tada comes back exactly,** tried on 2026-12-23 with the commit 2c9c4e9 and Backlog.md 2.0.5: for all 132 tasks, the whole JSON of `backlog task view` is the same, with the names of the files and the order of the lists. Importing the export gives the same files again.

These differences are outside the JSON of the tasks. The owner accepted them for the backlog of tada on 2026-12-23:

| | What happens |
| --- | --- |
| Descriptions of the milestones | An import does not get them. The owner copies the three of tada by hand (decided on 2026-12-23). After that, an export has them |
| `field_updated_at` in the files | It is gone |
| `config.yml` | It is a new one: the prefix, the states and the definition of done are kept, and the other settings are those that Backlog.md begins with. It does not look at other branches |

Other projects can have these differences too. `testdata/project` has each of the first three:

| In Backlog.md | After import and export |
| --- | --- |
| A finished task that was put away (`completed`) | It is a finished task on the board, and its parent lists it again |
| Decisions and documents | They are not there. Links to them stay, and Backlog.md says that the decision is missing. A question loses the link to its decision |
| The label `for-person` | It is the last label |
| A draft | It has only what the list of drafts shows, because the import gets no more |
| A task whose last change was in the second of its creation | It has no last change |
| Several entries of the history in one second | They can become one |

## What an export cannot say

Once people work with a backlog in tada, it has more than Backlog.md knows. The export writes this into `not-in-backlog-md.md`, next to `backlog/`, and the command says how many lines it has:

- **No field:** requests and their answers, the closing notes of agents, related items, where an item was discovered, the reason why it was declined, who has taken it, its release, and the source of its text.
- **Another form:** criteria are counted anew, without gaps. Items whose number has another prefix than most are in the files, but Backlog.md does not show them.
- **Text that Backlog.md would misread** gets a backslash, which Markdown does not show: its section markers, and in a comment a heading or a line `---`. A criterion with several lines becomes one line.

It does not list these: the history of other fields than state and criteria, and runs and pull requests. A draft of tada is a task with the status Draft, and `Needs Info` and `Needs Person` are states of their own; an import knows all three.

## Hostile text

Titles and texts are by strangers and agents. An export must not let them write elsewhere or change another field:

- **A path** has only the number, which the database checks, and from the title letters, digits, dots, `_` and `-`. `Save` opens the directory as a root, so that not even a hostile server or a link leads out of it, and never overwrites a file.
- **The header** has every value in quotes and on one line, so none can end the header or be another field.
- **The texts** have no marker of Backlog.md that is not from the export. Questions and answers are quoted, line by line.

`TestHostileTexts` puts about 90 such texts into every field and reads the result with the installed Backlog.md. `TestFiles` checks paths, headers and markers without it.

## Tests

`testdata/project` is a small project with every field, and `testdata/answers.json` what Backlog.md 2.0.5 says about it. If Backlog.md is installed, `TestRecording` compares both. After a change of the project:

```bash
go test ./internal/backlogimport -run TestRecording -update
```

`make backlog-test` imports the project into a throwaway Postgres, writes the JSON of Backlog.md from what is stored, and compares. If Backlog.md is installed, `TestRoundTrip` also exports it, reads the files, imports them into a second backlog, and compares every field. The same for a real project, which is only read:

```bash
GOFLAGS=-v make backlog-test RUN='TestImport$|TestRoundTrip' BACKLOG_PROJECT=/tmp/one-commit
```

It prints the fields that differ, with their tasks. CI and machines without Backlog.md skip these tests, so run them after a change of the export or of the version.
