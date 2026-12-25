package backlog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	protectedpaths "tada/definitions/protected-paths"
	refusedfiles "tada/definitions/refused-files"
	"tada/internal/auth"
	"tada/internal/gen/db"
)

// Work that tada refuses (ADR-0006), as far as the text of an item shows it. These
// are fixed rules and no model. They find what is said plainly and miss the rest,
// which the gate on the changed files finds. R6 is not here: foresee asks a
// question about it, because the work can often be done without the file.

// Refused is a rule that recognises refused work in the text of an item.
type Refused struct {
	Rule    string // such as R1
	Found   string // the words of the text, or its type
	Message string // the fixed one of ADR-0006
	// Overruled: a person said that this text is not such work.
	Overruled bool
}

const (
	verbs = `(?:(?:add|edit|alter|build|deploy|adjust|implement|extend|fix|redesign|rework|modify|apply)(?:ing)?|(?:creat|chang|updat|remov|delet|renam|replac|mov|introduc|migrat|rewrit|writ|restyl|improv)(?:e|ing)|drop(?:ping)?|new)`
	// upTo words between the verb and the thing.
	upTo3 = `(?: [\w'’/-]+){0,3}? `
	upTo8 = `(?: [\w'’/-]+){0,8}? `
)

// phrases say that a type of work is to be done: a verb with the thing. The thing
// alone is in too many texts about something else.
var phrases = []struct {
	rule string
	is   *regexp.Regexp
}{
	{"R1", phrase(upTo3, `(?:migrations?|(?:database|db|sql) (?:schema|tables?|columns?|index(?:es)?)|stored data|(?:columns?|tables?|index(?:es)?) (?:to|in|from) the (?:\w+ )?(?:database|table))`)},
	{"R1", regexp.MustCompile(`(?i)\b(?:(?:create|alter|drop) (?:unique )?(?:table|index|view)|alter column) `)},
	{"R2", phrase(upTo3, `(?:terraform|helm|kubernetes|k8s|dockerfiles?|docker[ -]compose|compose files?|infrastructure|deployments?)`)},
	{"R3", phrase(upTo8, `(?:in|across|to|for) (?:both|two|three|several|multiple|all|other|another|the other) (?:\w+ )?repositor(?:y|ies)`)},
	{"R4", phrase(upTo3, `(?:layout|styling|style ?sheets?|css|animations?|colou?rs?|fonts?|look and feel)`)},
	{"R5", phrase(upTo3, `(?:log-?in|sign-?in|authentication|authori[sz]ation|permissions?|access (?:rights|control)|passwords?|encryption|cryptography|(?:user|login) sessions?|session (?:handling|cookies?|tokens?)|oauth|jwt)`)},
}

