# ADR-0051: A planner turns a specification into drafts, and may change that plan until a person approves it

- **Status:** Accepted
- **Date:** 2026-12-23
- **Changed:** 2026-12-28, TASK-34.2: taken out of ADR-0038
- **Deciders:** Martin Starch

## Context

Something larger than one change starts as a specification. Cutting it into items with criteria and an order is work that an agent can do. But an agent of tada may otherwise only propose five drafts and change no item that exists ([ADR-0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)), because its text could be hostile or wrong. And a first plan is rarely right, so a person has to be able to ask for changes.

## Decision

**A person starts a planner with a specification. It writes one epic with drafts. Until a person approves this plan, an agent may change its drafts at the request of a person, and nothing else in the backlog. No plan starts work.**

1. **It is an ordinary run** with a pipeline of its own, `planner` or `rework`. So budgets, stops, the transcript and the audit log are the same. Only a person starts one: no assistant, no agent, and never tada by itself.
2. **tada cuts the specification into numbered parts** by fixed rules. The agent names for each part the items that do it, or why none does. So tada finds what the plan forgets. Whether an item does all that its part asks for stays with the person.
3. **A plan is stored also when it has faults.** An incomplete plan is a start that a person can work with. Code finds the faults, such as a forgotten part, more than 20 items, an item of more than 400 lines, missing criteria or an unknown type. They stand first on the epic and at the item, and the agent gets them back.
4. **An item of a refused or unknown type is for a person,** and one without criteria cannot be released. Both are code.
5. **Every finished step stays, also when the run ends in the middle.** Throwing it away would waste what was paid for. The page says that the round did not end normally.
6. **Only the drafts of the one plan can change.** The database is asked for the plan of the run and the state of each item at every call, and nothing that the agent sends can choose another one. What is ready, released, begun or finished is out of reach.
7. **What a person did wins.** The agent may change an item that a person has edited, and the overview marks it. If the person was faster, nothing is written and the agent gets the new text.
8. **Only a person approves a plan,** on its page, and only the versions that they saw. That makes the drafts ready and ends the rights of every agent on it for good. Releasing stays a decision of its own.
9. **At most 100 items over all rounds,** against an agent that runs wild. *A starting value,* as are the 20 and the 400.

[Let an agent plan](../guide/backlog.md#let-an-agent-plan) is for users, [internal/backlog](../../internal/backlog/README.md#what-agents-may-write) has the rules in detail.

## Consequences

- This is the one exception to the rule that an agent changes no other item. It holds for one plan, and only while it is open.
- An agent can write into an item after a person has decided about it. So other agents see an item only when a person decided after the last text of an agent.
- **Nobody knows yet how good the plans of a real model are.** They were only made with a scripted one so far.
- An assistant of a person can do the same work step by step. Nothing then finds a forgotten part.

## Alternatives considered

- **Refuse a plan with faults.** The first version did. Then a run that was paid for left nothing.
- **A new plan for each request.** Nothing would have to change. But the edits of the person would be lost each time.
- **Keep nothing of a round that breaks off.** Tidier, but it needs a second copy of the plan.
- **Send the whole plan in one call.** A large one does not fit through the gateway.

## Revisit trigger

- The first plans of a real model are mostly rewritten or declined.
- People often approve a plan and then have to change most of its items.
