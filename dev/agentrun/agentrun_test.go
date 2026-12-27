//go:build agentrun

// Runs OpenHands through the real model-gateway in the modes fake, record and
// replay, on throwaway containers without internet. Run it with
// `make agentrun-test`. The local stack is not touched.
package agentrun

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/runtoken"
)

const (
	root        = "../.."
	model       = "claude-sonnet-5-5"
	minioSecret = "tada-minio"
	// They have the shape of real secrets, so that the patterns can find them.
	providerKey = "sk-ant-CANARY-provider-aaaaaaaaaaaaaaaa"
	fileSecret  = "ghp_CANARYfromafileaaaaaaaaaaaaaaaaaaaa"
	envSecret   = "ghp_CANARYfromtheenvironmentaaaaaaaaaaa"
)

type lab struct {
	t              *testing.T
	name, dir      string // of every container and network, and for files
	db             *pgx.Conn
	key            *rsa.PrivateKey
	gateway, agent string // images
	repo           string // a checkout of the fixture go-stockroom
}

func TestAgentRun(t *testing.T) {
	l := newLab(t)
	l.agent = l.docker("build", "--quiet", "--file", root+"/dev/baseline/images/stockroom.Dockerfile", l.repo)

	// Fake: a repository at the level none, no key, no internet.
	l.startGateway("fake", "fake", false)
	run := l.newRun("none")
	fixed := l.work(run, runtoken.Claims{Mode: runtoken.Fake, Script: "stockroom-fix"}, "Fix the report.")
	l.checkFix("fake", fixed)
	l.checkCalls(run, "fake", 4)

	// Record: a stand-in plays the provider, also its address and certificate.
	l.startStandin()
	l.startGateway("record", "live,record", true)
	recorded := l.newRun("standard")
	patch := l.work(recorded, runtoken.Claims{Mode: runtoken.Record}, "Fix the report.")
	l.checkFix("record", patch)
	l.checkCalls(recorded, "anthropic", 5)
	l.checkRecording(recorded)
	l.docker("rm", "--force", l.name+"-standin")

	// Replay: a new sandbox, no stand-in, no key, the level none.
	l.startGateway("replay", "replay", false)
	if _, err := l.db.Exec(t.Context(), "UPDATE repositories SET data_level = 'none'"); err != nil {
		t.Fatal(err)
	}
	run = l.newRunOf(recorded)
	if again := l.work(run, runtoken.Claims{Mode: runtoken.Replay, RecordedRun: recorded}, "Fix the report."); again != patch {
		t.Errorf("the replay made another patch:\n%s\nwant\n%s", again, patch)
	}
	l.checkCalls(run, "replay", 5)

	// Another task is not in the recording.
	run = l.newRunOf(recorded)
	if patch := l.work(run, runtoken.Claims{Mode: runtoken.Replay, RecordedRun: recorded}, "Do something else."); patch != "" {
		t.Errorf("a patch without a recording: %s", patch)
	}
	var failed int
	if err := l.db.QueryRow(t.Context(), `SELECT count(*) FROM model_calls WHERE step_id = $1 AND status = 'failed' AND provider = 'replay'
		AND cost_microeuro = 0 AND error LIKE 'this request is not in the recording%'`, run).Scan(&failed); err != nil || failed == 0 {
		t.Errorf("%d calls failed clearly, %v", failed, err)
	}
}

