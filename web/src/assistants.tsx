import { ConnectError } from "@connectrpc/connect";
import { useState } from "react";
import { useLoad, type Api } from "./api";
import type { CreateAssistantTokenResponse } from "./gen/tada/v1/assistant_pb";
import { Block, Text } from "./text";
import { Problem, Section, Time } from "./ui";

/** Makes and ends the tokens of the person's assistants, such as Claude Code (ADR-0038). */
export function Assistants({ api }: { api: Api }) {
  const list = useLoad(() => api.assistants.listAssistantTokens({}), "assistants");
  const [name, setName] = useState("");
  const [made, setMade] = useState<CreateAssistantTokenResponse>();
  const [error, setError] = useState<ConnectError>();
  const [busy, setBusy] = useState(false);
  const assistants = list.data?.assistants ?? [];

  const act = async (work: () => Promise<void>) => {
    setBusy(true);
    setError(undefined);
    try {
      await work();
      list.reload();
    } catch (e) {
      setError(ConnectError.from(e));
    } finally {
      setBusy(false);
    }
  };
  const create = () =>
    act(async () => {
      setMade(await api.assistants.createAssistantToken({ name }));
      setName("");
    });
  const end = (id: string) =>
    act(async () => {
      await api.assistants.endAssistantToken({ id });
      if (made?.assistant?.id === id) setMade(undefined);
    });

  return (
    <>
      <div className="title">
        <h1>Assistants</h1>
      </div>
      <Section
        title="New token"
        note="An assistant such as Claude Code reads and changes the backlog for you, with your roles at most. It cannot release work, start a run, approve a change or answer a request. Keep your own session away from the account where it works."
      >
        <form
          className="token"
          onSubmit={(e) => {
            e.preventDefault();
            void create();
          }}
        >
          <label>
            Name, which the history shows next to yours
            <input value={name} maxLength={60} required placeholder="claude-laptop" onChange={(e) => setName(e.target.value)} />
          </label>
          <p>
            <button className="primary" type="submit" disabled={busy || name.trim() === ""}>
              Make a token
            </button>
          </p>
        </form>
        {made?.assistant && (
          <div className="confirm">
            <p>
              The token of <strong><Text>{made.assistant.name}</Text></strong>, shown only now. It ends on <Time at={made.assistant.endsAt} />, or on <Time at={made.assistant.endsUnusedAt} /> if it is not used before. Run <code>tada login --assistant</code> where the assistant works, and paste it there:
            </p>
            <Block>{made.token}</Block>
            <button onClick={() => setMade(undefined)}>Hide the token</button>
          </div>
        )}
        {error && <Problem error={error} />}
      </Section>
      {list.error && <Problem error={list.error} />}
      {list.data && assistants.length === 0 && <p>You have no assistant with a token.</p>}
      {assistants.length > 0 && (
        <table>
          <thead>
            <tr>
              <th>Assistant</th>
              <th>Last used</th>
              <th>Ends</th>
              <th>Ends before that, if not used until</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {assistants.map((a) => (
              <tr key={a.id}>
                <td className="wide">
                  <Text>{a.name}</Text>
                </td>
                <td>
                  <Time at={a.lastUsedAt} />
                </td>
                <td>
                  <Time at={a.endsAt} />
                </td>
                <td>
                  <Time at={a.endsUnusedAt} />
                </td>
                <td>
                  <button disabled={busy} onClick={() => void end(a.id)}>
                    End
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}
