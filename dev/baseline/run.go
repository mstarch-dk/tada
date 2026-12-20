package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	workdir = "/workspace/repo"
	label   = "tada-baseline.run"
)

type options struct {
	Task     string
	TaskFile string
	Repo     string
	Base     string
	Image    string
	Model    string
	Limit    float64
	Minutes  int
	Steps    int
	Out      string
	KeyDir   string
	Script   string // for the fake model
	Answer   int    // tokens per answer, 0 for the default of the model
	Effort   string // empty for the default of the model
	Runtime  string // of the agent's container: empty for Docker's default, or runsc (gVisor)
}

// result is written to result.json. What happens after the run (review, merge)
// is recorded by a person.
type result struct {
	Run           string    `json:"run"`
	Task          string    `json:"task"`
	Repo          string    `json:"repo"`
	BaseCommit    string    `json:"base_commit"`
	Model         string    `json:"model"`
	SandboxImage  string    `json:"sandbox_image"`
	Runtime       string    `json:"runtime,omitempty"`
	Started       time.Time `json:"started"`
	Seconds       float64   `json:"seconds"`
	LimitCost     float64   `json:"limit_cost"`
	LimitMinutes  int       `json:"limit_minutes"`
	LimitSteps    int       `json:"limit_steps"`
	LimitAnswer   int       `json:"limit_answer,omitempty"` // tokens
	Effort        string    `json:"effort,omitempty"`
	AgentStatus   string    `json:"agent_status"`
	StoppedBy     string    `json:"stopped_by"` // agent, answer limit, cost limit, time limit, person, error
	Calls         int       `json:"calls"`
	FailedCalls   int       `json:"failed_calls"`
	CutOff        int       `json:"cut_off"` // answers that reached the limit
	Usage         usage     `json:"usage"`
	Cost          float64   `json:"cost"`
	Currency      string    `json:"currency"`
	Files         []string  `json:"files"`
	PatchRefused  string    `json:"patch_refused,omitempty"`
	Error         string    `json:"error,omitempty"`
	SettingsAgent any       `json:"agent_settings"`

	lastCutOff bool
}

func runCommand(ctx context.Context, args []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	var o options
	flags := flag.NewFlagSet("run", flag.ExitOnError)
	flags.StringVar(&o.Task, "task", "", "short name of the task")
	flags.StringVar(&o.TaskFile, "text", "", "file with the text of the task")
	flags.StringVar(&o.Repo, "repo", "", "path or address of the repository")
	flags.StringVar(&o.Base, "base", "origin/HEAD", "commit to start from")
	flags.StringVar(&o.Image, "image", "", "Dockerfile in images/ for the sandbox, such as market-radar")
	flags.StringVar(&o.Model, "model", "glm-5.3", "glm-5.3, sonnet-5.5, mistral-5-flash, fake or fake-mistral")
	flags.Float64Var(&o.Limit, "limit", 3, "cost limit in the currency of the provider")
	flags.IntVar(&o.Minutes, "minutes", 60, "time limit")
	flags.IntVar(&o.Steps, "steps", 200, "limit on the steps of the agent")
	flags.IntVar(&o.Answer, "answer", 0, "limit on the tokens of one answer (default: that of the model)")
	flags.StringVar(&o.Effort, "effort", "", "how much the model thinks, such as high (default: that of the model)")
	flags.StringVar(&o.Runtime, "runtime", "", "Docker runtime of the sandbox, such as runsc for gVisor (default: that of Docker)")
	flags.StringVar(&o.Out, "out", filepath.Join(home, "tada-baseline", "runs"), "directory for the results")
	flags.StringVar(&o.KeyDir, "keys", filepath.Join(home, ".config", "tada-baseline"), "directory with <provider>.key")
	flags.StringVar(&o.Script, "script", "", "script for the fake model")
	_ = flags.Parse(args)
	res, dir, err := run(ctx, o)
	if err != nil {
		return err
	}
	fmt.Printf("\nrun         %s\nstopped by  %s (agent: %s)\ncost        %.4f %s in %d calls, %.0f s\nfiles       %s\nresults     %s\n",
		res.Run, res.StoppedBy, res.AgentStatus, res.Cost, res.Currency, res.Calls, res.Seconds, strings.Join(res.Files, ", "), dir)
	if res.CutOff > 0 {
		fmt.Printf("WARNING     %d answers were cut off at the limit of tokens per answer\n", res.CutOff)
	}
	if res.PatchRefused != "" {
		return fmt.Errorf("the patch is REFUSED, do not use it: %s", res.PatchRefused)
	}
	if res.Error != "" {
		return errors.New(res.Error)
	}
	fmt.Println("Read patch.diff before you push it.")
	return nil
}

