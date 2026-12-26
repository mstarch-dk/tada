// Package agentrunner is what agent-runner does inside a sandbox. It runs as
// the same user as the agent, so it protects nothing: it only saves
// orchestrator-worker from depending on the tools of an image. The worker is
// the only caller, through sandbox.Provider.Exec.
package agentrunner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"tada/internal/executor"
)

// stateDir has what agent-runner must remember.
func stateDir() string { return filepath.Join(executor.Home, ".tada") }

// Main runs one operation. Except for init, a request in JSON comes from in,
// and an answer in JSON goes to out.
func Main(version string, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: agent-runner init|prepare|patch|http|spawn|read|send|fake-agent")
	}
	operation, args := args[0], args[1:]
	answer := func(v any, err error) error {
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(v)
	}
	switch operation {
	case "init":
		return initProcess(args)
	case "prepare":
		var source executor.Source
		if err := json.NewDecoder(in).Decode(&source); err != nil {
			return err
		}
		return answer(prepare(workspace{repo: executor.Repo, state: stateDir(), home: executor.Home}, source, version))
	case "patch":
		return answer(patch(workspace{repo: executor.Repo, state: stateDir(), home: executor.Home}, maxPatch))
	case "http":
		var request Request
		if err := json.NewDecoder(in).Decode(&request); err != nil {
			return err
		}
		return answer(call(request))
	case "spawn", "read", "send":
		var p Process
		if err := json.NewDecoder(in).Decode(&p); err != nil {
			return err
		}
		dir := filepath.Join(stateDir(), "process")
		switch operation {
		case "spawn":
			return answer(struct{}{}, spawn(dir, p))
		case "read":
			return answer(read(dir, p.Offset))
		}
		return answer(struct{}{}, send(dir, p.Line))
	case "fake-agent":
		return fakeAgent(in, out, filepath.Join(stateDir(), "process", inboxFile))
	}
	return fmt.Errorf("unknown operation %q", operation)
}

// Request to the agent's server in the sandbox.
type Request struct {
	Method, URL string
	Body        json.RawMessage `json:",omitempty"`
}

// Response of the agent's server. Status is 0 if nobody answered.
type Response struct {
	Status int
	Body   []byte
}

// call has no settings from outside: no proxy, no file that the agent can
// write, and no redirect.
func call(r Request) (Response, error) {
	req, err := http.NewRequest(r.Method, r.URL, bytes.NewReader(r.Body)) //nolint:noctx // the client has a time limit
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{
		Timeout: 2 * time.Minute, Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if errors.Is(err, syscall.ECONNREFUSED) {
		return Response{}, nil // it is still starting
	}
	if err != nil {
		return Response{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 40<<20))
	return Response{Status: resp.StatusCode, Body: body}, err
}

// initProcess is process 1 of the sandbox. It starts the agent's server, if
// there is one, and collects processes that lost their parent. It ends with the
// server, and then the sandbox ends too.
func initProcess(args []string) error {
	for _, dir := range []string{stateDir(), executor.Repo} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	// Without these control characters in the output of commands, which a model
	// would have to read.
	if err := os.WriteFile(filepath.Join(executor.Home, ".inputrc"), []byte("set enable-bracketed-paste off\n"), 0o600); err != nil {
		return err
	}
	// The server finds tmux there, which not every image has.
	if err := os.Setenv("PATH", os.Getenv("PATH")+":/opt/tada/bin"); err != nil {
		return err
	}
	child := 0
	if len(args) > 0 {
		cmd := exec.Command(args[0], args[1:]...) //nolint:noctx // it lives as long as the sandbox
		cmd.Stdout, cmd.Stderr, cmd.Dir = os.Stdout, os.Stderr, executor.Home
		if err := cmd.Start(); err != nil {
			return err
		}
		child = cmd.Process.Pid
	}
	signals := make(chan os.Signal, 16)
	signal.Notify(signals, syscall.SIGCHLD, syscall.SIGTERM, syscall.SIGINT)
	// A signal can be lost when several children end at once.
	tick := time.NewTicker(10 * time.Second)
	for {
		for {
			var status syscall.WaitStatus
			pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
			if err != nil || pid <= 0 {
				break
			}
			if pid == child {
				if status.Signaled() {
					os.Exit(128 + int(status.Signal()))
				}
				os.Exit(status.ExitStatus())
			}
		}
		select {
		case s := <-signals:
			if s != syscall.SIGCHLD {
				return nil // ends the container, and with it everything in it
			}
		case <-tick.C:
		}
	}
}
