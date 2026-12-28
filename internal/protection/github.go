package protection

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"tada/definitions/products"
	protectedpaths "tada/definitions/protected-paths"
)

// Product is a repository on GitHub, from definitions/products.
type Product struct {
	Name       string `yaml:"-"` // of its file, as in definitions/environments
	Repository string
	Owner      string
	Checks     []string
	// OwnerPushes lets the owner also push to main without a pull request. Only
	// tada's own repository has it (ADR-0016).
	OwnerPushes bool `yaml:"owner_pushes"`
}

// Products returns all products, or an error if a file is wrong.
func Products() ([]Product, error) {
	files, err := products.Files.ReadDir(".")
	if err != nil {
		return nil, err
	}
	var all []Product
	for _, file := range files {
		text, err := products.Files.ReadFile(file.Name())
		if err != nil {
			return nil, err
		}
		p := Product{Name: strings.TrimSuffix(file.Name(), ".yaml")}
		decoder := yaml.NewDecoder(strings.NewReader(string(text)))
		decoder.KnownFields(true)
		if err := decoder.Decode(&p); err != nil {
			return nil, fmt.Errorf("%s: %w", file.Name(), err)
		}
		// Without a check, GitHub does not demand that a branch is up to date.
		if p.Repository == "" || p.Owner == "" || len(p.Checks) == 0 {
			return nil, fmt.Errorf("%s: repository, owner and at least one check are required", file.Name())
		}
		all = append(all, p)
	}
	return all, nil
}

// GitHub is api.github.com for the owner of the token. Without a token it reads
// public repositories, but GitHub then hides who has an exception.
type GitHub struct{ API, Token string }

func (g GitHub) host() host { return host{g.API, g.Token} }

type rule struct {
	Type       string `json:"type"`
	Parameters object `json:"parameters,omitempty"`
}

type exception struct {
	ID   int64  `json:"actor_id"`
	Type string `json:"actor_type"`
	Mode string `json:"bypass_mode"`
}

type ruleset struct {
	ID          int64  `json:"id,omitempty"`
	Name        string `json:"name"`
	Target      string `json:"target"`
	Enforcement string `json:"enforcement"`
	Conditions  object `json:"conditions"`
	Rules       []rule `json:"rules"`
	// nil when the reader may not see it.
	Exceptions *[]exception `json:"bypass_actors,omitempty"`
	Updated    *time.Time   `json:"updated_at,omitempty"`
	// What the reader may do: always, pull_requests_only, exempt or never.
	Bypass string `json:"current_user_can_bypass,omitempty"`
}

const githubActions = 15368 // the number of the app, the same for everybody

// rulesets are the rules of ADR-0016 and ADR-0025. GitHub applies all of them.
// The owner can complete a pull request against each, also when a check fails or
// GitHub has no machine to run it. Nobody else can. The last one is for tags.
func (p Product) rulesets() []ruleset {
	checks := func(upToDate bool) rule {
		var list []any
		for _, name := range p.Checks {
			list = append(list, object{"context": name, "integration_id": githubActions})
		}
		return rule{"required_status_checks", object{
			"strict_required_status_checks_policy": upToDate, "do_not_enforce_on_create": false, "required_status_checks": list,
		}}
	}
	pull := func(approvals int) rule {
		on := approvals > 0
		return rule{"pull_request", object{
			"required_approving_review_count": approvals, "dismiss_stale_reviews_on_push": on, "require_code_owner_review": on,
			"require_last_push_approval": on, "required_review_thread_resolution": false,
		}}
	}
	// The role of an administrator, which only the owner has.
	mode := "pull_request"
	if p.OwnerPushes {
		mode = "always"
	}
	owner := []exception{{ID: 5, Type: "RepositoryRole", Mode: mode}}
	made := func(name string, exceptions []exception, rules ...rule) ruleset {
		return ruleset{
			Name: name, Target: "branch", Enforcement: "active", Exceptions: &exceptions, Rules: rules,
			Conditions: object{"ref_name": object{"include": []any{"~DEFAULT_BRANCH"}, "exclude": []any{}}},
		}
	}
	return []ruleset{
		made("main", owner, rule{Type: "deletion"}, rule{Type: "non_fast_forward"}, pull(0), checks(false)),
		made("tada: only people change main", owner, rule{Type: "update"}),
		made("tada: pull requests", owner, rule{Type: "required_signatures"}, pull(1), checks(true)),
		onlyPeoplePushTags(),
	}
}