var taskName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,39}$`)

// run does one run. It returns an error when the run could not start.
func run(ctx context.Context, o options) (*result, string, error) {
	m, err := lookupModel(o.Model)
	if err != nil {
		return nil, "", err
	}
	o.Answer, o.Effort = cmp.Or(o.Answer, m.Answer), cmp.Or(o.Effort, m.Effort)
	switch {
	case !taskName.MatchString(o.Task):
		return nil, "", errors.New("-task must be a short name in lower case")
	case o.Limit <= 0 || o.Minutes <= 0 || o.Steps <= 0:
		return nil, "", errors.New("every limit must be above zero")
	case !taskName.MatchString(o.Image):
		return nil, "", errors.New("-image is required")
	}
	text, err := os.ReadFile(o.TaskFile)
	if err != nil {
		return nil, "", fmt.Errorf("task text: %w", err)
	}
	key, err := keyFile(o.KeyDir, m)
	if err != nil {
		return nil, "", err
	}
	root, err := git(ctx, ".", "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, "", err
	}
	source := filepath.Join(strings.TrimSpace(root), "dev", "baseline")

	started := time.Now()
	res := &result{
		Run:  fmt.Sprintf("%s-%s-%s", o.Task, o.Model, started.Format("0102-150405")),
		Task: o.Task, Repo: o.Repo, Model: m.ID, Currency: m.Currency, Started: started.UTC(),
		LimitCost: o.Limit, LimitMinutes: o.Minutes, LimitSteps: o.Steps, LimitAnswer: o.Answer, Effort: o.Effort, Runtime: o.Runtime,
	}
	dir := filepath.Join(o.Out, res.Run)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "task.md"), text, 0o600); err != nil {
		return nil, "", err
	}

	work, err := os.MkdirTemp("", "tada-baseline-")
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = os.RemoveAll(work) }()
	checkout := filepath.Join(work, "repo")
	if _, err := git(ctx, ".", "clone", "--quiet", "--no-hardlinks", "--", o.Repo, checkout); err != nil {
		return nil, "", err
	}
	if _, err := git(ctx, checkout, "checkout", "--quiet", "--detach", o.Base); err != nil {
		return nil, "", err
	}
	commit, err := git(ctx, checkout, "rev-parse", "HEAD")
	if err != nil {
		return nil, "", err
	}
	res.BaseCommit = strings.TrimSpace(commit)
	// The agent does not learn where the repository came from, which can be a
	// path on this machine.
	if _, err := git(ctx, checkout, "remote", "remove", "origin"); err != nil {
		return nil, "", err
	}

	fmt.Println("building images ...")
	proxyImage, err := docker(ctx, "build", "--quiet", "--file", filepath.Join(source, "images", "proxy.Dockerfile"), strings.TrimSpace(root))
	if err != nil {
		return nil, "", err
	}
	res.SandboxImage, err = docker(ctx, "build", "--quiet", "--file", filepath.Join(source, "images", o.Image+".Dockerfile"), checkout)
	if err != nil {
		return nil, "", err
	}

	s := &sandbox{run: res.Run, dir: dir, model: m, opts: o, proxyImage: proxyImage, image: res.SandboxImage, key: key}
	defer s.remove()
	runErr := s.start(ctx)
	if runErr == nil {
		fmt.Printf("running %s; stop it with Ctrl-C or: baseline stop %s\n", res.Run, res.Run)
		runErr = s.follow(ctx, res, string(text))
	}
	res.Seconds = time.Since(started).Seconds()
	calls := readCalls(filepath.Join(dir, "calls.jsonl"), res)
	switch {
	case ctx.Err() != nil || s.gone():
		res.StoppedBy, runErr = "person", nil
	case calls == refusedLimit:
		res.StoppedBy = "cost limit"
	case res.StoppedBy != "":
	case runErr != nil || res.AgentStatus != "finished":
		res.StoppedBy = "error"
	default:
		res.StoppedBy = "agent"
		if res.lastCutOff {
			// OpenHands takes text without a tool call for the end of the work,
			// also when the limit per answer cut it off.
			res.StoppedBy = "answer limit"
		}
	}
	if runErr != nil {
		res.Error = runErr.Error()
	}
	// The patch is checked even after a problem, and after Ctrl-C.
	files, err := checkPatch(context.WithoutCancel(ctx), checkout, filepath.Join(dir, "patch.diff"))
	res.Files = files
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		res.PatchRefused = err.Error()
		if err := os.Rename(filepath.Join(dir, "patch.diff"), filepath.Join(dir, "patch.refused")); err != nil {
			return nil, "", err
		}
	}
	out, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return nil, "", err
	}
	return res, dir, os.WriteFile(filepath.Join(dir, "result.json"), append(out, '\n'), 0o600)
}

func keyFile(dir string, m model) (string, error) {
	path, err := filepath.Abs(filepath.Join(dir, m.Provider+".key"))
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("provider key: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s can be read by others; run: chmod 600 %s", path, path)
	}
	return path, nil
}

// readCalls adds up what the proxy recorded, and returns the last refusal.
func readCalls(path string, res *result) (refused string) {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	for lines := bufio.NewScanner(file); lines.Scan(); {
		var c call
		if json.Unmarshal(lines.Bytes(), &c) != nil {
			continue
		}
		if c.Refused != "" {
			refused = c.Refused
			continue
		}
		res.Calls++
		if c.Status != 200 {
			res.FailedCalls++
		}
		res.lastCutOff = c.StopReason == "max_tokens"
		if res.lastCutOff {
			res.CutOff++
		}
		res.Cost += c.Cost
		res.Usage.InputTokens += c.Usage.InputTokens
		res.Usage.CacheReadTokens += c.Usage.CacheReadTokens
		res.Usage.CacheWriteTokens += c.Usage.CacheWriteTokens
		res.Usage.CacheCreation.OneHour += c.Usage.CacheCreation.OneHour
		res.Usage.OutputTokens += c.Usage.OutputTokens
	}
	return refused
}

// sandbox is the containers and networks of one run.
type sandbox struct {
	run, dir, proxyImage, image, key string
	model                            model
	opts                             options
	token, session                   string
}

func (s *sandbox) name(part string) string { return "tada-baseline-" + s.run + "-" + part }

func (s *sandbox) start(ctx context.Context) error {
	s.token, s.session = randomHex(), randomHex()
	with := label + "=" + s.run
	// In an isolated network the host has no address, unlike with --internal
	// alone (ADR-0005).
	if _, err := docker(ctx, "network", "create", "--label", with, "--internal",
		"--opt", "com.docker.network.bridge.gateway_mode_ipv4=isolated", s.name("run")); err != nil {
		return err
	}
	if _, err := docker(ctx, "network", "create", "--label", with, s.name("out")); err != nil {
		return err
	}
	hardened := []string{"--detach", "--label", with, "--cap-drop", "ALL", "--security-opt", "no-new-privileges"}
	create := func(args ...string) error {
		_, err := docker(ctx, append(append([]string{"run"}, hardened...), args...)...)
		return err
	}
	user := fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())

	if s.model.Provider == "fake" {
		script, err := filepath.Abs(s.opts.Script)
		if err != nil {
			return err
		}
		if err := create("--name", s.name("fake"), "--network", s.name("out"), "--network-alias", "fake", "--user", user, "--read-only",
			"--mount", "type=bind,readonly,source="+script+",target=/script.json", s.proxyImage, "fake", "/script.json"); err != nil {
			return err
		}
	}
	// The run token is passed by name, so that it is not in the process list.
	if err := os.Setenv("RUN_TOKEN", s.token); err != nil {
		return err
	}
	if err := create("--name", s.name("proxy"), "--network", s.name("out"), "--user", user, "--read-only", "--env", "RUN_TOKEN",
		"--mount", "type=bind,readonly,source="+s.key+",target=/key",
		"--mount", "type=bind,source="+s.dir+",target=/run-data",
		s.proxyImage, "proxy", "-model", s.opts.Model, "-limit", fmt.Sprint(s.opts.Limit), "-effort", s.opts.Effort,
		"-lifetime", (time.Duration(s.opts.Minutes+10) * time.Minute).String()); err != nil {
		return err
	}
	if _, err := docker(ctx, "network", "connect", s.name("run"), s.name("proxy")); err != nil {
		return err
	}
	ip, err := docker(ctx, "inspect", "--format", `{{(index .NetworkSettings.Networks "`+s.name("run")+`").IPAddress}}`, s.name("proxy"))
	if err != nil {
		return err
	}

	// The server keeps its state in its working directory, so that must not be
	// the repository. No mounts, and no name server: the address of the proxy is in /etc/hosts.
	if err := os.Setenv("OH_SESSION_API_KEYS_0", s.session); err != nil {
		return err
	}
	runtime := []string{}
	if s.opts.Runtime != "" {
		runtime = []string{"--runtime", s.opts.Runtime}
	}
	if err := create(append(runtime, "--name", s.name("agent"), "--network", s.name("run"), "--add-host", "model:"+ip, "--dns", "0.0.0.0",
		"--cpus", "4", "--memory", "8g", "--memory-swap", "8g", "--pids-limit", "2048",
		"--env", "OH_SESSION_API_KEYS_0", "--env", "OH_ENABLE_VSCODE=false",
		"--workdir", "/home/openhands", s.image)...); err != nil {
		return err
	}
	for range 60 {
		if _, err = docker(ctx, "exec", s.name("agent"), "curl", "-sf", "localhost:8000/health"); err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("the agent server did not start: %w", err)
}

const instructions = `You work in the git repository in %s. Do the task below.

