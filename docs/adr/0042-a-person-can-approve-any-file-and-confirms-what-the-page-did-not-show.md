# ADR-0042: A person can approve any file and confirms what the page did not show

- **Status:** Proposed
- **Date:** 2026-12-23
- **Deciders:** Martin Starch, by merging it

## Context

Until now a person could approve a change only if its whole difference was text of at most 1 MB. The gates let far more through, so a run could be paid for and then be worth nothing, and the agent never heard of it (TASK-33.2 [Changes nobody can approve]).

tada is a product for any type of project. A game has textures and sound, a data project has samples and models, an app has icons and fonts, and an ordinary change of a dependency can make a lock file of more than 1 MB. None of this is a mistake of the agent.

But the old rule also protected something. git shows nothing of a file with one zero byte, so an agent could hide a script (threat [T26](../threat-model.md#t26-careless-or-deceived-approval)).

## Decision

**The type of a file is never a reason to refuse a change. The person sees everything that tada can show, sees named what it cannot show, and confirms that to approve.**

1. **One rule for the size, applied early:** at most 2000 files, 10 MB for each and 32 MB together. The commit of a try and the gate `changed_files` use the same code, and the agent can try again. The approval has no limit of its own that refuses. A test proves that what passes the rule can be approved.
2. **tada decides itself what is text,** and not git. A file that people can mostly read, or that begins with `#!`, is shown, with its odd bytes written out.
3. **The page shows up to 1 MB of differences, the shortest first,** so that one long generated file hides no other.
4. **For every other new or changed file, the person gets** the path, what its first bytes look like, the sizes before and after, and whether it can run. A deleted file needs no confirmation.
5. **`tada file` saves such a file,** or its difference if that is only too long. The copy cannot run and replaces nothing. The page has no download: that would come from the address of tada (threat [T12](../threat-model.md#t12-output-of-an-agent-attacks-the-reader)).
6. **An approval contains the number of these files,** and the server refuses another number. The audit log has it, and the pull request says that not everything was shown.
7. **A change whose patch is above 20 MB still ends the run,** and a person takes over. tada keeps the patch without the largest files, and names those. The agent gets no other try, because its sandbox is gone and the patch is not the whole work.

## Consequences

- **An approval can now cover content that nobody looked at.** Before, that was impossible. The confirmation makes it visible and does not prevent it.
- **Changes from before this decision** that were not shown as a whole stay impossible to approve. They need a new run.
- A person who uses only the page must install the command line to look at such a file.
- For a changed file that is not text, tada stores only the new version. The old one is in the product.
- Diagrams that change: [promotion.md](../architecture/promotion.md) and [agent-run.md](../architecture/agent-run.md).

*Note 2026-12-25: the approval also confirms the number of acceptance criteria that no test shows (TASK-21.16 [Acceptance traceability]), in the same way as the files here.*

## Alternatives considered

- **Only text, refused early by a gate.** The simplest, and the agent would know at once. But whole types of projects could not use tada, for a reason that has nothing to do with the quality of the change.
- **A list of types that are allowed, such as images.** Each project needs another list, and the first bytes of a file can lie.
- **Show images on the page.** Useful, and possible later without a change of this rule. It needs a separate origin for content of an agent.
- **No confirmation, only a remark.** Then a hidden file is easy to overlook.
- **A setting for each repository that refuses types.** Nobody needs it yet. The lists of refused files can already do it by the name.

## Revisit trigger

A defect that reached a product in a file that was confirmed and not looked at, or a repository in which most changes need the confirmation.