// onlyPeoplePushTags is for all tags. A tag can start a workflow that publishes,
// and the right of tada's app to push a branch would cover it (T11 and T17). The
// exception is not only for pull requests, because a tag has none.
func onlyPeoplePushTags() ruleset {
	return ruleset{
		Name: "tada: only people push tags", Target: "tag", Enforcement: "active",
		Exceptions: &[]exception{{ID: 5, Type: "RepositoryRole", Mode: "always"}},
		Rules:      []rule{{Type: "creation"}, {Type: "update"}, {Type: "deletion"}},
		Conditions: object{"ref_name": object{"include": []any{"~ALL"}, "exclude": []any{}}},
	}
}

// State is what GitHub says about a product.
type State struct {
	Differences []Difference
	// Changed is when somebody last changed a ruleset, by its name.
	Changed map[string]time.Time
	// Hidden: the reader may not see who has an exception. A change of the
	// exceptions then shows only in Changed.
	Hidden bool
	// Exempt are the rulesets that the reader need not follow. It is normal for
	// the owner, and wrong for the app of tada.
	Exempt []string
}

// Check compares a product with its rules and with the list.
func (g GitHub) Check(ctx context.Context, p Product) (State, error) {
	state := State{Changed: map[string]time.Time{}}
	differs := func(format string, args ...any) {
		state.Differences = append(state.Differences, Difference{"github", p.Repository, fmt.Sprintf(format, args...)})
	}
	there, err := g.rulesets(ctx, p)
	if err != nil {
		return state, err
	}
	for _, want := range p.rulesets() {
		got, ok := there[want.Name]
		if !ok {
			differs("the ruleset %q is missing", want.Name)
			continue
		}
		if got.Updated != nil {
			state.Changed[want.Name] = *got.Updated
		}
		if got.Exceptions == nil {
			state.Hidden = true
		}
		if got.Bypass != "" && got.Bypass != "never" {
			state.Exempt = append(state.Exempt, want.Name)
		}
		for _, what := range compare(want, got) {
			differs("the ruleset %q: %s", want.Name, what)
		}
	}
	var file struct{ Content string }
	err = g.host().call(ctx, http.MethodGet, "/repos/"+p.Repository+"/contents/.github/CODEOWNERS?ref=main", nil, &file)
	if isNotFound(err) {
		differs(".github/CODEOWNERS is missing on main")
		return state, nil
	}
	if err != nil {
		return state, err
	}
	content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	if err != nil {
		return state, err
	}
	if string(content) != protectedpaths.Codeowners(p.Name, p.Owner) {
		differs(".github/CODEOWNERS on main is not made from the list")
	}
	return state, nil
}

// rulesets returns those of the repository by name, with their rules.
func (g GitHub) rulesets(ctx context.Context, p Product) (map[string]ruleset, error) {
	path := "/repos/" + p.Repository + "/rulesets"
	var list []ruleset
	if err := g.host().call(ctx, http.MethodGet, path+"?per_page=100&includes_parents=false", nil, &list); err != nil {
		return nil, err
	}
	all := map[string]ruleset{}
	for _, short := range list {
		var full ruleset
		if err := g.host().call(ctx, http.MethodGet, fmt.Sprintf("%s/%d", path, short.ID), nil, &full); err != nil {
			return nil, err
		}
		if _, twice := all[full.Name]; twice {
			return nil, fmt.Errorf("%s has two rulesets with the name %q", p.Repository, full.Name)
		}
		all[full.Name] = full
	}
	return all, nil
}