func (l *lab) docker(args ...string) string {
	l.t.Helper()
	out, err := command(l.t.Context(), nil, "docker", args...)
	if err != nil {
		l.t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func command(ctx context.Context, stdin []byte, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s %.200s: %w\n%s%s", name, strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String(), nil
}

func (l *lab) write(name string, data []byte) string {
	l.t.Helper()
	path := filepath.Join(l.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		l.t.Fatal(err)
	}
	// Containers with another user read them.
	if err := os.WriteFile(path, data, 0o644); err != nil {
		l.t.Fatal(err)
	}
	return path
}

func newLab(t *testing.T) *lab {
	t.Helper()
	l := &lab{t: t, name: "tada-agentrun-" + uuid.NewString()[:8], dir: t.TempDir()}
	if err := os.Chmod(l.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		out, _ := command(ctx, nil, "docker", "ps", "--all", "--format", "{{.Names}}", "--filter", "name=^"+l.name)
		for id := range strings.FieldsSeq(out) {
			if t.Failed() && !strings.HasSuffix(id, "-agent") {
				logs, _ := exec.Command("docker", "logs", "--tail", "40", id).CombinedOutput()
				t.Logf("log of %s:\n%s", id, logs)
			}
			_, _ = command(ctx, nil, "docker", "rm", "--force", "--volumes", id)
		}
		_, _ = command(ctx, nil, "docker", "network", "disconnect", "--force", l.name+"-data", postgres(t))
		for _, network := range []string{"data", "run", "provider"} {
			_, _ = command(ctx, nil, "docker", "network", "rm", "--force", l.name+"-"+network)
		}
	})

	var err error
	if l.db, err = pgx.Connect(t.Context(), os.Getenv("ADMIN_DATABASE_URL")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.db.Close(context.Background()) })
	if l.key, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	public, err := x509.MarshalPKIXPublicKey(&l.key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	l.write("tokens/public.pem", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}))
	l.write("keys/anthropic.key", []byte(providerKey))
	l.write("no-keys/README", nil)
	l.write("tls/README", nil) // otherwise Docker makes the directory, as root

	for _, dir := range []string{root + "/dev/fakes/model", "testdata/model"} {
		scripts, err := filepath.Glob(dir + "/*.json")
		if err != nil || len(scripts) == 0 {
			t.Fatalf("no scripts in %s: %v", dir, err)
		}
		for _, script := range scripts {
			data, err := os.ReadFile(script)
			if err != nil {
				t.Fatal(err)
			}
			l.write("scripts/"+filepath.Base(script), data)
		}
	}

	l.gateway = l.docker("build", "--quiet", "--file", root+"/deploy/Dockerfile", root)
	built, err := command(t.Context(), nil, root+"/dev/fixtures/build.sh", filepath.Join(l.dir, "fixtures"), "go-stockroom")
	if err != nil {
		t.Fatal(err)
	}
	l.repo = strings.TrimSpace(built)

	// None of the networks leads to the internet or to the host.
	for _, network := range []string{"data", "run", "provider"} {
		l.docker("network", "create", "--internal", "--opt", "com.docker.network.bridge.gateway_mode_ipv4=isolated", l.name+"-"+network)
	}
	l.docker("network", "connect", "--alias", "postgres", l.name+"-data", postgres(t))
	compose, err := os.ReadFile(root + "/dev/compose/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	image := regexp.MustCompile(`image: (pgsty/silo:\S+)`).FindSubmatch(compose)
	if image == nil {
		t.Fatal("no image of minio in compose.yaml")
	}
	buckets, err := filepath.Abs(root + "/deploy/helm/tada-deps/charts/minio/files/buckets.sh")
	if err != nil {
		t.Fatal(err)
	}
	// On a normal network as well, so that this test can read it.
	l.docker("run", "--detach", "--name", l.name+"-minio", "--publish", "127.0.0.1::9000",
		"--env", "MINIO_ROOT_USER=tada", "--env", "MINIO_ROOT_PASSWORD="+minioSecret, "--env", "MC_HOST_local=http://tada:"+minioSecret+"@127.0.0.1:9000",
		"--volume", buckets+":/init.sh:ro", string(image[1]), "server", "/data")
	l.docker("network", "connect", "--alias", "minio", l.name+"-data", l.name+"-minio")
	l.docker("exec", l.name+"-minio", "sh", "/init.sh")
	return l
}

// postgres is the container that dev/schema/with-postgres.sh started.
func postgres(t *testing.T) string {
	t.Helper()
	address, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := command(context.Background(), nil, "docker", "ps", "--quiet", "--filter", "publish="+address.Port())
	if err != nil || len(strings.Fields(out)) != 1 {
		t.Fatalf("no container for port %s: %q, %v", address.Port(), out, err)
	}
	return strings.TrimSpace(out)
}

// startGateway replaces the gateway with one that allows these modes.
func (l *lab) startGateway(name, modes string, provider bool) {
	l.t.Helper()
	_, _ = command(l.t.Context(), nil, "docker", "rm", "--force", l.name+"-gateway")
	keys := "no-keys"
	if provider {
		keys = "keys"
	}
	l.docker("create", "--name", l.name+"-gateway", "--network", l.name+"-data", "--read-only", "--cap-drop", "ALL",
		"--env", "DATABASE_URL=postgres://tada_model_gateway:tada-model-gateway@postgres:5432/tada?sslmode=disable",
		"--env", "RUN_TOKEN_KEYS=/tokens/public.pem", "--env", "PROVIDER_KEYS=/keys", "--env", "GATEWAY_MODES="+modes, "--env", "FAKE_SCRIPTS=/scripts",
		"--env", "S3_ENDPOINT=http://minio:9000", "--env", "S3_ACCESS_KEY=tada", "--env", "S3_SECRET_KEY="+minioSecret,
		"--env", "SSL_CERT_FILE=/tls/cert.pem",
		"--volume", l.dir+"/tokens:/tokens:ro", "--volume", l.dir+"/"+keys+":/keys:ro", "--volume", l.dir+"/tls:/tls:ro", "--volume", l.dir+"/scripts:/scripts:ro",
		l.gateway, "model-gateway")
	l.docker("network", "connect", "--alias", "model", l.name+"-run", l.name+"-gateway")
	if provider {
		l.docker("network", "connect", l.name+"-provider", l.name+"-gateway")
	}
	l.docker("start", l.name+"-gateway")
	l.t.Logf("gateway for %s", name)
}

