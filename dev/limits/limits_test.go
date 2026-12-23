package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const root = "../.."

// TestList fails when a limit, its message or the version of a product is no
// longer what docs/limits/limits.yaml says. Correct the entry, look at the paths
// on which it stands, and run "make limits".
func TestList(t *testing.T) {
	l, err := load(filepath.Join(root, listFile))
	require.NoError(t, err)
	for _, problem := range l.check(root) {
		t.Error(problem)
	}
	page, err := os.ReadFile(filepath.Join(root, pageFile))
	require.NoError(t, err)
	if string(page) != l.page() {
		t.Errorf("%s is not what %s says: run \"make limits\"", pageFile, listFile)
	}
}

const example = `
areas: [{id: tools, title: Tools}]
products:
  gateway: {name: Gateway, version: v1.2.0, pin: 'images.txt: gateway:v1.2.0'}
limits:
  - {id: answer, area: tools, what: Answer, value: 4 KiB, compare: 4096 bytes, by: server, set: constant, at: ['cmd/server/main.go: maxAnswer = 4 << 10'], per: call, protects: money, effect: refuses, message: 'the answer has … bytes', seen: log, why: measured}
  - {id: body, area: tools, what: Body, value: 2 MiB, compare: 2097152 bytes, by: gateway, set: default, per: call, protects: stability, effect: refuses, message: too large, silent: true, note: Nobody is told., why: default}
paths:
  - {id: call, title: A call, question: 'How much?', steps: [{at: Gateway, limits: [body]}, {at: Server, limits: [answer]}], effective: [{limit: answer, why: It is lower}]}
symptoms: [{what: It is cut, limits: [answer], look: log}]
revise: [{kind: silent, limits: [body], what: Nobody is told}]
left_out: [{in: cmd/server/main.go, text: 'time.Minute', reason: only an example}]
`

const server = `package main

const (
	maxAnswer = 4 << 10
	other     = 1
)

func f(n int, name string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	return fmt.Errorf("the answer has %d bytes", n)
}
`

// repository makes a small one that fits to example, after the changes.
func repository(t *testing.T, change ...string) string {
	t.Helper()
	dir := t.TempDir()
	r := strings.NewReplacer(change...)
	for name, text := range map[string]string{"cmd/server/main.go": server, "images.txt": "image: gateway:v1.2.0@sha256:12\n", "internal/x.go": "package x\n", "db/x.sql": ""} {
		file := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		require.NoError(t, os.WriteFile(file, []byte(r.Replace(text)), 0o600))
	}
	return dir
}

func TestCheck(t *testing.T) {
	for name, test := range map[string]struct {
		code, list []string // what to replace
		want       string   // empty: no problem
	}{
		"as it is":         {},
		"other spaces":     {code: []string{"maxAnswer = 4", "maxAnswer   = 4"}},
		"changed value":    {code: []string{"4 << 10", "8 << 10"}, want: "limit answer: cmd/server/main.go no longer has exactly once: maxAnswer = 4 << 10"},
		"longer number":    {code: []string{"4 << 10", "4 << 100"}, want: "limit answer: cmd/server/main.go no longer has exactly once"},
		"twice":            {code: []string{"other     = 1", "maxAnswer = 4 << 10"}, want: "exactly once"},
		"changed message":  {code: []string{"the answer has", "the text has"}, want: "limit answer: cmd/server/main.go no longer has the message"},
		"new version":      {code: []string{"v1.2.0", "v1.3.0"}, want: "Look them up at the new version: body"},
		"longer version":   {code: []string{"v1.2.0", "v1.2.01"}, want: "Look them up at the new version: body"},
		"broken link":      {list: []string{"limits: [body]}, {at", "limits: [nobody]}, {at"}, want: `path call: there is no limit "nobody"`},
		"not the lowest":   {list: []string{"[{limit: answer, why", "[{limit: body, why"}, want: "path call: body is marked as effective, but answer is lower"},
		"not on the path":  {list: []string{"{at: Server, limits: [answer]}", "{at: Server, limits: []}"}, want: "the effective limit answer is not on the path"},
		"unknown program":  {list: []string{"by: server", "by: nobody"}, want: `by is "nobody"`},
		"nowhere to look":  {list: []string{"silent: true", "silent: false"}, want: "limit body: needs seen, or silent: true"},
		"left out is gone": {code: []string{"time.Minute", "time.Hour"}, want: `left out cmd/server/main.go: no longer has "time.Minute"`},
	} {
		t.Run(name, func(t *testing.T) {
			l, err := parse([]byte(strings.NewReplacer(test.list...).Replace(example)))
			require.NoError(t, err)
			err = errors.Join(l.check(repository(t, test.code...))...)
			if test.want == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, test.want)
			}
		})
	}
}