// compare names what got lacks or has otherwise. A rule or a parameter that is
// not in want is left alone: GitHub adds new ones, and a rule only forbids.
func compare(want, got ruleset) []string {
	want, got = plain(want), plain(got)
	var found []string
	if got.Target != want.Target || got.Enforcement != want.Enforcement {
		found = append(found, fmt.Sprintf("it is %s for a %s, want %s for a %s", got.Enforcement, got.Target, want.Enforcement, want.Target))
	}
	if !reflect.DeepEqual(got.Conditions, want.Conditions) {
		if want.Target == "tag" {
			found = append(found, "it is not for all tags")
		} else {
			found = append(found, "it is for other branches than the default one")
		}
	}
	rules := map[string]object{}
	for _, r := range got.Rules {
		rules[r.Type] = r.Parameters
	}
	for _, r := range want.Rules {
		parameters, ok := rules[r.Type]
		if !ok {
			found = append(found, "the rule "+r.Type+" is missing")
			continue
		}
		for name, value := range r.Parameters {
			if name == "required_status_checks" {
				for _, check := range value.([]any) {
					if !contains(parameters[name], check) {
						found = append(found, fmt.Sprintf("the check %q of GitHub Actions is not required", check.(object)["context"]))
					}
				}
			} else if !reflect.DeepEqual(parameters[name], value) {
				found = append(found, fmt.Sprintf("%s is %v, want %v", name, parameters[name], value))
			}
		}
	}
	if got.Exceptions != nil {
		for _, e := range *got.Exceptions {
			if !contains(*want.Exceptions, e) {
				found = append(found, fmt.Sprintf("%s %d has an exception (%s)", e.Type, e.ID, e.Mode))
			}
		}
		for _, e := range *want.Exceptions {
			if !contains(*got.Exceptions, e) {
				found = append(found, "the exception of the owner is missing")
			}
		}
	}
	return found
}

// contains works for a list of any type, also for none.
func contains(list, item any) bool {
	all := reflect.ValueOf(list)
	if all.Kind() != reflect.Slice {
		return false
	}
	for i := range all.Len() {
		if reflect.DeepEqual(all.Index(i).Interface(), item) {
			return true
		}
	}
	return false
}

// plain gives numbers the type that they have after reading JSON.
func plain(r ruleset) ruleset {
	text, err := json.Marshal(r)
	if err == nil {
		r = ruleset{}
		err = json.Unmarshal(text, &r)
	}
	if err != nil {
		panic(err) // it came from JSON or is a constant
	}
	return r
}

// Apply makes the rulesets of a product, or changes those with the same name. It
// needs the token of an administrator, so only a person runs it. It does not
// write CODEOWNERS, which goes through a pull request.
func (g GitHub) Apply(ctx context.Context, p Product) error {
	if g.Token == "" {
		return errors.New("the rules of GitHub need the token of an administrator")
	}
	return g.set(ctx, p, p.rulesets())
}

// ProtectTags makes only the rule for tags. It is for the test repository, whose
// other rules a person made (docs/runbooks/github-app.md).
func (g GitHub) ProtectTags(ctx context.Context, repository string) error {
	return g.set(ctx, Product{Repository: repository}, []ruleset{onlyPeoplePushTags()})
}

func (g GitHub) set(ctx context.Context, p Product, rulesets []ruleset) error {
	there, err := g.rulesets(ctx, p)
	if err != nil {
		return err
	}
	path := "/repos/" + p.Repository + "/rulesets"
	for _, want := range rulesets {
		got, ok := there[want.Name]
		switch {
		case !ok:
			err = g.host().call(ctx, http.MethodPost, path, want, nil)
		case len(compare(want, got)) > 0:
			err = g.host().call(ctx, http.MethodPut, fmt.Sprintf("%s/%d", path, got.ID), want, nil)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
