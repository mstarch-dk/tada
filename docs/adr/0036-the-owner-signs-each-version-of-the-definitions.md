# ADR-0036: The owner signs each version of the definitions

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** Martin Starch

## Context

Definitions decide what agents may do and how they are judged ([threat T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases)). [Plan v3, section 4](../../plans/01-platform-plan-v3.md#4-definition-layer) keeps them in the repository `platform-config`, and copies them into Postgres as signed versions that never change. It does not say who signs. [ADR-0020](0020-pin-images-by-digest-and-sign-them-when-a-cluster-can-check-it.md) postponed the signing of images, because the same machine would sign and check. That is a different question: here, a person decides and a server checks.

[ADR-0016](0016-protected-paths-and-dogfooding-rules.md) protects `main` of `platform-config` with rules of Forgejo: a pull request, the approval of the owner, and only the owner merges. These rules are not enough by themselves:

| Who is taken over | What they can do in spite of the rules of Forgejo |
| --- | --- |
| An agent, or `tada-bot` | Nothing: the rules hold |
| `orchestrator-worker` | It holds a token of an administrator of Forgejo, for the users of runs. So it can lift a rule, merge, and set the rule again |
| Any service with the database | Add rows to Postgres, without Forgejo |
| Forgejo itself | Everything in the repository |

So a signature must come from a key that none of them has.

## Decision

**The owner signs each version with their own SSH key, on their own machine. A version is a signed git tag in `platform-config`. tada has only the public key, and checks the signature when it copies a version and again each time it reads one.**

| Question | Answer |
| --- | --- |
| Who signs? | The owner. The signature is the approval that counts; the approval in Forgejo comes before it |
| With which key? | An SSH key only for this, of the type `ed25519-sk` on a security key if the owner has one, so that each signature needs a touch. Otherwise `ed25519` with a passphrase, and never in an agent for keys: a coding assistant on the same machine could use it there |
| What is signed? | A tag `v<number>` on a commit of `main`. Its text has the SHA-256 of all definitions, so the signature covers the content and not only git's SHA-1 |
| Where is the public key? | In a file that is deployed with tada; the setting `DEFINITION_SIGNERS` of `orchestrator-worker` names it. Not in Postgres, and not in `platform-config` |

### What the synchronisation checks

`orchestrator-worker` looks for new tags. It stores a version only if all of this holds:

1. The tag has a signature by a listed key that may sign this number.
2. The name in the signed text is that of the tag, so nobody can give an old signature a new number.
3. The commit is on `main`, so it passed the rules of Forgejo.
4. The content has the signed SHA-256.
5. The definitions are valid for this version of tada ([ADR-0030](0030-a-small-definition-language-of-four-kinds-and-seven-steps.md)).
6. The number does not exist yet. The same number with another content is refused and logged.

A service can add versions, and cannot change or delete one. **The highest number is the current version.** So nobody without the key can go back to an old version: the owner does that by signing its content with a new number.

**A version in Postgres that does not fit its signature stops every run,** also when it is an old one. Going on with another version could be what an attacker wants, so a person has to look.

### Commits need no signature

ADR-0016 also demands signed commits on `main` of `platform-config`. The owner dropped this on 2026-12-22, after a test: Forgejo then refuses every merge, also a fast-forward of signed commits, unless the server has a signing key of its own. Whoever takes over Forgejo could use that key. The signature on the version covers the content of every file, so nothing is lost.

### When the key changes or is lost

Each line of the file has a name, the numbers that the key may sign, and the key:

```text
martin 1-41 ssh-ed25519 AAAA...
martin 42- sk-ssh-ed25519@openssh.com AAAA...
```

| Event | What to do |
| --- | --- |
| A new key | End the old line at the last number, add a new one, and deploy tada. Old versions stay valid |
| The key is lost | The same. Until then, runs go on with the current version, and nobody can bring in a new one |
| The key is stolen | The same at once, with the last number that the owner signed. Compare the versions in Postgres with what you signed. If there is a false one, end the line before it: runs then stop until a person has deleted it in Postgres |

## Consequences

- **A version takes one more step:** merge, then sign with one command. A merge alone has no effect on runs.
- **A person must read what they sign.** `tada definitions sign` shows the difference from the version before. The steps are in [the runbook](../runbooks/platform-config.md).
- **A taken-over service can still do harm:** hold back a new version, or ignore the definitions altogether, because it runs the code that reads them. The signature only stops a false definition that a healthy service would use.
- **Who can deploy tada can change the list of keys.** That is the owner, who can also change the code.
- The owner is one person, so nobody else approves the owner's own changes. The same holds for tada's repository.
- New dependency: `golang.org/x/crypto/ssh`, to check SSH signatures without another program in the image.
- Moves to `platform-config` now: agents, pipelines, gates and prompts. Protected paths, environments and refused files follow when something reads them from there.
- **Runs do not take their definitions from these versions yet.** They use those in the binary of tada, and the manifest of a run names for each one its hash and the newest version with the same text.
- The local seed signs version 1 with a key without a passphrase, only for development.
- [promotion.md](../architecture/promotion.md#how-a-definition-gets-to-tada) has a new diagram.

## Alternatives considered

- **Forgejo signs each merge with a key of its own, and tada trusts what Forgejo calls verified.** No extra step. But whoever can merge gets the signature, and `orchestrator-worker` holds a token that can lift the rules. It stops only changes made directly in Postgres.
- **A service of tada signs after it has checked the approval, such as with cosign, as plan v3 says.** No extra step either. The key is then on the server, so whoever takes over that service signs what they want. A key service such as a KMS does not help: it signs for the same service. It becomes better when several people approve and no single one should hold a key.

## Revisit trigger

- A second person may approve definitions. Then decide whether one signature is enough.
- The extra step is skipped or forgotten more than twice.
- `orchestrator-worker` no longer holds a token of an administrator.
