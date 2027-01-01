import { useLoad, type Api } from "./api";
import type { RequiredChecks as Checks } from "./gen/tada/v1/change_pb";
import type { LanguageCapabilities } from "./gen/tada/v1/repository_pb";
import { Text } from "./text";
import { backlogAddress, Badge, Fold, Link, Problem, Section, Time } from "./ui";

/** The address of the page that says what tada can check in a repository. */
export const checksAddress = (repository: string) => backlogAddress(repository, "checks");

/** What tada can check in a repository. Every word about a language comes from the server. */
export function ChecksPage({ api, repository }: { api: Api; repository: string }) {
  const { data, error } = useLoad(() => api.repositories.getCapabilities({ repository }), `checks ${repository}`);
  return (
    <>
      <p className="note">
        <Link to={backlogAddress(repository)}>
          Backlog of <Text>{repository}</Text>
        </Link>
      </p>
      <div className="title">
        <h1>
          What tada can check in <Text>{repository}</Text>
        </h1>
      </div>
      {error && <Problem error={error} />}
      {!data && !error && <p className="note">Loading</p>}
      {data && (
        <>
          <Section title="Languages" note="They come from the names of the files and are only for you to read. No gate depends on them: all that tada knows counts in every repository.">
            {data.commit ? (
              <p className="note">
                {data.files} files of main at <code>{data.commit.slice(0, 12)}</code>, counted <Time at={data.countedAt} />
              </p>
            ) : (
              <p>Nobody has counted the files yet. tada does that a few minutes after it can read the repository.</p>
            )}
            {data.commit && data.languages.length === 0 && <p>tada knows no language of these files.</p>}
            {data.languages.map((language) => (
              <Language key={language.name} language={language} />
            ))}
            {data.others.length > 0 && (
              <>
                <h3>Other files</h3>
                <p>
                  <Text>{data.others.map((o) => `${o.ending} ${o.files}`).join(", ")}</Text>
                </p>
                <p className="note">
                  <Text>{data.othersMean}</Text>
                </p>
              </>
            )}
          </Section>
          {data.requiredChecks ? <RequiredChecks checks={data.requiredChecks} /> : <p>tada has no environment for this repository, so it cannot work there yet.</p>}
        </>
      )}
    </>
  );
}

function Language({ language }: { language: LanguageCapabilities }) {
  return (
    <>
      <h3>
        <Text>{language.name}</Text>
      </h3>
      <p className="note">
        {language.files} {language.files === 1 ? "file" : "files"}
        {language.endings.length > 0 ? (
          <>
            : <Text>{language.endings.join(" ")}</Text>
          </>
        ) : (
          ", only to name packages"
        )}
      </p>
      <table>
        <tbody>
          {language.capabilities.map((c) => (
            <tr key={c.ability}>
              <th scope="row">
                <Text>{c.title}</Text>
              </th>
              <td className="level">
                {c.work ? <Badge>{c.level}</Badge> : <Text>{c.level.replaceAll("_", " ")}</Text>}
              </td>
              <td className="wide">
                <Text>{c.means}</Text>
                {c.work && (
                  <p>
                    <strong>For the work:</strong> <Text>{c.work}</Text>
                  </p>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

/** What GitHub demands and tada does not check: it can still stop a change that passed here. */
export function RequiredChecks({ checks }: { checks?: Checks }) {
  if (!checks) return null;
  const open = checks.notCovered;
  return (
    <Fold
      title="Required checks on GitHub that can still fail"
      result={!checks.compared ? "nobody has compared them with those of tada" : open.length === 0 ? "none, tada checks the same" : <Text>{open.map((c) => c.name).join(", ")}</Text>}
    >
      {!checks.compared && <p>The environment of this repository does not say what GitHub demands, so each check there can fail.</p>}
      {open.length > 0 && (
        <>
          <p className="note">The same for each change of this repository. This is what tada does not check:</p>
          <ul>
            {open.map((c) => (
              <li key={c.name}>
                <strong>
                  <Text>{c.name}</Text>
                </strong>
                : <Text>{c.missing.join(". ")}</Text>
              </li>
            ))}
          </ul>
        </>
      )}
    </Fold>
  );
}
