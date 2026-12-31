package environment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// CI is what the workflows of a repository can reach. Code that an agent
// pushes can run there, so a secret of CI is a secret of the agent.
type CI struct {
	// Secrets that were found, with the place. One is enough to block the
	// repository.
	Secrets []string
	// Rights of the token that each workflow gets, above reading. It is no
	// secret, because it ends with the job, but a person should know.
	Rights []string
	// Elsewhere are secrets and rights of workflows that no branch and no pull
	// request of tada can start. They do not block, but a person should know.
	Elsewhere []string
	// HostAsked says whether the git host listed its secrets. Without that, only
	// those that a workflow names are known.
	HostAsked bool
	// Required are the names of the checks that the git host demands before a merge.
	Required []string
}

var (
	expression   = regexp.MustCompile(`(?s)\$\{\{(.*?)\}\}`)
	secretsName  = regexp.MustCompile(`(?i)\bsecrets\b(?:\s*\.\s*([A-Za-z_][A-Za-z0-9_]*))?`)
	githubPrefix = "https://github.com/"
)

// Branches is what the names of tada's branches on the product begin with.
const Branches = "tada/"

// scanCI reads the workflows of a commit. What a workflow has counts only if a
// branch or a pull request of tada can start it, as in WorkflowReach.
func scanCI(ctx context.Context, source *Source, commit string) (CI, error) {
	files, err := source.files(ctx, commit, ".github/workflows", ".forgejo/workflows", ".gitea/workflows", ".github/actions")
	if err != nil {
		return CI{}, err
	}
	var ci CI
	for _, file := range files {
		if ext := path.Ext(file); ext != ".yml" && ext != ".yaml" {
			continue
		}
		content, err := source.read(ctx, commit, file)
		if err != nil {
			return CI{}, err
		}
		starts, err := reachable(content, Branches)
		if err != nil {
			return CI{}, fmt.Errorf("%s: %w", file, err)
		}
		secrets, rights, err := scanWorkflow(content)
		if err != nil {
			return CI{}, fmt.Errorf("%s: %w", file, err)
		}
		if !starts {
			for _, entry := range slices.Concat(secrets, rights) {
				ci.Elsewhere = append(ci.Elsewhere, entry+" in "+file)
			}
			continue
		}
		for _, secret := range secrets {
			ci.Secrets = append(ci.Secrets, secret+" in "+file)
		}
		for _, right := range rights {
			ci.Rights = append(ci.Rights, right+" in "+file)
		}
	}
	return ci, nil
}

// scanWorkflow finds what a workflow asks for. Comments do not count.
func scanWorkflow(content []byte) (secrets, rights []string, err error) {
	add := func(list *[]string, entry string) {
		if !slices.Contains(*list, entry) {
			*list = append(*list, entry)
		}
	}
	inText := func(text string) {
		for _, match := range secretsName.FindAllStringSubmatch(text, -1) {
			switch name := match[1]; {
			case strings.EqualFold(name, "GITHUB_TOKEN"):
			case name == "": // secrets[...] or toJSON(secrets)
				add(&secrets, "all secrets")
			default:
				add(&secrets, name)
			}
		}
	}
	var walk func(node *yaml.Node, key string)
	walk = func(node *yaml.Node, key string) {
		switch node.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(node.Content); i += 2 {
				name, value := node.Content[i].Value, node.Content[i+1]
				switch {
				case name == "secrets" && value.Value == "inherit":
					add(&secrets, "all secrets")
				case name == "permissions" && value.Value == "write-all":
					add(&rights, "write-all")
				case key == "permissions" && name == "id-token" && value.Value == "write":
					// With this token a job logs in to clouds that trust the
					// repository, so it is worth as much as a secret.
					add(&secrets, "id-token: write (login to other services)")
				case key == "permissions" && value.Value == "write":
					add(&rights, name+": write")
				}
				walk(value, name)
			}
		case yaml.ScalarNode:
			for _, match := range expression.FindAllStringSubmatch(node.Value, -1) {
				inText(match[1])
			}
			if key == "if" && !strings.Contains(node.Value, "${{") { // an expression without the braces
				inText(node.Value)
			}
		default:
			for _, child := range node.Content {
				walk(child, key)
			}
		}
	}
	var document yaml.Node
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, nil, err
	}
	walk(&document, "")
	return secrets, rights, nil
}

