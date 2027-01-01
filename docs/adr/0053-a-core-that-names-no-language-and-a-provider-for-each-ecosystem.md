# ADR-0053: A core that names no language, and a provider for each ecosystem

- **Status:** Accepted
- **Date:** 2026-12-30
- **Changed:** 2026-12-31, TASK-63.7, TASK-63.8; 2027-01-01, TASK-63.12
- **Deciders:** Martin Starch

## Context

tada (Think, Architect, Develop, Assure) works on any kind of project. To judge a change, it must know things about a language: where packages are named, how a test report looks, which files can change what a gate runs. If this knowledge is spread over the gates, a new language means finding every place, and one that is forgotten is a gap that nobody sees. [The study](../research/language-providers.md) found such gaps.

## Decision

**Three layers: a core that names no language, a language provider for each ecosystem, and the environment of each repository. A provider is Go code, compiled into tada.**

| Layer | Knows | Changes when |
| --- | --- | --- |
| **Core** | Runs, sandboxes, gates, the comparison of results, approvals | tada changes |
| **Provider,** in `internal/language` | Caches and offline settings, files that name packages, formats of reports, names of tests, and which files are risky, installed or generated | A language is added |
| **Environment,** in `definitions/environments` | Toolchains and their versions, system libraries, commands, services, limits, and what the required checks of the git host do beyond the commands | A repository is added |

1. **A provider does not build, lint or test.** These commands differ between two repositories in the same language, so they are in the environment. The provider makes them work in a sandbox, and reads what they leave.
2. **All providers count in every repository.** tada does not guess the language, so no file escapes because a language was not declared. Which languages a repository has is only shown to people, and no gate asks for it.
3. **A provider advertises its capabilities in one standard form.** The core has the list, some with levels, and works out what a provider has from what it implements. Gates decide by the level, and people see it for each repository and with the change.
4. **A capability can be missing, and the result says so.** What no provider can read fails, waits for a person, or is named as not checked. It is never just green. An ecosystem that tada only recognises is a provider with lists and no reader.
5. **A provider judges agents,** so it is a protected path, like the gates.
6. **What tada refuses or protects is decided in `definitions`.** A provider says how that looks in its language. The protected paths stay one file, because the rules on the git hosts are made from it. A test fails if a provider names a file that is missing there.
7. **A test keeps the core clean.** It takes its words from the providers, so a new one makes it stricter by itself.

[The page for developers](../languages.md) says how to add a language.

## Consequences

- **A language is added in one place,** and the missing abilities can follow later.
- **A new language needs a new version of tada,** and a review by a person.
- **A list of one language can hit a file of another,** because all of them count. That stops or names too much rather than too little.
- **Settings of all providers are in every sandbox,** also where nothing uses them.

## Alternatives considered

- **Providers as programs or containers of others.** A new border of trust around code that decides whether a gate passes, for one user.
- **Providers as data only.** Reading lock files, reports and tests needs code.
- **Letting gates decide by the languages found in a repository.** A person describes the environment anyway, and a wrong guess would open a gap.
- **Only the providers that an environment names.** Fewer false hits, but a file in a language that nobody named would pass unseen.

## Revisit trigger

- Somebody outside tada needs to add a language.
- Lists of one language often stop good changes in another.