func TestUnknownField(t *testing.T) {
	_, err := parse([]byte("limits: [{id: a, sielnt: true}]"))
	require.ErrorContains(t, err, "sielnt")
}

// TestScan: a limit that is not in the list is named, and is no problem.
func TestScan(t *testing.T) {
	l, err := parse([]byte(example))
	require.NoError(t, err)
	missing := func(changes ...string) (texts []string) {
		dir := repository(t, changes...)
		require.NoError(t, errors.Join(l.check(dir)...))
		require.NoError(t, remark(dir, l))
		sites, err := scan(dir)
		require.NoError(t, err)
		for _, s := range l.missing(sites) {
			texts = append(texts, s.text)
		}
		return texts
	}
	require.Empty(t, missing())
	for _, line := range []string{
		"const mostNames = 50",
		"const pollInterval = 5 * time.Second",
		"var client = http.Client{Timeout: 30 * time.Second}",
		"var tooLong = len(name) > 200",
		"var body = io.LimitReader(r, 1<<20)",
	} {
		require.Equal(t, []string{line}, missing("package x\n", "package x\n\n"+line+"\n"))
	}
	for _, line := range []string{"const side = 1", "const colours = 7", "var empty = len(name) > 0", "const Timeout = other"} {
		require.Empty(t, missing("package x\n", "package x\n\n"+line+"\n"), line)
	}
}

func TestPage(t *testing.T) {
	l, err := parse([]byte(example))
	require.NoError(t, err)
	page := l.page()
	for _, want := range []string{
		"| Server | **[Answer: 4 KiB](#answer)** |",
		"- **Counts:** [Answer: 4 KiB](#answer). It is lower",
		"| `` the answer has … bytes `` | [Answer: 4 KiB](#answer) |",
		"| [Body: 2 MiB](#body) | Refuses. Nobody is told. |",
		"| Gateway | v1.2.0 | [Body: 2 MiB](#body) |",
	} {
		require.Contains(t, page, want)
	}
}

func TestPicture(t *testing.T) {
	l, err := parse([]byte(example))
	require.NoError(t, err)
	picture := l.picture(l.Paths[0])
	require.Contains(t, picture, `s0["<b>Gateway</b><br/>Body: 2 MiB"]`)
	require.Contains(t, picture, "s0 --> s1")
	require.Contains(t, picture, `s1 -.- e0["Answer: 4 KiB"]:::counts`)

	l.Limits[0].What = "The answer of a tool that is far too long to be a line of a picture"
	require.ErrorContains(t, errors.Join(l.check(repository(t))...), "answer needs brief")
	l.Limits[0].Brief = "Answer: 4 KiB"
	require.NoError(t, errors.Join(l.check(repository(t))...))
}

// TestFind starts only from what a person sees.
func TestFind(t *testing.T) {
	l, err := load(filepath.Join(root, listFile))
	require.NoError(t, err)
	for text, want := range map[string][]string{
		"the cost limit of the run":                                             {"run-cost"},
		"the agent did not finish (over_limit): no progress for 20m0s":          {"quiet-time"},
		"the request is too large or incomplete":                                {"model-request", "model-request-time"},
		"<response clipped><NOTE>Due to the max output limit, only part of the": {"openhands-tool-answer"},
		"tada: the arguments have 300000 bytes, and 262144 are allowed":         {"tool-arguments"},
		"YOUR SESSION HAS ENDED":                                                {"session"},
		"cannot see all of the change":                                          {"approval-diff"},
		"does not move on":                                                      {"one-promotion", "github-rate", "staging-attempts"},
		"forwarder connections":                                                 {"forwarder-connections"},
	} {
		var ids []string
		for _, x := range l.find(text) {
			ids = append(ids, x.ID)
		}
		require.Equal(t, want, ids, text)
	}
	require.Contains(t, l.answer("the cost limit of the run"), "counts   this one.")
	require.Contains(t, l.answer("the arguments have 3 bytes, and 2 are allowed"), "before   ")
	require.Contains(t, l.answer("no such text"), "No limit has this text")
	require.Contains(t, l.answer(" "), "Say what you see")
}
