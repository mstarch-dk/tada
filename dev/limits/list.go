package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// list is docs/limits/limits.yaml. Its header explains the fields.
type list struct {
	Areas    []area             `yaml:"areas"`
	Products map[string]product `yaml:"products"`
	Limits   []limit            `yaml:"limits"`
	Paths    []path             `yaml:"paths"`
	Symptoms []symptom          `yaml:"symptoms"`
	Revise   []candidate        `yaml:"revise"`
	LeftOut  []leftOut          `yaml:"left_out"`
}

type area struct {
	ID    string `yaml:"id"`
	Title string `yaml:"title"`
	Note  string `yaml:"note"`
}

// A product is a part that tada did not write. Its limits were read at one
// version, which Pin shows in the code. A hosted service has a date instead.
type product struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
	Pin     string `yaml:"pin"`
	Checked string `yaml:"checked"`
}

type limit struct {
	ID       string   `yaml:"id"`
	Area     string   `yaml:"area"`
	What     string   `yaml:"what"`
	Value    string   `yaml:"value"`
	Brief    string   `yaml:"brief"`
	Compare  *amount  `yaml:"compare"`
	By       string   `yaml:"by"`
	Set      string   `yaml:"set"`
	Show     string   `yaml:"show"`
	At       []string `yaml:"at"`
	Per      string   `yaml:"per"`
	Protects string   `yaml:"protects"`
	Effect   string   `yaml:"effect"`
	Message  string   `yaml:"message"`
	In       string   `yaml:"message_in"`
	Seen     string   `yaml:"seen"`
	Silent   bool     `yaml:"silent"`
	Why      string   `yaml:"why"`
	Assumed  string   `yaml:"assumed"`
	Note     string   `yaml:"note"`
}

type amount struct {
	Number float64
	Unit   string
}

func (a *amount) UnmarshalYAML(n *yaml.Node) error {
	if _, err := fmt.Sscanf(n.Value, "%g %s", &a.Number, &a.Unit); err != nil {
		return fmt.Errorf("line %d: %q is not a number and a unit", n.Line, n.Value)
	}
	return nil
}

type path struct {
	ID        string      `yaml:"id"`
	Title     string      `yaml:"title"`
	Question  string      `yaml:"question"`
	Steps     []step      `yaml:"steps"`
	Effective []effective `yaml:"effective"`
}

type step struct {
	At     string   `yaml:"at"`
	Limits []string `yaml:"limits"`
}

// effective is the limit that counts, and when. The first one is the normal case.
type effective struct {
	Limit string `yaml:"limit"`
	Why   string `yaml:"why"`
}

type symptom struct {
	What   string   `yaml:"what"`
	Limits []string `yaml:"limits"`
	Look   string   `yaml:"look"`
}

type candidate struct {
	Kind   string   `yaml:"kind"`
	Limits []string `yaml:"limits"`
	What   string   `yaml:"what"`
}

// leftOut is a place that looks like a limit and is not in the list. Without a
// text it covers the whole file or directory.
type leftOut struct {
	In     string `yaml:"in"`
	Text   string `yaml:"text"`
	Reason string `yaml:"reason"`
}

var (
	sets     = []string{"constant", "setting", "configuration", "definition", "database row", "database check", "server", "default", "service"}
	effects  = []string{"refuses", "cuts", "stops", "expires", "waits", "remarks", "deletes"}
	kinds    = []string{"silent", "contradictory", "no effect", "unclear"}
	hosted   = []string{"default", "service"} // no place in the code of tada
	validID  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	validDay = regexp.MustCompile(`^20\d\d-\d\d-\d\d$`)
)

func load(file string) (*list, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return parse(data)
}

func parse(data []byte) (*list, error) {
	var l list
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true) // a mistyped field is not lost
	if err := decoder.Decode(&l); err != nil {
		return nil, err
	}
	return &l, nil
}

func (l *list) limit(id string) *limit {
	for i := range l.Limits {
		if l.Limits[i].ID == id {
			return &l.Limits[i]
		}
	}
	return nil
}

// check compares the list with the code and with itself.
func (l *list) check(root string) []error {
	c := checker{root: root, files: map[string]string{}}
	for id, p := range l.Products {
		c.about = "product " + id
		switch {
		case p.Name == "":
			c.fail("has no name")
		case p.Pin != "":
			if !strings.Contains(p.Pin, p.Version) || p.Version == "" {
				c.fail("the pin does not name the version %q", p.Version)
			}
			// An image is named once for each service that uses it.
			if file, text, _ := strings.Cut(p.Pin, ": "); count(c.read(file), text) == 0 {
				c.fail("is no longer at version %s, at which its limits were read. Look them up at the new version: %s", p.Version, strings.Join(l.limitsBy(id), ", "))
			}
		case !validDay.MatchString(p.Checked):
			c.fail("needs a pin with the version, or the day on which it was checked")
		}
	}
	seen := map[string]bool{}
	for i := range l.Limits {
		x := &l.Limits[i]
		c.about = "limit " + x.ID
		if !validID.MatchString(x.ID) || seen[x.ID] {
			c.fail("needs an id of its own, in small letters")
		}
		seen[x.ID] = true
		c.limit(l, x)
	}
	for _, p := range l.Paths {
		c.about = "path " + p.ID
		c.path(l, p)
	}
	for _, s := range l.Symptoms {
		c.about = "symptom " + s.What
		c.links(l, s.Limits)
	}
	for _, r := range l.Revise {
		c.about = "candidate " + r.What
		c.oneOf("kind", r.Kind, kinds)
		c.links(l, r.Limits)
	}
	for _, o := range l.LeftOut {
		c.about = "left out " + o.In
		if o.Reason == "" {
			c.fail("needs a reason")
		}
		if _, err := os.Stat(filepath.Join(root, o.In)); err != nil {
			c.fail("does not exist")
		} else if o.Text != "" && !strings.Contains(c.read(o.In), squeeze(o.Text)) {
			c.fail("no longer has %q", o.Text)
		}
	}
	return c.problems
}