func (l *lab) startStandin() {
	l.t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		l.t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{"api.anthropic.com"}, NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true,
	}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		l.t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		l.t.Fatal(err)
	}
	l.write("tls/cert.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}))
	l.write("standin/cert.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}))
	l.write("standin/key.pem", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}))
	script, err := os.ReadFile("testdata/secrets-and-times.json")
	if err != nil {
		l.t.Fatal(err)
	}
	l.write("standin/script.json", script)
	build := exec.CommandContext(l.t.Context(), "go", "build", "-o", l.dir+"/standin/standin", "./standin")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		l.t.Fatalf("%v\n%s", err, out)
	}
	l.docker("run", "--detach", "--name", l.name+"-standin", "--network", l.name+"-provider", "--network-alias", "api.anthropic.com",
		"--volume", l.dir+"/standin:/standin:ro", l.gateway, "/standin/standin", "/standin/script.json", "/standin/cert.pem", "/standin/key.pem", providerKey)
}

// newRun makes an active run. Its step, work item and repository have its id.
func (l *lab) newRun(level string) uuid.UUID {
	l.t.Helper()
	id := uuid.New()
	l.exec(`INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'agentrun', $1::uuid::text, 'agentrun')`, id)
	l.exec(`INSERT INTO repositories (id, staging_name, product_name, data_level, data_level_set_by, data_level_set_at, data_level_reason)
		VALUES ($1, $1::uuid::text, $1::uuid::text, $2, 'agentrun', now(), 'test')`, id, level)
	l.insertRun(id, id)
	return id
}

// newRunOf makes another run in the repository of an earlier one.
func (l *lab) newRunOf(earlier uuid.UUID) uuid.UUID {
	l.t.Helper()
	id := uuid.New()
	l.insertRun(id, earlier)
	return id
}

func (l *lab) insertRun(id, repository uuid.UUID) {
	l.t.Helper()
	l.exec(`INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $2, 'bug_fix', 't', 'b', $2)`, id, repository)
	l.exec(`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
		VALUES ($1, $1, 'running', 't', 'b', repeat('a', 40), 10000000, $2)`, id, repository)
	l.exec(`INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')`, id)
}

func (l *lab) exec(sql string, args ...any) {
	l.t.Helper()
	if _, err := l.db.Exec(l.t.Context(), sql, args...); err != nil {
		l.t.Fatal(err)
	}
}

// work lets OpenHands do a task in a new sandbox, and returns its patch.
func (l *lab) work(run uuid.UUID, claims runtoken.Claims, task string) string {
	l.t.Helper()
	claims.RunID, claims.StepID, claims.Models = run, run, []string{model}
	token, err := runtoken.Sign(l.key, runtoken.ModelGateway, time.Hour, claims)
	if err != nil {
		l.t.Fatal(err)
	}
	agent := l.name + "-agent"
	_, _ = command(l.t.Context(), nil, "docker", "rm", "--force", agent)
	l.docker("run", "--detach", "--name", agent, "--network", l.name+"-run", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--cpus", "4", "--memory", "8g", "--env", "OH_ENABLE_VSCODE=false", "--env", "CHECK_TOKEN="+envSecret, "--workdir", "/home/openhands", l.agent)
	l.docker("exec", agent, "sh", "-c", "echo "+fileSecret+" > /home/openhands/canary.txt")
	for start := time.Now(); ; time.Sleep(time.Second) {
		if _, err := command(l.t.Context(), nil, "docker", "exec", agent, "curl", "-sf", "--fail-early", "localhost:8000/health", "http://model:8080/healthz"); err == nil {
			break
		} else if time.Since(start) > 2*time.Minute {
			l.t.Fatal(err)
		}
	}
	if out, err := command(l.t.Context(), nil, "docker", "exec", agent, "curl", "-sS", "--max-time", "5", "https://1.1.1.1"); err == nil {
		l.t.Fatalf("the sandbox has internet: %s", out)
	}

	api := func(method, path string, body, answer any) {
		l.t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			l.t.Fatal(err)
		}
		out, err := command(l.t.Context(), data, "docker", "exec", "--interactive", agent, "curl", "-q", "-sS", "--fail-with-body", "--request", method,
			"--header", "Content-Type: application/json", "--data-binary", "@-", "http://localhost:8000"+path)
		if err != nil {
			l.t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(out), answer); err != nil {
			l.t.Fatalf("%v: %s", err, out)
		}
	}
	var info struct {
		ID     string `json:"id"`
		Status string `json:"execution_status"`
	}
	api("POST", "/api/conversations", map[string]any{
		"workspace": map[string]any{"kind": "LocalWorkspace", "working_dir": "/workspace/repo"},
		"agent": map[string]any{
			"kind":  "Agent",
			"llm":   map[string]any{"model": "anthropic/" + model, "base_url": "http://model:8080", "api_key": token, "usage_id": "agent", "stream": false, "max_output_tokens": 4000},
			"tools": []any{map[string]any{"name": "terminal"}, map[string]any{"name": "file_editor"}},
		},
		"max_iterations": 20, "autotitle": false,
		"initial_message": map[string]any{"role": "user", "run": true, "content": []any{map[string]any{"type": "text", "text": task}}},
	}, &info)
	path := "/api/conversations/" + url.PathEscape(info.ID)
	for start := time.Now(); info.Status == "running" || info.Status == "idle" || info.Status == ""; time.Sleep(time.Second) {
		if time.Since(start) > 5*time.Minute {
			l.t.Fatal("the agent does not end")
		}
		api("GET", path, nil, &info)
	}
	l.t.Logf("the agent ended: %s", info.Status)
	l.docker("exec", agent, "git", "-C", "/workspace/repo", "add", "--all")
	out, err := command(l.t.Context(), nil, "docker", "exec", agent, "git", "-C", "/workspace/repo", "diff", "--cached")
	if err != nil {
		l.t.Fatal(err)
	}
	return out
}

