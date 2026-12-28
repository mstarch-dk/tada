import { ConnectError, type Transport } from "@connectrpc/connect";
import { useEffect, useRef, useState } from "react";
import { TypedSecretsSchema, type TypedSecrets } from "./gen/tada/v1/typed_secret_pb";
import { Text } from "./text";

/** One question to the person, about one request. */
interface Question {
  about: TypedSecrets;
  answer: (store: boolean) => void;
}

/** Shows a question. Undefined: no page is there that could. */
let show: ((question: Question) => void) | undefined;
/** Questions come one after the other, as each has the whole page. */
let last: Promise<unknown> = Promise.resolve();

function ask(about: TypedSecrets): Promise<boolean> {
  const next = last.then(() => new Promise<boolean>((answer) => (show ? show({ about, answer }) : answer(false))));
  last = next;
  return next;
}

/**
 * Asks the person when api finds a secret in what they wrote, for every form of
 * the pages. Only a yes sends the same request again, with the code that api gave
 * for exactly this text. Otherwise the form gets the error and keeps the text.
 */
export function asking(transport: Transport): Transport {
  return {
    stream: transport.stream.bind(transport),
    async unary(method, signal, timeoutMs, header, input, contextValues) {
      const began = document.activeElement; // before the form switches its button off
      try {
        return await transport.unary(method, signal, timeoutMs, header, input, contextValues);
      } catch (error) {
        const about = ConnectError.from(error).findDetails(TypedSecretsSchema)[0];
        if (!about?.confirmation) throw error;
        const at = document.activeElement;
        const store = await ask(about);
        // When the form is on again. Without this, the focus would be nowhere.
        setTimeout(() => {
          const back = at && at !== document.body ? at : began;
          if (document.activeElement === document.body && back instanceof HTMLElement && back.isConnected) back.focus();
        });
        if (!store) throw error;
        const confirmed = new Headers(header);
        confirmed.set("Tada-Confirm-Secret", about.confirmation);
        return await transport.unary(method, signal, timeoutMs, confirmed, input, contextValues);
      }
    },
  };
}

/** The question itself. The browser keeps the focus inside, and Escape goes back. */
export function SecretQuestion() {
  const [question, setQuestion] = useState<Question>();
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    show = setQuestion;
    return () => {
      show = undefined;
    };
  }, []);
  useEffect(() => {
    if (!question) return;
    dialog.current?.showModal();
    // A page that closes must not leave the next question waiting.
    return () => question.answer(false);
  }, [question]);
  if (!question) return null;
  const answer = (store: boolean) => {
    dialog.current?.close();
    question.answer(store);
    setQuestion(undefined);
  };
  const { found, more } = question.about;
  return (
    <dialog
      ref={dialog}
      aria-labelledby="secret-title"
      aria-describedby="secret-about"
      onCancel={(e) => {
        e.preventDefault();
        answer(false);
      }}
    >
      <h2 id="secret-title">This seems to have a secret in it</h2>
      <div id="secret-about">
        <ul>
          {found.map((f, i) => (
            <li key={i}>
              <strong>
                <Text>{f.field}</Text>
              </strong>
              : <Text>{f.kind}</Text>
            </li>
          ))}
          {more > 0 && <li>and {more} more</li>}
        </ul>
        <p>
          <strong>Nothing was stored.</strong> If you store it, agents, the providers of their models and everybody who may read it here get it, and it stays in the history.
        </p>
      </div>
      <div className="actions">
        <button className="primary" type="button" autoFocus onClick={() => answer(false)}>
          Go back and take it out
        </button>
        <button type="button" onClick={() => answer(true)}>
          Store it as it is
        </button>
      </div>
    </dialog>
  );
}