func (l *list) limitsBy(product string) []string {
	var ids []string
	for _, x := range l.Limits {
		if x.By == product {
			ids = append(ids, x.ID)
		}
	}
	return ids
}

type checker struct {
	root     string
	files    map[string]string
	about    string
	problems []error
}

func (c *checker) fail(format string, args ...any) {
	c.problems = append(c.problems, errors.New(c.about+": "+fmt.Sprintf(format, args...)))
}

func (c *checker) oneOf(name, value string, allowed []string) {
	if !slices.Contains(allowed, value) {
		c.fail("%s is %q, want one of: %s", name, value, strings.Join(allowed, ", "))
	}
}

func (c *checker) limit(l *list, x *limit) {
	if !slices.ContainsFunc(l.Areas, func(a area) bool { return a.ID == x.Area }) {
		c.fail("area %q is not in the list of areas", x.Area)
	}
	c.oneOf("set", x.Set, sets)
	c.oneOf("effect", x.Effect, effects)
	for name, value := range map[string]string{"what": x.What, "value": x.Value, "per": x.Per, "protects": x.Protects, "why": x.Why} {
		if value == "" {
			c.fail("%s is missing", name)
		}
	}
	if x.Seen == "" && !x.Silent {
		c.fail("needs seen, or silent: true")
	}
	_, isProduct := l.Products[x.By]
	if _, err := os.Stat(filepath.Join(c.root, "cmd", x.By)); x.By == "" || err != nil && !isProduct && x.By != "web" {
		c.fail("by is %q, which is neither in cmd/ nor under products", x.By)
	}
	if len(x.At) == 0 && !slices.Contains(hosted, x.Set) {
		c.fail("needs at, the place where it is set")
	}
	for _, at := range x.At {
		if !c.quoted(at) {
			file, text, _ := strings.Cut(at, ": ")
			c.fail("%s no longer has exactly once: %s", file, text)
		}
	}
	// The text of a product is not in the code of tada.
	if x.Message == "" || x.In == "" && l.Products[x.By].Pin != "" || slices.Contains(hosted, x.Set) {
		return
	}
	in := x.In
	if in == "" && len(x.At) > 0 {
		in, _, _ = strings.Cut(x.At[0], ": ")
	}
	if !pattern(x.Message).MatchString(c.read(in)) {
		c.fail("%s no longer has the message: %s", in, x.Message)
	}
}

// path checks that the normal case is the lowest limit of its unit. Between
// different units, such as bytes and tokens, a person has to decide.
func (c *checker) path(l *list, p path) {
	if len(p.Steps) == 0 || len(p.Effective) == 0 {
		c.fail("needs steps and an effective limit")
		return
	}
	var on []string
	for _, s := range p.Steps {
		c.links(l, s.Limits)
		on = append(on, s.Limits...)
	}
	for _, id := range on {
		if x := l.limit(id); x != nil && utf8.RuneCountInString(x.label()) > mostLabel {
			c.fail("%s needs brief, a label of at most %d characters for the picture: %s", id, mostLabel, x.label())
		}
	}
	for _, e := range p.Effective {
		if !slices.Contains(on, e.Limit) {
			c.fail("the effective limit %s is not on the path", e.Limit)
		}
		if e.Why == "" {
			c.fail("the effective limit %s needs a reason", e.Limit)
		}
	}
	first := l.limit(p.Effective[0].Limit)
	if first == nil || first.Compare == nil {
		return
	}
	for _, id := range on {
		if x := l.limit(id); x != nil && x.Compare != nil && x.Compare.Unit == first.Compare.Unit && x.Compare.Number < first.Compare.Number {
			c.fail("%s is marked as effective, but %s is lower", first.ID, id)
		}
	}
}

func (c *checker) links(l *list, ids []string) {
	for _, id := range ids {
		if l.limit(id) == nil {
			c.fail("there is no limit %q", id)
		}
	}
}

// quoted reports whether the file has the text exactly once: at is "file: text".
func (c *checker) quoted(at string) bool {
	file, text, ok := strings.Cut(at, ": ")
	return ok && count(c.read(file), text) == 1
}

func (c *checker) read(file string) string {
	if text, ok := c.files[file]; ok {
		return text
	}
	data, err := os.ReadFile(filepath.Join(c.root, file))
	if err != nil {
		c.fail("%v", err)
	}
	c.files[file] = squeeze(string(data))
	return c.files[file]
}

// count says how often a text stands in a file. 4 << 10 is not in 4 << 100.
func count(file, text string) int {
	text = squeeze(text)
	quote := regexp.QuoteMeta(text)
	if inWord(text[:1]) {
		quote = `\b` + quote
	}
	if inWord(text[len(text)-1:]) {
		quote += `\b`
	}
	return len(regexp.MustCompile(quote).FindAllString(file, -1))
}

func inWord(s string) bool { return regexp.MustCompile(`^\w$`).MatchString(s) }

// squeeze makes the alignment of gofmt and the ends of lines irrelevant.
func squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }

// pattern finds a message in the code, where … stands for what differs.
func pattern(message string) *regexp.Regexp {
	parts := strings.Split(squeeze(message), "…")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	return regexp.MustCompile(strings.Join(parts, `.{0,80}?`))
}
