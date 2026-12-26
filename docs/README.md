# Documentation of tada (Think, Architect, Develop, Assure)

**Start here, and follow the way for what you want to do.** Each way has its own contents page, in the order in which to read. Nothing here has to be read from start to end.

| You | Start with | Then |
| --- | --- | --- |
| **are new to tada** | [What tada is](introduction.md) | One of the ways below |
| **want software built:** you describe work, release it, follow it, or decide about a change | [Contents for users](guide/README.md) | |
| **run tada for others:** you look after servers, access, repositories, updates and alerts | [Contents for administrators](admin/README.md) | |
| **change tada itself** | [Contents for developers](developers.md) | |
| **want to know whether it is safe** | [The security poster](architecture/overview.md#the-security) | [The way for security](#security) |

A word that you do not know is in the [glossary](glossary.md).

**Something does not work?**

- **An agent does harm now:** [stop everything](runbooks/stop-runs.md). The role operator is enough
- A run waits, failed or stopped: [from a symptom to the limit](limits/README.md#from-a-symptom-to-the-limit), and [when something waits](guide/runs.md#when-something-waits)
- A server, an alert or a key: [when something is wrong](admin/README.md#when-something-is-wrong)
- The local stack: [troubleshooting](dev-setup.md#troubleshooting)
- Something else: [where to ask](../SUPPORT.md)

## Security

1. [The barriers around an agent](architecture/overview.md#the-security): one picture
2. [Threat model](threat-model.md): data flows, each threat, what stops it, and what remains possible
3. [An agent run](architecture/agent-run.md): what an agent can reach, and which credentials it has
4. [Who may write where](architecture/promotion.md#who-may-write-where): the way of a change to the product
5. [Recorded data](adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md): what is kept, for how long, and who may read it
6. [Terms of the model providers](research/provider-terms.md): what happens to code that a model gets
7. [The review before the first real run](admin/security-review.md): which barriers were shown, and what is open
8. [Report a vulnerability](../SECURITY.md)

## Look something up

| | |
| --- | --- |
| [Architecture](architecture/README.md) | Diagrams of tada as it is today, and what is planned |
| [Limits](limits/README.md) | Every limit, which one counts, and how to find the one behind an error |
| [Decisions](adr/README.md) | Why tada is built as it is: the architecture decision records (ADRs) |
| [User stories](user-stories.md) | What a user wants from tada, and how far each wish is fulfilled |
| [Capabilities](capabilities/README.md) | What tada does well and badly, scored on twelve axes |
| [Success criteria](research/success-criteria.md) | How it is decided whether tada is worth its effort |
| [Changelog](../CHANGELOG.md) | What changed for users |
| [Licence](../LICENSE.md) | What you may do with tada. Work of others is in the [notices](../THIRD_PARTY_NOTICES.md) |
| [Plan](../plans/01-platform-plan-v3.md) | The design that tada is built from, with the roadmap |

## Read it as a site

**<https://mstarch-dk.github.io/tada/>** shows these pages as they are on `main`, with a navigation, a search and all diagrams. A change is there a few minutes after its merge ([how](checks.md#the-documentation-site)).

To see your own changes first, build the site on your machine:

```bash
make docs-site
```

Then open `dist/docs/index.html` in a browser. It needs no network. The first time takes half a minute and Docker, for the diagrams. The site shows the files as they are on your disk, and links to code lead to GitHub at your last commit.

## Keep it current

- **These pages are Markdown files in the repository,** and there is no other source. Change a guide in the same change as the thing that it describes.
- **A new file in `docs/`, and a new `README.md` elsewhere, needs a link** from one of the contents pages. In them, a heading is a group, and the order of the links is the order in which to read. The site takes its navigation from there.
- **One home for each fact.** A guide says what to do, and links to reference and decisions for the rest.
- **Say what is not there yet.** What works only in the local stack, or was never tried, has to say so.
- `make test` fails when a link or an anchor leads nowhere, or when a page cannot be reached from here. CI skips it when only documents changed, so run `make check` before you push.
