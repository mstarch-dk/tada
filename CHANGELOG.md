# Changelog

Changes of tada (Think, Architect, Develop, Assure) that its users notice, newest first. There is no release yet. What was built before this file began is in the [git history](https://github.com/mstarch-dk/tada/commits/main), and what works today in [the introduction](docs/introduction.md#what-works-today).

## Unreleased

- Whoever approves a change sees which checks GitHub demands before a merge and tada does not do, such as a minimum of coverage: on the page, in `tada review` and on the pull request. The readiness report of a repository lists them.
- When tada works on an item again, the agent gets how the last run ended, which checks failed, and the reason of the person who rejected the change. The page of the release shows this text.
- A change to a file that names packages of a language that tada cannot read, such as C#, Rust, PHP, Ruby, Java, Swift, Dart or Elixir, no longer passes without a word: the gate `dependencies` fails and names the file. Agents may no longer change `.editorconfig` and settings of .NET that decide which packages, tests and analyzers count.
- The page of a run begins with what the run needs and with the decision. What to look at first is one list, and the rest is folded, with its result in one line. Texts of agents and the pull request are formatted.
- The page **Limits** shows the limits of runs. An administrator changes four of them there: the cost of a day and of planning, the runs at once, and the open changes of a repository.
- tada asks before it stores a text in which you typed a secret of a known form, on the pages and on the command line. An assistant cannot confirm it. Scripts repeat the command with `TADA_CONFIRM_SECRET`.
- tada has a licence: the [Functional Source License 1.1 with Apache 2.0 as future licence](LICENSE.md) (FSL-1.1-ALv2). Before, all rights were reserved.
- Contributions are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) says how.
