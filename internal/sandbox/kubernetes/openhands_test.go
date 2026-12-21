//go:build kubernetes

package kubernetes_test

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"tada/internal/runtoken"
	"tada/internal/sandbox"
)

const model = "claude-sonnet-5-5"

// TestOpenHands runs OpenHands in a sandbox against the real model-gateway in
// the mode fake, as dev/agentrun does with Docker, and checks its fix of the
// fixture go-stockroom with the hidden test. dev/kind/gvisor.sh sets it up:
// the image of the agent, a checkout of the fixture, and a Postgres with the
// schema. It replaces the stand-in of model-gateway, so it runs last.
func TestOpenHands(t *testing.T) {
	agent, repo := os.Getenv("SANDBOX_TEST_AGENT_IMAGE"), os.Getenv("SANDBOX_TEST_REPO")
	if agent == "" {
		t.Skip("needs AGENT=1 in dev/kind/sandbox-test.sh, as dev/kind/gvisor.sh sets it")
	}
	w := newWorld(t)

	// A run in the database, which the gateway checks for every call.
	db, err := pgx.Connect(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close(context.Background()) })
	id := uuid.New()
	for _, sql := range []string{
		`INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'sandbox-test', $1::uuid::text, 'sandbox-test')`,
		`INSERT INTO repositories (id, staging_name, product_name, data_level, data_level_set_by, data_level_set_at, data_level_reason)
			VALUES ($1, $1::uuid::text, $1::uuid::text, 'none', 'sandbox-test', now(), 'test')`,
		`INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 't', 'b', $1)`,
		`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
			VALUES ($1, $1, 'running', 't', 'b', repeat('a', 40), 10000000, $1)`,
		`INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')`,
	} {
		_, err := db.Exec(t.Context(), sql, id)
		require.NoError(t, err, sql)
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "public.pem"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}), 0o644))
	kubectl(t, "--namespace", w.services, "create", "configmap", "gateway-key", "--from-file", filepath.Join(dir, "public.pem"))
	kubectl(t, "--namespace", w.services, "create", "configmap", "gateway-scripts", "--from-file", "../../../dev/fakes/model")
	kubectl(t, "--namespace", w.services, "delete", "pod", "model-gateway", "--wait")
	gateway := map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": "gateway", "labels": map[string]any{"app": "model-gateway"}},
		"spec": map[string]any{
			"automountServiceAccountToken": false, "enableServiceLinks": false,
			"containers": []any{map[string]any{
				"name": "gateway", "image": os.Getenv("SANDBOX_IMAGE"), "command": []string{"model-gateway"},
				"env": []any{
					map[string]any{"name": "DATABASE_URL", "value": os.Getenv("SANDBOX_TEST_GATEWAY_DATABASE")},
					map[string]any{"name": "RUN_TOKEN_KEYS", "value": "/key/public.pem"},
					map[string]any{"name": "PROVIDER_KEYS", "value": "/keys"},
					map[string]any{"name": "GATEWAY_MODES", "value": "fake"},
					map[string]any{"name": "FAKE_SCRIPTS", "value": "/scripts"},
				},
				"readinessProbe": map[string]any{"httpGet": map[string]any{"path": "/healthz", "port": 8080}, "periodSeconds": 1},
				"volumeMounts": []any{
					map[string]any{"name": "key", "mountPath": "/key"}, map[string]any{"name": "scripts", "mountPath": "/scripts"},
					map[string]any{"name": "keys", "mountPath": "/keys"},
				},
			}},
			"volumes": []any{
				map[string]any{"name": "key", "configMap": map[string]any{"name": "gateway-key"}},
				map[string]any{"name": "scripts", "configMap": map[string]any{"name": "gateway-scripts"}},
				map[string]any{"name": "keys", "emptyDir": map[string]any{}},
			},
		},
	}
	data, err := json.Marshal(gateway)
	require.NoError(t, err)
	out, err := try(string(data), "--namespace", w.services, "create", "--filename", "-")
	require.NoError(t, err, out)
	if out, err := try("", "--namespace", w.services, "wait", "--for=condition=Ready", "pod/gateway", "--timeout=120s"); err != nil {
		logs, _ := try("", "--namespace", w.services, "logs", "gateway")
		t.Fatalf("model-gateway does not start: %s\n%s", out, logs)
	}

	// As internal/agentrun gives them to an agent; smaller, for a laptop.
	p := w.new(t)
	spec := sandbox.Spec{Lifetime: 30 * time.Minute, Services: []string{"model-gateway"}, Container: sandbox.Container{
		Image: agent, User: 10001,
		Env: map[string]string{
			"HOME": "/home/openhands", "OH_ENABLE_VSCODE": "false", "OH_PRELOAD_TOOLS": "false", "OPENHANDS_SUPPRESS_BANNER": "1", "LC_ALL": "C.UTF-8",
			"GOCACHE": "/home/openhands/.cache/go", "GOTMPDIR": "/tmp",
		},
		Limits: sandbox.Limits{CPU: 2, Memory: 2 << 30, Processes: 1000},
		Writable: []sandbox.Dir{
			{Path: "/tmp", Size: 768 << 20}, {Path: "/home/openhands", Size: 512 << 20}, {Path: "/workspace/repo", Size: 256 << 20},
		},
	}}
	started := time.Now()
	require.NoError(t, p.Create(t.Context(), "openhands", spec))
	remove(t, p, "openhands")
	t.Logf("created in %s", time.Since(started).Round(time.Second))
	require.Contains(t, shell(t, p, "openhands", "cat /proc/version", nil), "gvisor")

	// The writable directory hides the copy in the image, so the checkout comes
	// in through Exec. It is the working directory of the image, which the
	// runtime would otherwise make, for root.
	reader, writer := io.Pipe()
	go func() { writer.CloseWithError(tarDir(writer, repo)) }()
	shell(t, p, "openhands", "tar -x -C /workspace/repo && git -C /workspace/repo status --short", reader)
	require.Eventually(t, func() bool {
		_, code := run(t, p, "openhands", "curl -sf --fail-early localhost:8000/health http://model-gateway:8080/healthz")
		return code == 0
	}, 5*time.Minute, 2*time.Second, "OpenHands or model-gateway does not answer")
	t.Logf("OpenHands answers after %s", time.Since(started).Round(time.Second))

	token, err := runtoken.Sign(key, runtoken.ModelGateway, time.Hour, runtoken.Claims{
		RunID: id, StepID: id, Models: []string{model}, Mode: runtoken.Fake, Script: "stockroom-fix",
	})
	require.NoError(t, err)
	api := func(method, path string, body, answer any) {
		t.Helper()
		data, err := json.Marshal(body)
		require.NoError(t, err)
		out := shell(t, p, "openhands", "curl -q -sS --fail-with-body --request "+method+
			" --header 'Content-Type: application/json' --data-binary @- http://localhost:8000"+path, strings.NewReader(string(data)))
		require.NoError(t, json.Unmarshal([]byte(out), answer), out)
	}
	var info struct {
		ID     string `json:"id"`
		Status string `json:"execution_status"`
	}
	api("POST", "/api/conversations", map[string]any{
		"workspace": map[string]any{"kind": "LocalWorkspace", "working_dir": "/workspace/repo"},
		"agent": map[string]any{
			"kind":  "Agent",
			"llm":   map[string]any{"model": "anthropic/" + model, "base_url": "http://model-gateway:8080", "api_key": token, "usage_id": "agent", "stream": false, "max_output_tokens": 4000},
			"tools": []any{map[string]any{"name": "terminal"}, map[string]any{"name": "file_editor"}},
		},
		"max_iterations": 20, "autotitle": false,
		"initial_message": map[string]any{"role": "user", "run": true, "content": []any{map[string]any{"type": "text", "text": "Fix the report."}}},
	}, &info)
	for start := time.Now(); info.Status == "running" || info.Status == "idle" || info.Status == ""; time.Sleep(2 * time.Second) {
		require.Less(t, time.Since(start), 10*time.Minute, "the agent does not end")
		api("GET", "/api/conversations/"+info.ID, nil, &info)
	}
	t.Logf("the agent ended after %s: %s", time.Since(started).Round(time.Second), info.Status)

	patch := shell(t, p, "openhands", "cd /workspace/repo && git add --all && git diff --cached", nil)
	require.Contains(t, patch, "+\treturn (total + size - 1) / size", "wrong patch")
	hidden, err := os.ReadFile("../../../dev/fixtures/go-stockroom/bug/reproduction.patch")
	require.NoError(t, err)
	t.Log(shell(t, p, "openhands", "cd /workspace/repo && git apply && go test -run '^TestLastPageMayBeShorter$' ./internal/page", strings.NewReader(string(hidden))))

	var calls int
	require.NoError(t, db.QueryRow(t.Context(), `SELECT count(*) FROM model_calls WHERE step_id = $1 AND provider = 'fake' AND status = 'succeeded'`, id).Scan(&calls))
	require.Equal(t, 4, calls, "calls of the model through the gateway")
}

// shell runs a script in the sandbox, which must succeed, and returns what it printed.
func shell(t *testing.T, p sandbox.Provider, id, script string, stdin io.Reader) string {
	t.Helper()
	var out strings.Builder
	code, err := p.Exec(t.Context(), id, sandbox.Command{Args: []string{"sh", "-c", script}, Stdin: stdin, Stdout: &out, Stderr: &out})
	require.NoError(t, err)
	require.Zero(t, code, "%s: %s", script, out.String())
	return out.String()
}

// tarDir writes a directory as a tar archive, with its .git.
func tarDir(w io.Writer, dir string) error {
	archive := tar.NewWriter(w)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name, header.Uid, header.Gid, header.Uname, header.Gname = filepath.ToSlash(name), 0, 0, "", ""
		if err := archive.WriteHeader(header); err != nil || !info.Mode().IsRegular() {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.Copy(archive, file)
		return errors.Join(err, file.Close())
	})
	if err != nil {
		return err
	}
	return archive.Close()
}
