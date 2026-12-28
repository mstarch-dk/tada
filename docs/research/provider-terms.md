# Provider terms and data handling

Evidence for TASK-1.21 and [ADR-0004](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md). All pages were read on 2026-12-18, those of Mistral on 2026-12-19 and of OpenScale on 2026-12-26, only from the providers themselves.

**This is an engineer's reading, not legal advice.** Terms change; check the linked page before relying on a clause. Clauses marked **✓** were checked a second time against the page. The others were read once.

## Summary

| | Anthropic API | Hetzner Inference API | OpenAI API | Google Gemini |
| --- | --- | --- | --- | --- |
| Automated agents | Allowed under the Usage Policy | Expressly allowed ✓ | No clause against it found | Allowed; you answer for what the agent does |
| Own gateway for own use | No clause against it found; reselling is forbidden ✓ | No clause against it found; transfer to third parties is forbidden ✓ | Allowed for own features; giving others direct access needs approval ✓ | Not addressed |
| Credential | API key | Inference token | API key | API key with billing, or Cloud credentials |
| Training on our data | No | No ✓ | No, unless we opt in | No on paid services; **yes on unpaid** outside the EEA, Switzerland and the UK |
| Storage by default | Up to 30 days ✓ | None ✓ | Up to 30 days ✓ | Developer API: 55 days ✓. Cloud: only on suspicion, up to 90 days ✓ |
| Zero retention | By agreement with sales ✓ | Default, for everyone ✓ | Needs approval ✓ | Developer API: not found. Cloud: by configuration and contract |
| Processing in the EU | **Not in the direct API** ✓. Yes through Amazon Bedrock or Google Cloud ✓ | **Always**, Germany and Finland ✓ | Yes, after contact with sales ✓ | Developer API: not found. Cloud: `eu` endpoint ✓ |

## Anthropic

