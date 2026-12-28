package definition

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"tada/definitions"
	"tada/internal/gates/rule"
)

// Review is the result of a check that tada does not have.
type Review struct {
	Blocking int `json:"blocking"`
}

// forTests knows tools, which tada does not have yet, and one gate more.
var forTests = Catalog{
	Models: Known.Models,
	Checks: map[string]any{"secrets": rule.Secrets{}, "tests": rule.Tests{}, "review": Review{}},
	Tools: map[string]Tool{
		"docs/search":    {},
		"web/fetch":      {UntrustedContent: true, OutboundChannel: true},
		"github/comment": {OutboundChannel: true},
	},
}

// TestSchemasMatchCode compares the lists that are in both.
func TestSchemasMatchCode(t *testing.T) {
	enum := func(file string, at ...string) (values []string) {
		content, err := definitions.Schemas.ReadFile("schemas/" + file + ".schema.json")
		require.NoError(t, err)
		var value any
		require.NoError(t, json.Unmarshal(content, &value))
		for _, key := range append(at, "enum") {
			value = value.(map[string]any)[key]
		}
		for _, one := range value.([]any) {
			values = append(values, one.(string))
		}
		return values
	}
	require.ElementsMatch(t, slices.Collect(maps.Keys(roles)), enum("agent", "properties", "role"))
	require.Equal(t, []string{"agent", "loop_until", "gate", "human_approval", "await_input", "promote", "pr_followup"},
		enum("pipeline", "$defs", "step", "properties", "kind"), "a new kind of step needs a new ADR")
	var names []string
	for _, name := range artifacts {
		names = append(names, string(name))
	}
	require.ElementsMatch(t, names, enum("common", "$defs", "artifact"))
}

// good returns the definitions in testdata, which use the whole language.
func good(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	root := os.DirFS("testdata/good")
	require.NoError(t, fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(root, name)
		files[name] = &fstest.MapFile{Data: content}
		return err
	}))
	return files
}

func TestGood(t *testing.T) {
	set, err := Load(good(t), forTests)
	require.NoError(t, err)
	kinds := map[StepKind]bool{}
	var walk func([]Step)
	walk = func(steps []Step) {
		for _, step := range steps {
			kinds[step.Kind] = true
			walk(step.Steps)
		}
	}
	walk(set.Pipelines["bugfix"].Steps)
	require.Len(t, kinds, 7)
}