func phrase(words, thing string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b` + verbs + words + thing + `\b`)
}

var (
	// clauses end where a verb no longer belongs to the thing.
	clauses = regexp.MustCompile(`[.;:!?,()]+(?:\s|$)|\n\s*\n|\n\s*(?:[-*+#>|]+|\d+[.)])\s`)
	markup  = regexp.MustCompile("[`*_\"]")
	negated = regexp.MustCompile(`(?i)\b(?:not|never|no|without|don['’]t|nor)\b`)
)

// notWork are the types of items without a result that a test can check.
var notWork = []string{"docs", "spike"}

// refusedWork finds at most one place for each rule.
func refusedWork(product, itemType, title, body string, criteria []string) (found []Refused, err error) {
	hit := func(rule, words string) {
		if !slices.ContainsFunc(found, func(r Refused) bool { return r.Rule == rule }) {
			found = append(found, Refused{Rule: rule, Found: words, Message: refusedfiles.Message(rule, "")})
		}
	}
	all := strings.Join(slices.Concat([]string{title, body}, criteria), "\n\n")
	for _, clause := range clauses.Split(all, -1) {
		clause = strings.Join(strings.Fields(markup.ReplaceAllString(clause, "")), " ")
		for _, p := range phrases {
			for _, at := range p.is.FindAllStringIndex(clause+" ", -1) {
				// "Do not design a new layout" and "add it without a migration".
				before := strings.Fields(clause[:at[0]])
				near := strings.Join(before[max(0, len(before)-4):], " ")
				if words := strings.TrimSpace((clause + " ")[at[0]:at[1]]); !negated.MatchString(near + " " + words) {
					hit(p.rule, words)
				}
			}
		}
	}

	_, name, _ := strings.Cut(product, "/")
	kinds, err := refusedfiles.For(name)
	if err != nil {
		return nil, err
	}
	for _, path := range namedFiles(all) {
		for rule, kind := range kinds {
			if slices.ContainsFunc(kind.Paths, func(pattern string) bool { return protectedpaths.Match(pattern, path) }) {
				hit(rule, path)
			}
		}
	}
	if slices.Contains(notWork, itemType) {
		hit("R7", "the type "+itemType)
	}
	slices.SortFunc(found, func(a, b Refused) int { return strings.Compare(a.Rule, b.Rule) })
	return found, nil
}

// overruled is work_items.rule_wrong: a person read this text and said that it is
// no work of these types. It opens nothing else, so the gate on the changed files
// stops such a change all the same.
type overruled struct {
	Rules  []string `json:"rules"`
	Reason string   `json:"reason"`
	// Text is the hash of what the person read. Another text needs another look.
	Text string `json:"text_sha256"`
}

func textHash(itemType, title, body string, criteria []string) string {
	all, _ := json.Marshal([]any{itemType, title, body, criteria}) // texts always work
	sum := sha256.Sum256(all)
	return hex.EncodeToString(sum[:])
}

// refusedNow is refusedWork with what a person said about this text, and why.
func refusedNow(ctx context.Context, q *db.Queries, id pgtype.UUID) (found []Refused, reason string, err error) {
	row, err := q.GetTextToCheck(ctx, id)
	if err != nil {
		return nil, "", missing(err, "item")
	}
	if found, err = refusedWork(row.ProductName, row.Type, row.Title, row.Body, row.Criteria); err != nil || len(found) == 0 || row.RuleWrong == nil {
		return found, "", err
	}
	var said overruled
	if err := json.Unmarshal(row.RuleWrong, &said); err != nil {
		return nil, "", err
	}
	if said.Text != textHash(row.Type, row.Title, row.Body, row.Criteria) {
		return found, "", nil
	}
	for i := range found {
		found[i].Overruled = slices.Contains(said.Rules, found[i].Rule)
	}
	return found, said.Reason, nil
}

// blocking says why refused work holds an item back, or nothing.
func blocking(number string, found []Refused) string {
	var all []string
	for _, r := range found {
		if !r.Overruled {
			all = append(all, fmt.Sprintf("%s (%q)", r.Rule, r.Found))
		}
	}
	if len(all) == 0 {
		return ""
	}
	return fmt.Sprintf("%s looks like work that tada does not do: %s. If a rule is wrong, a person says so on the page of the release, or with tada item rule-wrong", number, strings.Join(all, ", "))
}

// NotRefused refuses the start of an item that looks like refused work. It is for
// a start by hand and for one after a release, whose text can have changed.
func NotRefused(ctx context.Context, q *db.Queries, id pgtype.UUID) error {
	number, err := q.GetItemNumber(ctx, id)
	if err != nil {
		return missing(err, "item")
	}
	found, _, err := refusedNow(ctx, q, id)
	if err != nil {
		return err
	}
	if why := blocking(number, found); why != "" {
		return refuse(ErrRefused, "%s", why)
	}
	return nil
}

// RuleIsWrong stores that a person has read an item in this version, and that it is
// no work of the types that these rules found. Only who may release can say so.
func (b Backlog) RuleIsWrong(ctx context.Context, a Actor, id uuid.UUID, version int32, rules []string, reason string) error {
	if err := a.decides(auth.ReleaseItem); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if err := text("reason", reason, 2000, true); err != nil {
		return err
	}
	return b.writeItem(ctx, a, id, version, func(q *db.Queries, item db.WorkItem) error {
		found, _, err := refusedNow(ctx, q, item.ID)
		if err != nil {
			return err
		}
		if len(rules) == 0 {
			return refuse(ErrInvalid, "which rule is wrong?")
		}
		for _, rule := range rules {
			if !slices.ContainsFunc(found, func(r Refused) bool { return r.Rule == rule }) {
				return refuse(ErrInvalid, "the rule %q does not hold back %s", rule, item.Number)
			}
		}
		for _, r := range found { // what was said about another rule of this text stays
			if r.Overruled {
				rules = append(rules, r.Rule)
			}
		}
		slices.Sort(rules)
		rules = slices.Compact(rules)
		row, err := q.GetTextToCheck(ctx, item.ID)
		if err != nil {
			return err
		}
		said, err := json.Marshal(overruled{Rules: rules, Reason: reason, Text: textHash(row.Type, row.Title, row.Body, row.Criteria)})
		if err != nil {
			return err
		}
		if err := q.SetRuleWrong(ctx, db.SetRuleWrongParams{ID: item.ID, RuleWrong: said}); err != nil {
			return err
		}
		return b.audit(ctx, q, a, "work_item.rule_wrong", item.RepositoryID, item.ID, map[string]any{"number": item.Number, "version": item.Version, "rules": rules, "reason": reason})
	})
}