[Commercial Terms](https://www.anthropic.com/legal/commercial-terms) (17 June 2025), [Usage Policy](https://www.anthropic.com/legal/aup) (8 December 2026), [Claude Code legal page](https://code.claude.com/docs/en/legal-and-compliance) (undated).

| Topic | What it says |
| --- | --- |
| Agents | "Agentic use cases must comply with the Usage Policy." (Usage Policy) |
| Competing products ✓ | No access "to build a competing product or service, including to train competing AI models or resell the Services except as expressly approved by Anthropic" (D.4) |
| Training ✓ | No use of outputs "to train an AI model" without authorization (Usage Policy) |
| Proxies ✓ | Not allowed: to "resell, proxy, or otherwise provide access to Claude through unauthorized means, including services that route requests through consumer subscriptions or misrepresent the product or client being used" (Usage Policy) |
| Subscription logins ✓ | Developers "should use API key authentication". Third parties may not route requests through Free, Pro, Max or Ultra credentials for their users, or store such credentials |
| Own API keys ✓ | Customers may configure keys for their "own authorized users", if the use is billed to the key owner and not resold |
| Claude Code inside a product ✓ | Needs the Commercial Terms, an unmodified binary, and no login method removed. End users must bring their own credentials |
| Contract ✓ | Customers in the EEA contract with Anthropic Ireland |
| Outputs | The customer owns them (B). Anthropic defends against claims that they infringe rights, with exceptions (K) |

**Retention.** The [privacy article](https://privacy.claude.com/en/articles/7996866-how-long-do-you-store-my-organization-s-data) (1 July 2026) says that API inputs and outputs are deleted "within 30 days" ✓. The [developer documentation](https://platform.claude.com/docs/en/manage-claude/api-and-data-retention) says that they are "not retained by default", except for some models ✓. tada assumes the longer one. Content flagged as a policy violation is kept for up to 2 years ✓. Fable 5, 5.1 and 5.2 and Mythos 5, 5.1 and 5.2 always require 30 days, so zero retention does not normally apply to them ✓.

**Region.** The direct API offers only `us` and `global` ✓ ([data residency](https://platform.claude.com/docs/en/manage-claude/data-residency)). Claude can run in the EU through [Amazon Bedrock](https://platform.claude.com/docs/en/build-with-claude/claude-in-amazon-bedrock), for example from Frankfurt with an EU endpoint ✓, and through [Google Cloud](https://platform.claude.com/docs/en/build-with-claude/claude-models-on-google-cloud/google-managed) with the `eu` endpoint ✓. Those have their own contracts, prices and choice of models, which were not studied.

**Data processing agreement:** [published](https://www.anthropic.com/legal/data-processing-addendum), with standard contractual clauses for transfers outside the EU.

## Hetzner

[Terms for AI services](https://www.hetzner.com/legal/ai-terms-and-conditions) (17 November 2026), [FAQ](https://docs.hetzner.com/ai/inference-api/faq/), [privacy policy](https://www.hetzner.com/legal/privacy-policy/), [data processing agreement](https://www.hetzner.com/AV/DPA_en.pdf) (measures updated 1 December 2026).

| Topic | What it says |
| --- | --- |
| Agents ✓ | Allowed use includes "automated use via APIs, MCP servers, or the integration of our own or third-party AI models". A model that acts for the customer is not a transfer to third parties (3.4) |
| Misuse ✓ | "the transfer of the AI Services to third parties", parallel sessions or several accounts "to circumvent limits" (3.3) |
| High-risk AI systems ✓ | Only with prior written consent (8.3) |
| Responsibility | The customer answers for what connected agents do (5.1, 5.2) and indemnifies Hetzner (9.1) |
| Outputs | No clause on who owns them was found |
| Availability ✓ | "There is currently no SLA" (FAQ) |
| Tokens | Belong to a project; at most 20 per account; no expiry date was found, so tada must rotate them |

**Retention ✓.** Prompts and answers are not stored and not used for training. Connection data and request logs, without content, are kept for 90 days, and billing data for 8 years.

**Region ✓.** Only Germany and Finland.

**Data processing agreement.** The existing one covers inference ✓. It is accepted with a checkbox in the customer account, and Hetzner does not change it for individual customers.

**Model licences.** GLM 5.3 has [its own licence](https://huggingface.co/zai-org/GLM-5.3/raw/main/LICENSE): free use, with an extra condition only for companies that sell model access and have over 10 billion US dollars in revenue ✓. GLM 5.3 Flash is MIT; Qwen4 35B and Bienenelfe 1 are Apache 2.0.

## OpenAI

Planned for phase 3. [Services Agreement](https://openai.com/policies/services-agreement/) (1 January 2026), [Usage Policies](https://openai.com/policies/usage-policies/) (17 December 2026), [data controls](https://developers.openai.com/api/docs/guides/your-data), [data residency](https://developers.openai.com/api/docs/guides/data-residency).

| Topic | What it says |
| --- | --- |
| Gateways ✓ | A "model-access intermediary platform" that lets third parties "directly access OpenAI models" needs prior approval. This does not apply "solely because an application integrates OpenAI models to power its features" |
| Training ✓ | Outputs may not be used for "training material or signals" for models that could replace OpenAI's. This includes training tasks and rubrics |
| Keys | No buying, selling or transferring of API keys (3.3) |
| Codex ✓ | "API keys are still the recommended default for automation." ([authentication](https://learn.chatgpt.com/docs/auth)) |
| Retention ✓ | Abuse logs for up to 30 days. Zero retention and modified monitoring need approval |
| Region ✓ | `eu.api.openai.com` stores and processes in the EEA and Switzerland, for listed models, after contact with sales; 10% more for newer models |
| Contract | Customers in the EEA contract with OpenAI Ireland |

## Google

Planned for phase 3. Two different services: the Developer API ([terms](https://aistudio.google.com/docs/terms), 23 March 2026) and Google Cloud ([service terms](https://cloud.google.com/terms/service-terms), 11 December 2026).

| Topic | What it says |
| --- | --- |
| Paid only in the EEA ✓ | "You may use only Paid Services when making API Clients available to users in the European Economic Area" |
| Competition ✓ | Developer API: no development of models that compete. Cloud: no "similar or competing product or service" with Google's models, and no use of output to replace a Google model (17) |
| CLI login ✓ | Using the services behind Gemini CLI through third-party software with a CLI login "is a violation of applicable terms and policies" ([Gemini CLI terms](https://geminicli.com/docs/resources/tos-privacy/)) |
| Retention ✓ | Developer API: [55 days](https://aistudio.google.com/docs/usage-policies). Cloud: prompts may be logged on suspicion of abuse, [up to 90 days, in the chosen region](https://docs.cloud.google.com/gemini/platform/models/safety/abuse-monitoring) |
| Region ✓ | Cloud has an [`eu` endpoint](https://docs.cloud.google.com/gemini/platform/resources/data-residency) that stays within EU member states. None was found for the Developer API |

Gemini CLI was replaced by Antigravity CLI for unpaid users in June 2026. Its terms were not read.

## Mistral

Approved for the levels `standard` and `eu` in [ADR-0004](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md), including private code. Examined on 2026-12-19 for the test in TASK-8: [Commercial Terms](https://legal.mistral.ai/terms/commercial-terms-of-service) (25 September 2026), [Data Processing Addendum](https://legal.mistral.ai/terms/data-processing-addendum) (27 July 2026), [Usage Policy](https://legal.mistral.ai/terms/usage-policy) (11 June 2026).

| Topic | What it says |
| --- | --- |
| Preview models ✓ | Mistral may train on data and outputs of "Labs or Preview Models". Opt-outs, also through zero retention, do not apply: "If you do not want your data or outputs used for training, do not use Labs or Preview Models" (4.3). **Mistral 5 Flash is a [public preview](https://docs.mistral.ai/models/mistral-5-flash)** |
| Training, other models | Only in listed cases, among them not having opted out where that is needed (4.2). The [opt-out for the API](https://help.mistral.ai/en/articles/455207-can-i-opt-out-of-my-input-or-output-data-being-used-for-training) is a switch in the admin panel. Its default for paid API use was not found |
| Zero retention ✓ | On request, and Mistral can refuse it. [Not for preview models](https://docs.mistral.ai/admin/monitor-comply/zero-data-retention) |
| Storage by default | Not found |
| Region | The default endpoint [does not commit to a location](https://docs.mistral.ai/inference/regional-inference). `api.eu.mistral.ai` stays in the EU and EFTA for 10 % more; the [price list](https://docs.mistral.ai/inference/pricing) has a regional price for Mistral 5 Flash, but no list of models per region was found |
| Third parties | No access for third parties without written authorization (2.2) |
| Outputs | The customer owns them (3.1). No general clause against competing products was found |
| Data processing agreement | Part of the terms |
| Spending limit | [Per key, workspace or organization](https://docs.mistral.ai/llms/admin/billing-usage/limits/llms.txt). Requests then fail with status 402 |

For Mistral 5 Flash, content may be stored and used for training. The owner accepted this on 2026-12-19, so the level `eu` promises only that requests are processed in the EU ([ADR-0004](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md)).

## OpenScale

Not approved. [ADR-0048](../adr/0048-approve-openscale-for-the-level-standard-after-its-answers.md) proposes it for `standard`, and has the questions that are open. Read on 2026-12-26: [Terms](https://openscale.so/terms) (20 December 2026), [Privacy Policy](https://openscale.so/privacy) (15 December 2026), [data retention](https://openscale.so/docs/data-retention), [models](https://openscale.so/docs/models), [limits](https://openscale.so/docs/rate-limits).

| Topic | What it says |
| --- | --- |
| Operator | AFG Ventura Teknologi Pte Ltd. No address, governing law or court was found |
| Agents | No clause on automated use through pay-as-you-go keys was found. Unlimited plans are "for personal agent use only" and "not for apps" (5) |
| Own gateway for own use | No clause against it. To "resell raw access" needs written consent (7) |
| Training ✓ | "we never use your prompts or model outputs to train models, and we never sell them" (Privacy 5) |
| Storage by default ✓ | Requests and answers for 30 days, encrypted, for accounts created from 7 December 2026, "so we can analyze usage responsibly" |
| Zero retention ✓ | A switch in the account, *Private + ZDR*: nothing of the content is stored. Two settings below it, both off, keep data again. The two pages do not agree on whether token counts and times are still kept |
| Where models run | "on our own infrastructure or on a serving partner we have bound", with "no retention of request or response content where the model runs and no training on it" (Privacy 5). But also: "Their handling of that content is governed by their own policies" (Privacy 4) |
| Serving partners | Not named. Google Cloud hosts the service, and all requests pass through Cloudflare |
| Region | Not found |
| Data processing agreement | Not found |
| Outputs | No clause on who owns them was found |
| Availability | "as is" and "as available" (9). Liability ends at what was paid in the last three months (11) |
| Versions ✓ | A plain model name "always runs the newest version of its model and updates itself". The calls of a retired pinned version move to the plain name |
| Price | Prepaid in US dollars. Paying by card costs a fee: $10 of credit costs $11.11 |

## Not examined

- Contracts of Amazon Bedrock and Google Cloud for Claude models
- Lists of subprocessors, except Hetzner's
- Danish or EU law on personal data, employment or AI beyond what the terms say