// GitHub asks GitHub which secrets a repository has. It sees only names.
type GitHub struct {
	// Token of a person who may see the settings of the repository. It stays in
	// this process.
	Token string
	URL   string // for tests; empty for the real one
}

// list adds what GitHub knows to what the workflows say.
func (g GitHub) list(ctx context.Context, repository string, ci *CI) error {
	name, ok := strings.CutPrefix(repository, githubPrefix)
	if !ok || strings.Count(name, "/") != 1 {
		return fmt.Errorf("%s is not a repository on GitHub", repository)
	}
	if g.Token == "" {
		return errors.New("a token for GitHub is required to list the secrets of " + repository)
	}
	type page struct {
		Total   int                     `json:"total_count"`
		Secrets []struct{ Name string } `json:"secrets"`
	}
	base := "/repos/" + name
	places := map[string]string{"of the repository": base + "/actions/secrets"}
	var about struct {
		Owner  struct{ Type string } `json:"owner"`
		Branch string                `json:"default_branch"`
	}
	if err := g.get(ctx, base, &about); err != nil {
		return err
	}
	if about.Owner.Type != "User" { // GitHub refuses the question for a person
		places["of the organisation"] = base + "/actions/organization-secrets"
	}
	var environments struct {
		Total        int                     `json:"total_count"`
		Environments []struct{ Name string } `json:"environments"`
	}
	if err := g.get(ctx, base+"/environments", &environments); err != nil {
		return err
	}
	if environments.Total > len(environments.Environments) {
		return errors.New("the repository has too many environments to list")
	}
	for _, environment := range environments.Environments {
		places["of the environment "+environment.Name] = base + "/environments/" + url.PathEscape(environment.Name) + "/secrets"
	}
	for place, address := range places {
		var found page
		if err := g.get(ctx, address, &found); err != nil {
			return err
		}
		for _, secret := range found.Secrets {
			ci.Secrets = append(ci.Secrets, secret.Name+" "+place)
		}
		if found.Total > len(found.Secrets) {
			ci.Secrets = append(ci.Secrets, fmt.Sprintf("%d more %s", found.Total-len(found.Secrets), place))
		}
	}
	var defaults struct {
		Permissions string `json:"default_workflow_permissions"`
	}
	if err := g.get(ctx, base+"/actions/permissions/workflow", &defaults); err != nil {
		return err
	}
	if defaults.Permissions != "read" {
		ci.Rights = append(ci.Rights, defaults.Permissions+" by default, for a workflow that does not say")
	}
	required, err := g.required(ctx, base, about.Branch)
	if err != nil {
		return err
	}
	ci.Required = required
	slices.Sort(ci.Secrets)
	ci.HostAsked = true
	return nil
}

func (g GitHub) get(ctx context.Context, address string, to any) error {
	base := g.URL
	if base == "" {
		base = "https://api.github.com"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+address+"?per_page=100", nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+g.Token)
	request.Header.Set("Accept", "application/vnd.github+json")
	client := http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	// An answer such as 403 must not look like "no secrets".
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub answered %s to %s", response.Status, address)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(to)
}

// committedSecrets looks for secrets in the history of the default branch. The
// repository cannot make exceptions for itself: only Harmless in its specification,
// which is in tada, does.
func committedSecrets(ctx context.Context, gitleaks string, source *Source, commit string) ([]Finding, error) {
	dir, err := os.MkdirTemp("", "tada-gitleaks-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	report := filepath.Join(dir, "report.json")
	config := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(config, []byte("[extend]\nuseDefault = true\n"), 0o600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, gitleaks, "git", "--no-banner", "--redact", "--exit-code=0", "--ignore-gitleaks-allow",
		"--config", config, "--gitleaks-ignore-path", dir, "--report-format=json", "--report-path", report, "--log-opts="+commit, source.dir)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("gitleaks: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	content, err := os.ReadFile(report)
	if err != nil {
		return nil, err
	}
	var leaks []struct {
		RuleID, File, Commit string
		StartLine            int
	}
	if err := json.Unmarshal(content, &leaks); err != nil {
		return nil, fmt.Errorf("gitleaks: %w", err)
	}
	var found []Finding
	for _, leak := range leaks {
		found = append(found, Finding{Rule: leak.RuleID, File: leak.File, Line: leak.StartLine, Commit: leak.Commit})
	}
	return found, nil
}