- Read AGENTS.md first if there is one, otherwise CLAUDE.md, and follow it.
- Run the tests that cover your change before you finish.
- Leave your changes in the working tree. A person reviews them and makes the commit.
- Do not change anything in .github/, .claude/, .mcp.json, AGENTS.md or CLAUDE.md.
- You have no internet access, and you cannot install packages. Everything that the repository needs is installed.
- Nobody can answer questions during the work. If the task cannot be done as described, say why and stop.

# Task

`

// follow starts the agent, waits for it and collects the results.
func (s *sandbox) follow(ctx context.Context, res *result, task string) error {
	llm := func(purpose string) map[string]any {
		settings := map[string]any{
			"model": "anthropic/" + s.model.ID, "base_url": "http://model:8080", "api_key": s.token,
			"usage_id": purpose, "stream": false,
		}
		if s.opts.Answer > 0 {
			settings["max_output_tokens"] = s.opts.Answer
			settings["timeout"] = 600 // seconds; a long answer takes minutes
		}
		return settings
	}
	agent := map[string]any{
		"kind": "Agent", "llm": llm("agent"),
		"tools":     []any{map[string]any{"name": "terminal"}, map[string]any{"name": "file_editor"}, map[string]any{"name": "task_tracker"}},
		"condenser": map[string]any{"kind": "LLMSummarizingCondenser", "llm": llm("condenser")},
	}
	var info struct {
		ID     string `json:"id"`
		Status string `json:"execution_status"`
	}
	if err := s.api(ctx, "POST", "/api/conversations", map[string]any{
		"workspace": map[string]any{"kind": "LocalWorkspace", "working_dir": workdir},
		"agent":     agent, "max_iterations": s.opts.Steps, "autotitle": false,
		"initial_message": map[string]any{
			"role": "user", "run": true,
			"content": []any{map[string]any{"type": "text", "text": fmt.Sprintf(instructions, workdir) + task}},
		},
	}, &info); err != nil {
		return err
	}
	agent["llm"].(map[string]any)["api_key"] = nil
	agent["condenser"].(map[string]any)["llm"].(map[string]any)["api_key"] = nil
	res.SettingsAgent = agent
	path := "/api/conversations/" + url.PathEscape(info.ID)

	deadline := time.Now().Add(time.Duration(s.opts.Minutes) * time.Minute)
	for failures := 0; ; {
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
		if ctx.Err() != nil {
			break
		}
		if err := s.api(ctx, "GET", path, nil, &info); err != nil {
			if failures++; failures > 5 || s.gone() {
				return err
			}
			continue
		}
		failures = 0
		res.AgentStatus = info.Status
		if info.Status != "running" && info.Status != "idle" {
			break
		}
		if time.Now().After(deadline) {
			res.StoppedBy = "time limit"
			break
		}
	}
	// Collect also after Ctrl-C. Without the proxy the agent can do no more.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	if _, err := docker(ctx, "rm", "--force", s.name("proxy")); err != nil {
		return err
	}
	return errors.Join(s.collectEvents(ctx, path), s.collectPatch(ctx, res.BaseCommit))
}

func (s *sandbox) collectEvents(ctx context.Context, path string) error {
	events, page := []json.RawMessage{}, ""
	for range 1000 {
		var answer struct {
			Items []json.RawMessage `json:"items"`
			Next  string            `json:"next_page_id"`
		}
		if err := s.api(ctx, "GET", path+"/events/search?limit=100&page_id="+url.QueryEscape(page), nil, &answer); err != nil {
			return err
		}
		events = append(events, answer.Items...)
		if page = answer.Next; page == "" {
			break
		}
	}
	data, err := json.Marshal(events)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, "events.json"), data, 0o600)
}

func (s *sandbox) collectPatch(ctx context.Context, base string) error {
	in := func(args ...string) (string, error) {
		return docker(ctx, append([]string{"exec", s.name("agent"), "git", "-C", workdir}, args...)...)
	}
	if _, err := in("add", "--all"); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "docker", "exec", s.name("agent"), "git", "-C", workdir,
		"diff", "--cached", "--binary", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-color", base)
	patch, err := output(cmd) // not trimmed, unlike docker()
	if err != nil || patch == "" {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, "patch.diff"), []byte(patch), 0o600)
}

// api calls the agent server. The host has no route to it, so curl runs in the
// sandbox. Everything that comes back counts as a claim of the agent.
// With -q, curl ignores the settings file that the agent can write.
func (s *sandbox) api(ctx context.Context, method, path string, body, answer any) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	args := []string{"exec", "--interactive", s.name("agent"), "curl", "-q", "-sS", "--fail-with-body", "--request", method,
		"--header", "X-Session-API-Key: " + s.session, "--header", "Content-Type: application/json"}
	cmd := exec.CommandContext(ctx, "docker")
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		cmd.Stdin = bytes.NewReader(data)
		args = append(args, "--data-binary", "@-")
	}
	cmd.Args = append(cmd.Args, append(args, "http://localhost:8000"+path)...)
	out, err := output(cmd)
	if err != nil {
		return fmt.Errorf("%s %s: %w %.1000s", method, path, err, out)
	}
	return json.Unmarshal([]byte(out), answer)
}

// gone tells whether somebody removed the sandbox with "stop".
func (s *sandbox) gone() bool {
	out, err := docker(context.Background(), "ps", "--quiet", "--filter", "name=^"+s.name("agent")+"$")
	return err == nil && out == ""
}

func (s *sandbox) remove() {
	if err := removeRun(context.Background(), s.run); err != nil {
		fmt.Fprintln(os.Stderr, "baseline: cleaning up:", err)
	}
}

func stopCommand(ctx context.Context, args []string) error {
	if len(args) > 1 {
		return errors.New("usage: stop [run]   (without a name: every run)")
	}
	run := ""
	if len(args) == 1 {
		run = args[0]
	}
	return removeRun(ctx, run)
}

// removeRun removes the containers and networks of one run, or of all.
func removeRun(ctx context.Context, run string) error {
	filter := "label=" + label
	if run != "" {
		filter += "=" + run
	}
	remove := func(list, remove []string) error {
		ids, err := docker(ctx, append(list, "--filter", filter)...)
		if err != nil || ids == "" {
			return err
		}
		_, err = docker(ctx, append(remove, strings.Fields(ids)...)...)
		return err
	}
	// "stop" and the runner itself can do this at the same time. One of them
	// then gets an error, and finds nothing left on the next try.
	var err error
	for range 10 {
		err = errors.Join(
			remove([]string{"ps", "--all", "--quiet"}, []string{"rm", "--force", "--volumes"}),
			remove([]string{"network", "ls", "--quiet"}, []string{"network", "rm", "--force"}))
		if err == nil || ctx.Err() != nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

func docker(ctx context.Context, args ...string) (string, error) {
	out, err := output(exec.CommandContext(ctx, "docker", args...))
	return strings.TrimSpace(out), err
}

func randomHex() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b) // never fails
	return hex.EncodeToString(b)
}