// TestBroken breaks the good definitions in one place each, and shows what a
// person then reads.
func TestBroken(t *testing.T) {
	const (
		pipeline    = "pipelines/bugfix.yaml"
		implementer = "agents/implementer.yaml"
		planner     = "agents/planner.yaml"
		reviewer    = "agents/reviewer.yaml"
	)
	for _, test := range []struct {
		name string
		file string
		old  string // empty: new is the whole file
		new  string
		want []string
	}{
		{name: "not YAML", file: planner, old: "tools: []", new: "tools: [", want: []string{
			"agents/planner.yaml:12: yaml: did not find expected ',' or ']'",
		}},
		{name: "a list without its hyphen", file: "prompts/planner.yaml", old: "  - text", new: " text", want: []string{
			"prompts/planner.yaml:5: schema: sections: got object, want array",
		}},
		{name: "a colon too many", file: planner, old: "role: planner", new: "role: a: b", want: []string{
			"agents/planner.yaml:5: yaml: mapping values are not allowed in this context",
		}},
		{name: "a key twice", file: planner, old: "role: planner", new: "role: planner\nrole: implementer", want: []string{
			`agents/planner.yaml:6: yaml: mapping key "role" already defined at line 5`,
		}},
		{name: "a hidden second document", file: planner, old: "  outbound_channel: false\n", new: "  outbound_channel: false\n---\nkind: agent\n", want: []string{
			"agents/planner.yaml:25: yaml: the file has more than one document",
		}},
		{name: "an alias", file: planner, old: "tools: []", new: "tools: &none []", want: []string{
			"agents/planner.yaml:12: yaml: anchors, aliases and merge keys are not allowed",
		}},
		{name: "an empty file", file: "gates/empty.yaml", new: "# nothing\n", want: []string{
			"gates/empty.yaml:1: yaml: the file is empty",
		}},
		{name: "a file that nothing would read", file: "gates/extra.yml", new: "kind: gate\n", want: []string{
			"gates/extra.yml:1: name: want only files with the ending .yaml",
		}},

		{name: "a guide that does not exist", file: implementer, old: "guides: [fixing]", new: "guides: [fixing, other]", want: []string{
			"agents/implementer.yaml:25: reference: there is no file guides/other.yaml",
		}},
		{name: "a guide with more lines than its place has", file: "guides/fixing.yaml", old: "something is broken", new: `"a\nb"`, want: []string{
			"guides/fixing.yaml:5: schema: read_when: 'a\\nb' does not match pattern '^[^\\\\r\\\\n]*$'",
		}},

		{name: "a field that is missing", file: planner, old: "executor: openhands\n", want: []string{
			"agents/planner.yaml:1: schema: missing property 'executor'",
		}},
		{name: "a field that does not exist", file: planner, old: "    packages: false", new: "    packages: false\n    internet: true", want: []string{
			`agents/planner.yaml:17: schema: sandbox.egress: "internet" is not allowed here`,
		}},
		{name: "a kind of step that does not exist", file: pipeline, old: "    kind: await_input", new: "    kind: fan_out", want: []string{
			"pipelines/bugfix.yaml:16: schema: steps.1.kind: value must be one of 'agent', 'loop_until', 'gate', 'human_approval', 'await_input', 'promote', 'pr_followup'",
		}},
		{name: "a field of another kind of step", file: pipeline, old: "    kind: promote\n  - id: follow-up", new: "    kind: promote\n    agent: reviewer\n  - id: follow-up", want: []string{
			`pipelines/bugfix.yaml:42: schema: steps.5: "agent" is not allowed here`,
		}},
		{name: "an approval in a loop", file: pipeline, old: "      - id: verdict\n        kind: gate\n        stages: [[review]]", new: "      - id: verdict\n        kind: human_approval\n        shows: [diff]", want: []string{
			"pipelines/bugfix.yaml:35: schema: steps.3.steps.3.kind: value must be one of 'agent', 'gate', 'await_input'",
		}},
		{name: "a newer language", file: "gates/tests.yaml", old: "language: 1", new: "language: 2", want: []string{
			"gates/tests.yaml:1: schema: language: value must be 1",
		}},
		{name: "a model policy with two answers", file: planner, old: "{primary: mistral-5-flash}", new: "{primary: mistral-5-flash, chosen_at_start: true}", want: []string{
			`agents/planner.yaml:7: schema: model: "primary" is not allowed here`,
		}},

		{name: "a name that is not that of the file", file: "gates/tests.yaml", old: "name: tests", new: "name: test", want: []string{
			"gates/tests.yaml:3: name: the name test is not that of the file",
		}},
		{name: "two steps with one id", file: pipeline, old: "id: gates-again", new: "id: gates", want: []string{
			"pipelines/bugfix.yaml:49: name: the pipeline has two steps with the id gates",
		}},
		{name: "an agent that does not exist", file: pipeline, old: "agent: planner", new: "agent: architect", want: []string{
			"pipelines/bugfix.yaml:20: reference: there is no file agents/architect.yaml",
		}},
		{name: "a gate that does not exist", file: pipeline, old: "[[secrets], [tests]]", new: "[[secrets], [test]]", want: []string{
			"pipelines/bugfix.yaml:30: reference: there is no file gates/test.yaml",
		}},
		{name: "a check that does not exist", file: "gates/tests.yaml", old: "check: tests", new: "check: magic", want: []string{
			`gates/tests.yaml:5: reference: tada has no check "magic"; there are: review, secrets, tests`,
		}},
		{name: "a rule that reads what the check does not give", file: "gates/review.yaml", old: "result.blocking == 0", new: "result.blockers == 0", want: []string{
			"gates/review.yaml:6: pass: undefined field 'blockers'",
		}},
		{name: "a rule that is not CEL", file: "gates/review.yaml", old: "result.blocking == 0", new: "result.blocking =", want: []string{
			"gates/review.yaml:6: pass: Syntax error: token recognition error at: '='",
		}},
		{name: "a rule that compares different things", file: "gates/review.yaml", old: "result.blocking == 0", new: "result.blocking == 'none'", want: []string{
			"gates/review.yaml:6: pass: found no matching overload for '_==_' applied to '(int, string)'",
		}},
		{name: "a rule that is not true or false", file: "gates/review.yaml", old: "result.blocking == 0", new: "result.blocking", want: []string{
			"gates/review.yaml:6: pass: the rule gives int, and not true or false",
		}},
		{name: "a rule when for a type that does not exist", file: "gates/tests.yaml", old: `"bug_fix"`, new: `"bugfix"`, want: []string{
			`gates/tests.yaml:6: when: no type of work: "bugfix"`,
		}},
		{name: "a rule when that reads the result", file: "gates/tests.yaml", old: "paths.code > 0", new: "size(result.comparisons) > 0", want: []string{
			"gates/tests.yaml:6: when: undeclared reference to 'result'",
		}},
		{name: "a gate that does something else", file: "gates/review.yaml", old: "on_failure: warn", new: "on_failure: ignore", want: []string{
			"gates/review.yaml:7: schema: on_failure: value must be one of 'block', 'warn', 'person'",
		}},
		{name: "a gate without a rule", file: "gates/review.yaml", old: "pass: result.blocking == 0\n", want: []string{
			"gates/review.yaml:1: schema: missing property 'pass'",
		}},
		{name: "a model that does not exist", file: planner, old: "mistral-5-flash", new: "gpt-9", want: []string{
			`agents/planner.yaml:7: reference: model-gateway has no model "gpt-9"`,
		}},
		{name: "a tool that nobody knows", file: implementer, old: "docs/search", new: "docs/serach", want: []string{
			`agents/implementer.yaml:12: reference: the tool "docs/serach" is unknown, so nobody can say what it brings in or lets out`,
		}},
		{name: "a prompt with an input that the agent does not declare", file: "prompts/planner.yaml", old: "{{reproduction-test}}", new: "{{work-item}}", want: []string{
			"agents/planner.yaml:8: reference: the prompt planner uses work-item, which is not an input of this agent",
		}},
		{name: "a prompt with a typing mistake", file: "prompts/planner.yaml", old: "{{reproduction-test}}", new: "{{ reproduction-test }}", want: []string{
			"prompts/planner.yaml:6: reference: {{ reproduction-test }} is not an artifact",
		}},
		{name: "an optional input that is always used", file: "prompts/reproducer.yaml", old: "  - when: answers\n    text:", new: "  - text:", want: []string{
			"agents/reproducer.yaml:9: reference: the prompt reproducer uses the optional input answers in a section without when: answers",
		}},

		{name: "a planner that may write", file: planner, old: "repository: none", new: "repository: write", want: []string{
			"agents/planner.yaml:11: role: the role planner may have at most the right read",
		}},
		{name: "a reviewer that changes the code", file: reviewer, old: "[review-findings]", new: "[review-findings, diff]", want: []string{
			"agents/reviewer.yaml:10: role: the output diff needs the right write_tests on the repository",
		}},

		{name: "an input that comes too late", file: planner, old: "{reproduction-test: required}", new: "{reproduction-test: required, diff: required}", want: []string{
			"pipelines/bugfix.yaml:20: flow: the agent planner needs diff, which no step before makes",
		}},
		{name: "questions that nobody answers", file: pipeline, old: "  - id: ask\n    kind: await_input\n    max_rounds: 2\n", want: []string{
			"pipelines/bugfix.yaml:14: flow: the agent reproducer may ask, so the next step must be await_input",
		}},
		{name: "a loop without a gate", file: pipeline, old: "      - id: gates\n        kind: gate\n        stages: [[secrets], [tests]]\n      - id: review\n        kind: agent\n        agent: reviewer\n      - id: verdict\n        kind: gate\n        stages: [[review]]\n  - id: approve\n    kind: human_approval\n    shows: [diff, gate-results, review-findings]", new: "  - id: approve\n    kind: human_approval\n    shows: [diff]", want: []string{
			"pipelines/bugfix.yaml:24: flow: a loop without a gate never repeats",
			"pipelines/bugfix.yaml:29: flow: no gate has judged the newest change",
			"pipelines/bugfix.yaml:49: tier: the pipeline has no reviewer, so there can be no second review",
		}},
		{name: "a follow-up that ends before the pull request", file: pipeline, old: "      - id: promote-again\n        kind: promote\n", want: []string{
			"pipelines/bugfix.yaml:45: flow: the last step must be promote, or the new change never reaches the pull request",
		}},

		{name: "a reviewer of the family of the implementer", file: reviewer, old: "claude-sonnet-5-5", new: "mistral-5-flash", want: []string{
			"pipelines/bugfix.yaml:33: independence: reviewer must use another model family than implementer, but mistral-5-flash and mistral-5-flash are both of the family mistral",
		}},
		{name: "a fallback of the family of the implementer", file: reviewer, old: "zai-org/GLM-5.3", new: "mistral-5-flash", want: []string{
			"pipelines/bugfix.yaml:33: independence: reviewer must use another model family than implementer, but mistral-5-flash and mistral-5-flash are both of the family mistral",
		}},
		{name: "a reviewer that does not ask for independence", file: reviewer, old: "[implementer]", new: "[]", want: []string{
			"agents/reviewer.yaml:20: independence: the role reviewer must use another model family than the role implementer",
		}},

		{name: "rule 1: private data is not declared", file: implementer, old: "private_data: true", new: "private_data: false", want: []string{
			"agents/implementer.yaml:22: trifecta-1: private_data must be true: it reads the repository",
		}},
		{name: "rule 1: a way out that does not exist", file: implementer, old: "outbound_channel: false", new: "outbound_channel: true", want: []string{
			"agents/implementer.yaml:24: trifecta-1: outbound_channel is declared, but nothing here gives it",
		}},
		{name: "rule 1: a pipeline that says less than its agents", file: pipeline, old: "untrusted_content: true", new: "untrusted_content: false", want: []string{
			"pipelines/bugfix.yaml:9: trifecta-1: untrusted_content must be true: step reproduce, because it reads the repository",
		}},
		{name: "rules 1, 2 and 5: a tool for the web", file: implementer, old: "docs/search", new: "web/fetch", want: []string{
			"agents/implementer.yaml:12: trifecta-2: the role implementer may have no tool for the web, and none that writes to GitHub or an issue tracker: web/fetch",
			"agents/implementer.yaml:21: trifecta-5: one agent has all three parts: it reads the repository; it reads the repository; the tool web/fetch can send something out",
			"agents/implementer.yaml:24: trifecta-1: outbound_channel must be true: the tool web/fetch can send something out",
			"pipelines/bugfix.yaml:7: trifecta-5: the steps have all three parts together: private data in step reproduce, because it reads the repository; untrusted content in step reproduce, because it reads the repository; an outbound channel in step implement, because the tool web/fetch can send something out",
			"pipelines/bugfix.yaml:10: trifecta-1: outbound_channel must be true: step implement, because the tool web/fetch can send something out",
		}},
		{name: "rules 1, 2 and 5: an agent that posts what another one read", file: planner, old: "tools: []", new: "tools: [github/comment]", want: []string{
			"agents/planner.yaml:12: trifecta-2: the role planner may have no tool for the web, and none that writes to GitHub or an issue tracker: github/comment",
			"agents/planner.yaml:21: trifecta-5: one agent has all three parts: it reads reproduction-test; it reads reproduction-test of another agent, which can repeat what an outsider wrote; the tool github/comment can send something out",
			"agents/planner.yaml:24: trifecta-1: outbound_channel must be true: the tool github/comment can send something out",
			"pipelines/bugfix.yaml:7: trifecta-5: the steps have all three parts together: private data in step reproduce, because it reads the repository; untrusted content in step reproduce, because it reads the repository; an outbound channel in step plan, because the tool github/comment can send something out",
			"pipelines/bugfix.yaml:10: trifecta-1: outbound_channel must be true: step plan, because the tool github/comment can send something out",
		}},
		{name: "rules 1, 2 and 5: an extra address", file: reviewer, old: "addresses: []", new: "addresses: [\"example.org:443\"]", want: []string{
			"agents/reviewer.yaml:17: trifecta-2: the role reviewer may reach no extra address: example.org:443",
			"agents/reviewer.yaml:21: trifecta-5: one agent has all three parts: it reads the repository; it reads the repository; its sandbox reaches example.org:443",
			"agents/reviewer.yaml:24: trifecta-1: outbound_channel must be true: its sandbox reaches example.org:443",
			"pipelines/bugfix.yaml:7: trifecta-5: the steps have all three parts together: private data in step reproduce, because it reads the repository; untrusted content in step reproduce, because it reads the repository; an outbound channel in step review, because its sandbox reaches example.org:443",
			"pipelines/bugfix.yaml:10: trifecta-1: outbound_channel must be true: step review, because its sandbox reaches example.org:443",
		}},
		{name: "rule 3: a pull request without an approval", file: pipeline, old: "  - id: approve\n    kind: human_approval\n    shows: [diff, gate-results, review-findings]\n", want: []string{
			"pipelines/bugfix.yaml:38: trifecta-3: a pull request can be read by outsiders, so a human_approval that shows the diff must come after the last change",
		}},
		{name: "rule 3: a change after the approval", file: pipeline, old: "  - id: promote\n", new: "  - id: polish\n    kind: agent\n    agent: implementer\n  - id: promote\n", want: []string{
			"pipelines/bugfix.yaml:44: trifecta-3: a pull request can be read by outsiders, so a human_approval that shows the diff must come after the last change",
		}},
		{name: "rule 3: an approval without the diff", file: pipeline, old: "[pr-feedback, diff]", new: "[pr-feedback]", want: []string{
			"pipelines/bugfix.yaml:56: trifecta-3: a pull request can be read by outsiders, so a human_approval that shows the diff must come after the last change",
		}},
		{name: "rule 4: the output of an agent is not trusted", file: planner, old: "untrusted_content: true", new: "untrusted_content: false", want: []string{
			"agents/planner.yaml:23: trifecta-4: untrusted_content must be true: it reads reproduction-test of another agent, which can repeat what an outsider wrote",
		}},

		{name: "a tier that does not exist", file: pipeline, old: "tier: medium", new: "tier: none", want: []string{
			"pipelines/bugfix.yaml:61: schema: tiers.rules.1.tier: value must be one of 'docs_test_only', 'low', 'medium', 'high'",
		}},
		{name: "a rule for tiers that is not CEL", file: pipeline, old: "change.lines > 50", new: "change.lines >", want: []string{
			"pipelines/bugfix.yaml:61: tier: Syntax error: mismatched input '<EOF>' expecting {'[', '{', '(', '.', '-', '!', 'true', 'false', 'null', NUM_FLOAT, NUM_INT, NUM_UINT, STRING, BYTES, IDENTIFIER}",
		}},
		{name: "a rule for tiers that reads what an agent says", file: pipeline, old: "change.lines > 50", new: "work.type == 'bug_fix'", want: []string{
			"pipelines/bugfix.yaml:61: tier: undeclared reference to 'work'",
		}},
		{name: "two rules for tiers with one name", file: pipeline, old: "name: large", new: "name: code", want: []string{
			"pipelines/bugfix.yaml:61: name: there are two rules for tiers with the name code",
		}},
		{name: "a tier that takes gates away", file: pipeline, old: "  another_review: [high]", new: "  another_review: [high]\n  skip_gates: [low]", want: []string{
			`pipelines/bugfix.yaml:59: schema: tiers: "skip_gates" is not allowed here`,
		}},
		{name: "a rule for a tier that takes the reviewer away", file: pipeline, old: "tier: medium,", new: "tier: medium, reviewer: false,", want: []string{
			`pipelines/bugfix.yaml:61: schema: tiers.rules.1: "reviewer" is not allowed here`,
		}},
		{name: "a gate that asks for the tier", file: "gates/tests.yaml", old: "paths.code > 0", new: "change.lines > 0", want: []string{
			"gates/tests.yaml:6: when: undeclared reference to 'change'",
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := good(t)
			content := test.new
			if test.old != "" {
				before := string(files[test.file].Data)
				require.Equal(t, 1, strings.Count(before, test.old), "the text to replace must be there once")
				content = strings.Replace(before, test.old, test.new, 1)
			}
			files[test.file] = &fstest.MapFile{Data: []byte(content)}

			set, err := Load(files, forTests)
			require.Nil(t, set)
			var problems Problems
			require.True(t, errors.As(err, &problems), "%v", err)
			require.Equal(t, strings.Join(test.want, "\n"), err.Error())
		})
	}
}