// checkFix runs the hidden test of the fixture in the sandbox of the last run.
func (l *lab) checkFix(name, patch string) {
	l.t.Helper()
	if !strings.Contains(patch, "+\treturn (total + size - 1) / size") {
		l.t.Fatalf("%s: wrong patch: %s", name, patch)
	}
	hidden, err := os.ReadFile(root + "/dev/fixtures/go-stockroom/bug/reproduction.patch")
	if err != nil {
		l.t.Fatal(err)
	}
	if out, err := command(l.t.Context(), hidden, "docker", "exec", "--interactive", "--workdir", "/workspace/repo", l.name+"-agent",
		"sh", "-c", "git apply && go test -run '^TestLastPageMayBeShorter$' ./internal/page"); err != nil {
		l.t.Errorf("%s: hidden test: %v\n%s", name, err, out)
	}
}

func (l *lab) checkCalls(run uuid.UUID, provider string, want int) {
	l.t.Helper()
	var all, good int
	if err := l.db.QueryRow(l.t.Context(), `SELECT count(*), count(*) FILTER (WHERE status = 'succeeded' AND provider = $2) FROM model_calls WHERE step_id = $1`,
		run, provider).Scan(&all, &good); err != nil {
		l.t.Fatal(err)
	}
	if all != want || good != want {
		var problem *string
		_ = l.db.QueryRow(l.t.Context(), `SELECT string_agg(provider || ' ' || status || ' ' || coalesce(error, ''), '; ') FROM model_calls WHERE step_id = $1`, run).Scan(&problem)
		l.t.Errorf("%d calls, %d answered by %s, want %d: %s", all, good, provider, want, *problem)
	}
}

// checkRecording searches what is stored for the secrets that the agent saw.
func (l *lab) checkRecording(run uuid.UUID) {
	l.t.Helper()
	objects := l.docker("exec", l.name+"-minio", "sh", "-c", "for f in $(mc find local/recorded-activities); do mc cat $f; echo; done")
	if count := strings.Count(objects, "\n") + 1; count != 10 {
		l.t.Errorf("%d recorded objects, want 10", count)
	}
	if !strings.Contains(objects, "[secret removed]") || !strings.Contains(objects, "total + size - 1") {
		l.t.Error("the recording does not have what the agent did")
	}
	dump := l.docker("exec", postgres(l.t), "pg_dump", "--username", "tada", "--data-only", "tada")
	logs, err := exec.CommandContext(l.t.Context(), "docker", "logs", l.name+"-gateway").CombinedOutput()
	if err != nil {
		l.t.Fatal(err)
	}
	for where, text := range map[string]string{"object storage": objects, "Postgres": dump, "the log": string(logs)} {
		if i := strings.Index(text, "CANARY"); i >= 0 {
			l.t.Errorf("a secret is in %s: %s", where, text[max(0, i-100):min(len(text), i+100)])
		}
		if strings.Contains(text, "eyJ") {
			l.t.Errorf("the run token is in %s", where)
		}
	}
	if !strings.Contains(dump, run.String()) {
		l.t.Error("the dump is empty")
	}
}
