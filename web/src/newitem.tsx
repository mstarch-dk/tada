import { ConnectError } from "@connectrpc/connect";
import { useState, type FormEvent } from "react";
import { useLoad, type Api } from "./api";
import { Buttons, Choice, lines, priorities, types } from "./edit";
import { Text } from "./text";
import { backlogAddress, go, mayChange, Problem } from "./ui";

export function NewItem({ api, repository, parent, roles }: { api: Api; repository: string; parent: string; roles: string[] }) {
  const milestones = useLoad(() => api.backlog.listMilestones({ repository }), `milestones ${repository}`);
  const [chosen, setChosen] = useState({ type: "", priority: "", milestone: "" });
  const [error, setError] = useState<ConnectError>();
  const [busy, setBusy] = useState(false);
  if (!mayChange(roles)) return <p className="note">To create an item you need the role operator.</p>;

  const create = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const text = (name: string) => String(form.get(name) ?? "").trim();
    setBusy(true);
    setError(undefined);
    try {
      const { item } = await api.backlog.createItem({
        repository,
        change: {
          title: text("title"), description: text("description"), type: chosen.type, priority: chosen.priority, milestone: chosen.milestone, parent: text("parent"),
          dueDate: text("due"), forPerson: form.has("for_person"), state: form.has("draft") ? "draft" : "ready", labels: { add: lines(text("labels")) },
          blockedBy: { add: lines(text("blocked_by")) }, assignees: { add: lines(text("assignees")) }, acceptanceCriteria: { add: lines(text("criteria")) },
        },
      });
      go(backlogAddress(repository, item!.number));
    } catch (problem) {
      setError(ConnectError.from(problem));
      setBusy(false);
    }
  };
  return (
    <>
      <div className="title">
        <h1>
          New item in <Text>{repository}</Text>
        </h1>
      </div>
      <section>
        <form className="fields" onSubmit={(e) => void create(e)}>
          <label className="whole">
            Title
            <input name="title" required maxLength={500} />
          </label>
          <label className="whole">
            Description <span className="note">Why it is needed, and what it covers</span>
            <textarea name="description" rows={6} />
          </label>
          <label className="whole">
            Acceptance criteria <span className="note">One in each line: how somebody sees that it is done</span>
            <textarea name="criteria" rows={4} />
          </label>
          <Choice name="Type" value={chosen.type} options={types} empty="Not set" onChange={(type) => setChosen({ ...chosen, type })} />
          <Choice name="Priority" value={chosen.priority} options={priorities} empty="Not set (as medium)" onChange={(priority) => setChosen({ ...chosen, priority })} />
          <Choice
            name="Milestone" value={chosen.milestone} empty="None" onChange={(milestone) => setChosen({ ...chosen, milestone })}
            options={(milestones.data?.milestones ?? []).filter((m) => !m.archived).map((m): [string, string] => [m.key, m.title])}
          />
          <label>
            Part of <span className="note">The number of the epic</span>
            <input name="parent" defaultValue={parent} />
          </label>
          <label>
            Waits for <span className="note">Numbers, one in each line</span>
            <textarea name="blocked_by" rows={2} />
          </label>
          <label>
            Labels <span className="note">One in each line</span>
            <textarea name="labels" rows={2} />
          </label>
          <label>
            Assigned to <span className="note">One in each line</span>
            <textarea name="assignees" rows={2} />
          </label>
          <label>
            Due
            <input name="due" type="date" />
          </label>
          <label className="check">
            <input name="for_person" type="checkbox" /> Only a person can do it: tada must not begin it
          </label>
          <label className="check">
            <input name="draft" type="checkbox" /> Only a draft: nobody has decided yet that it is wanted
          </label>
          <div className="whole">
            {error && <Problem error={error} />}
            <Buttons busy={busy} save="Create" onClose={() => go(backlogAddress(repository))} />
          </div>
        </form>
      </section>
    </>
  );
}
