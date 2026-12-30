package backlog

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	protectedpaths "tada/definitions/protected-paths"
	"tada/internal/language/languages"
)

// What tada can foresee about an item, before a run finds it out: the text names
// something that no run can do. These are fixed rules and no model, so the same
// text always gives the same questions. An answer opens nothing: it tells the
// agent that the work can be done without it.

// pathLike finds words that can be a file. A sentence can end after one.
var pathLike = regexp.MustCompile(`[\w.@/-]*[\w@-]`)

// images has registries of images. The package mirror fetches from none of them
// (ADR-0021), nor from the registries of packages that the providers of the
// languages name.
var images = []string{"ghcr.io", "quay.io", "docker.io", "gcr.io", "mcr.microsoft.com"}

var registries = sync.OnceValue(func() *regexp.Regexp {
	hosts := append(slices.Clone(images), languages.All.Hosts()...)
	for i, host := range hosts {
		hosts[i] = regexp.QuoteMeta(host)
	}
	return regexp.MustCompile(`(?i)\b(` + strings.Join(hosts, "|") + `)\b`)
})

// mirrored names the registries that it does fetch from, for people.
func mirrored() string {
	var names []string
	for _, registry := range languages.All.Registries() {
		names = append(names, registry.Title)
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// mostForeseen for one item. More only hides what matters.
const mostForeseen = 5

func foresee(product, number, title, body string, criteria []Criterion) (found []NewRequest) {
	texts := []string{title, body}
	for _, c := range criteria {
		texts = append(texts, c.Text)
	}
	all := strings.Join(texts, "\n")
	ask := func(question, reason string) {
		one := NewRequest{Question: question, Reason: reason, Item: number, NotWidening: true, Waiting: []string{number}}
		if len(found) < mostForeseen && !slices.ContainsFunc(found, func(r NewRequest) bool { return r.Question == question }) {
			found = append(found, one)
		}
	}
	_, name, _ := strings.Cut(product, "/")
	patterns := protectedpaths.For(name)
	for _, path := range namedFiles(all) {
		if slices.ContainsFunc(patterns, func(pattern string) bool { return protectedpaths.Match(pattern, path) }) {
			ask(fmt.Sprintf("%s names the file %s, which tada may never change. Can the work be done without changing it?", number, path),
				"The file is on the list of protected paths (ADR-0016), and a run that changes one is refused. A yes does not open it. If it must change, answer no, and let a person do that part.")
		}
	}
	for _, registry := range registries().FindAllString(all, -1) {
		registry = strings.ToLower(registry)
		ask(fmt.Sprintf("%s names %s, from which no run can fetch anything. Can the work be done without it?", number, registry),
			"The package mirror fetches only from the registries of "+mirrored()+" (ADR-0021). A yes does not add another one: that needs a pull request to tada.")
	}
	return found
}

// namedFiles are the words of a text that look like a file, and not like "a
// design/.github problem".
func namedFiles(text string) (paths []string) {
	for _, word := range pathLike.FindAllString(text, -1) {
		if len(word) > 200 || !strings.ContainsAny(word, "./") || strings.Contains(word, "//") {
			continue
		}
		paths = append(paths, strings.TrimPrefix(strings.TrimPrefix(word, "./"), "/"))
	}
	return paths
}
