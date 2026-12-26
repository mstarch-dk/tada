package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// parts are the contents pages. Their headings are the groups of the
// navigation, and the order of their links is the order in which to read.
//
// A page can be in several, and has its place in the first one here that links
// to it as a whole. A link to a heading counts only if no other does. What is in
// a directory of a part belongs to that part.
var parts = []*part{
	{name: "Users", contents: "docs/guide/README.md", own: []string{"docs/guide/"}},
	{name: "Administrators", contents: "docs/admin/README.md", own: []string{"docs/admin/", "docs/runbooks/"}},
	{name: "Developers", contents: "docs/developers.md"},
	{name: "Overview", contents: hub},
	{name: "Decisions", contents: "docs/adr/README.md", own: []string{"docs/adr/"}},
}

type part struct {
	name, contents string
	own            []string
}

func (p *part) owns(file string) bool {
	return slices.ContainsFunc(p.own, func(dir string) bool { return strings.HasPrefix(file, dir) })
}

type entry struct{ Label, file, fragment string }

type group struct {
	Title   string
	Entries []entry
}

// site is what the pages have in common.
type site struct {
	root, commit string
	source       map[string]string // Markdown of each page
	tree         map[string]ast.Node
	title        map[string]string
	groups       map[*part][]group
	home         map[string]*part // the pages of the site
	files        map[string][]byte
	remarks      []string
}

//go:embed assets
var assets embed.FS

var page = template.Must(template.ParseFS(assets, "assets/page.html"))

// build returns the files of the site, without the pictures of the diagrams,
// and what a person should know about them.
func build(root, commit string, source map[string]string) (map[string][]byte, []string, error) {
	s := &site{root: root, commit: commit, source: source, tree: map[string]ast.Node{}, title: map[string]string{},
		groups: map[*part][]group{}, home: map[string]*part{}, files: map[string][]byte{}}
	for file, md := range source {
		s.tree[file] = markdown(nil).Parser().Parse(text.NewReader([]byte(md)), parser.WithContext(parser.NewContext(parser.WithIDs(&ids{seen: map[string]int{}}))))
		s.title[file] = title(s.tree[file], []byte(md), file)
	}
	if err := s.navigate(); err != nil {
		return nil, nil, err
	}
	var index []section
	for _, p := range parts {
		order := s.order(p)
		for i, file := range order {
			found, err := s.write(p, order, i)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", file, err)
			}
			index = append(index, found...)
		}
	}
	words, err := json.Marshal(index)
	if err != nil {
		return nil, nil, err
	}
	// A script and not JSON: a page from disk cannot fetch a file.
	s.files["search-index.js"] = append(append([]byte("window.tadaSearch = "), words...), ";\n"...)
	for _, name := range []string{"style.css", "search.js"} {
		if s.files[name], err = assets.ReadFile("assets/" + name); err != nil {
			return nil, nil, err
		}
	}
	slices.Sort(s.remarks)
	return s.files, slices.Compact(s.remarks), nil
}

// navigate reads the contents pages, and gives each page its place.
func (s *site) navigate() error {
	for _, p := range parts {
		tree, ok := s.tree[p.contents]
		if !ok {
			return fmt.Errorf("the contents page %s does not exist", p.contents)
		}
		var err error
		if s.groups[p], err = s.contents(p, tree); err != nil {
			return err
		}
		s.home[p.contents] = p
	}
	for _, whole := range []bool{true, false} {
		for _, p := range parts {
			for _, g := range s.groups[p] {
				for _, e := range g.Entries {
					if _, isPage := s.source[e.file]; !isPage || s.home[e.file] != nil || whole && e.fragment != "" {
						continue
					}
					s.home[e.file] = p
					for _, other := range parts {
						if other.owns(e.file) {
							s.home[e.file] = other
						}
					}
				}
			}
		}
	}
	return nil
}

// contents returns the links in the lists and tables below the headings of a
// contents page.
func (s *site) contents(p *part, tree ast.Node) ([]group, error) {
	src := []byte(s.source[p.contents])
	var groups []group
	err := ast.Walk(tree, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			if n.Level > 1 {
				groups = append(groups, group{Title: plain(n, src)})
			}
			return ast.WalkSkipChildren, nil
		case *ast.Paragraph:
			if n.Parent() == tree {
				return ast.WalkSkipChildren, nil // text around the lists
			}
		case *ast.Link:
			if u, err := url.Parse(string(n.Destination)); err != nil || u.Scheme != "" || len(groups) == 0 {
				return ast.WalkSkipChildren, nil //nolint:nilerr // not an address, so no page
			}
			file, fragment, err := target(s.root, p.contents, string(n.Destination))
			if err != nil {
				return ast.WalkStop, fmt.Errorf("%s: %w", p.contents, err)
			}
			last := &groups[len(groups)-1]
			last.Entries = append(last.Entries, entry{Label: capital(s.label(n, src, file)), file: file, fragment: fragment})
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return slices.DeleteFunc(groups, func(g group) bool { return len(g.Entries) == 0 }), err
}

// capital lets a label begin like the others, except when it is a path.
func capital(label string) string {
	if strings.Contains(label, "/") || label == "" || strings.HasPrefix(label, "tada") {
		return label
	}
	return strings.ToUpper(label[:1]) + label[1:]
}

var number = regexp.MustCompile(`^\d+$`)

// label returns the words of a link, and what they need beside the others: in
// a table the text of the first cell, and for a number the title of its page.
func (s *site) label(link *ast.Link, src []byte, file string) string {
	words := plain(link, src)
	if number.MatchString(words) {
		return words + " " + strings.TrimPrefix(s.title[file], "ADR-"+words+": ")
	}
	cell := link.Parent()
	for cell != nil && cell.Kind() != extast.KindTableCell {
		cell = cell.Parent()
	}
	if cell == nil || cell.PreviousSibling() == nil {
		return words
	}
	first := plain(cell.Parent().FirstChild(), src)
	links := 0
	for c := cell.FirstChild(); c != nil; c = c.NextSibling() {
		if c.Kind() == ast.KindLink {
			links++
		}
	}
	if links > 1 || first == "" {
		return strings.TrimPrefix(first+": "+words, ": ")
	}
	return first
}

// order returns the pages of a part in the order in which to read them.
func (s *site) order(p *part) []string {
	order := []string{p.contents}
	for _, g := range s.groups[p] {
		for _, e := range g.Entries {
			if s.home[e.file] == p && !slices.Contains(order, e.file) {
				order = append(order, e.file)
			}
		}
	}
	// Pages that another part links to, but that belong here.
	for _, file := range slices.Sorted(maps.Keys(s.home)) {
		if s.home[file] == p && !slices.Contains(order, file) {
			order = append(order, file)
		}
	}
	return order
}

// address returns where a page is in the site. Those outside docs/ are below
// repo/, because both have an index.
func address(file string) string {
	file, inDocs := strings.CutPrefix(file, "docs/")
	if !inDocs {
		file = "repo/" + file
	}
	if dir, base := path.Split(file); base == "README.md" {
		return dir + "index.html"
	}
	return strings.TrimSuffix(file, ".md") + ".html"
}

// relative returns the way from one address in the site to another.
func relative(from, to string) string {
	way, err := filepath.Rel(path.Dir("/"+from), "/"+to)
	if err != nil {
		panic(err) // both begin with a slash
	}
	return filepath.ToSlash(way)
}

type link struct {
	Label, Href string
	Current     bool
	Sub         bool // a heading below another one
}

type linkGroup struct {
	Title string
	Links []link
}

type section struct {
	Page    string `json:"p"`
	Heading string `json:"h,omitempty"`
	Address string `json:"a"`
	Text    string `json:"t"`
}

// write makes one page, and returns its sections for the search.
func (s *site) write(p *part, order []string, i int) ([]section, error) {
	file := order[i]
	here := address(file)
	src := []byte(s.source[file])
	sections := s.sections(file, src) // before the links change
	if err := s.links(file, s.tree[file]); err != nil {
		return nil, err
	}
	var body bytes.Buffer
	if err := markdown(&nodes{site: s, file: file}).Renderer().Render(&body, src, s.tree[file]); err != nil {
		return nil, err
	}

	data := struct {
		Title, Part, Root, Home, Source, Commit string
		Parts                                   []link
		Groups                                  []linkGroup
		Headings                                []link
		Before, After                           *link
		Body                                    template.HTML
	}{
		Title: s.title[file], Part: p.name, Root: strings.TrimSuffix(relative(here, "index.html"), "index.html"),
		Home: relative(here, address(p.contents)), Source: s.github(file, false), Commit: s.commit[:min(9, len(s.commit))],
		Body: template.HTML(body.String()), //nolint:gosec // goldmark escaped it, and nodes lets no HTML through
	}
	for _, other := range parts {
		data.Parts = append(data.Parts, link{Label: other.name, Href: relative(here, address(other.contents)), Current: other == p})
	}
	marked := false
	for _, g := range s.groups[p] {
		shown := linkGroup{Title: g.Title}
		for _, e := range g.Entries {
			current := e.file == file && e.fragment == "" && !marked
			marked = marked || current
			shown.Links = append(shown.Links, link{Label: e.Label, Href: s.href(file, e.file, e.fragment), Current: current})
		}
		data.Groups = append(data.Groups, shown)
	}
	for n := s.tree[file].FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && (h.Level == 2 || h.Level == 3 && len(src) < 60_000) {
			data.Headings = append(data.Headings, link{Label: plain(h, src), Href: "#" + id(h), Sub: h.Level == 3})
		}
	}
	if i > 0 {
		data.Before = &link{Label: s.title[order[i-1]], Href: relative(here, address(order[i-1]))}
	}
	if i+1 < len(order) {
		data.After = &link{Label: s.title[order[i+1]], Href: relative(here, address(order[i+1]))}
	}
	var out bytes.Buffer
	if err := page.ExecuteTemplate(&out, "page.html", data); err != nil {
		return nil, err
	}
	s.files[here] = out.Bytes()
	return sections, nil
}

// links lets the links of a page lead to the site, or to GitHub.
func (s *site) links(file string, tree ast.Node) error {
	return ast.Walk(tree, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var to *[]byte
		image := false
		switch n := n.(type) {
		case *ast.Link:
			to = &n.Destination
		case *ast.Image:
			to, image = &n.Destination, true
		default:
			return ast.WalkContinue, nil
		}
		if u, err := url.Parse(string(*to)); err != nil || u.Scheme != "" || u.Host != "" {
			if image {
				return ast.WalkStop, fmt.Errorf("the picture %s is on another host, and the site asks none", *to)
			}
			return ast.WalkContinue, nil
		}
		found, fragment, err := target(s.root, file, string(*to))
		if err != nil {
			return ast.WalkStop, err
		}
		if !image {
			*to = []byte(s.href(file, found, fragment))
			return ast.WalkContinue, nil
		}
		picture, err := os.ReadFile(filepath.Join(s.root, found))
		if err != nil {
			return ast.WalkStop, err
		}
		where := strings.TrimPrefix(found, "docs/")
		s.files[where] = picture
		*to = []byte(relative(address(file), where))
		return ast.WalkContinue, nil
	})
}

// href returns the link from a page to a file of the repository.
func (s *site) href(from, file, fragment string) string {
	to := ""
	switch {
	case s.home[file] == nil:
		info, err := os.Stat(filepath.Join(s.root, file))
		to = s.github(file, err == nil && info.IsDir())
	case file != from || fragment == "":
		to = relative(address(from), address(file))
	}
	if fragment != "" {
		to += "#" + fragment
	}
	return to
}

func (s *site) github(file string, dir bool) string {
	kind := "blob"
	if dir {
		kind = "tree"
	}
	return repository + "/" + kind + "/" + s.commit + "/" + (&url.URL{Path: strings.TrimPrefix(file, "./")}).EscapedPath()
}

// sections cuts a page at its headings, so that a search leads to the place.
func (s *site) sections(file string, src []byte) []section {
	found := []section{{Page: s.title[file], Address: address(file)}}
	for n := s.tree[file].FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok {
			if h.Level > 1 {
				found = append(found, section{Page: s.title[file], Heading: plain(h, src), Address: address(file) + "#" + id(h)})
			}
			continue
		}
		last := &found[len(found)-1]
		last.Text = strings.TrimSpace(last.Text + " " + plain(n, src))
	}
	return found
}

func title(tree ast.Node, src []byte, file string) string {
	for n := tree.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level == 1 {
			return plain(h, src)
		}
	}
	return file
}

func id(h *ast.Heading) string {
	if value, ok := h.AttributeString("id"); ok {
		if name, ok := value.([]byte); ok {
			return string(name)
		}
	}
	return ""
}

// plain returns the words of a part of a page, without a diagram's source.
func plain(tree ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(tree, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if n.Type() == ast.TypeBlock {
				b.WriteByte(' ')
			}
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Text:
			b.Write(n.Segment.Value(src))
			if n.SoftLineBreak() || n.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(n.Value)
		case *ast.AutoLink:
			b.Write(n.Label(src))
		case *ast.FencedCodeBlock:
			if string(n.Language(src)) != "mermaid" {
				b.Write(n.Lines().Value(src))
			}
		case *ast.CodeBlock:
			b.Write(n.Lines().Value(src))
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(b.String()), " ")
}

// ids gives the headings the names that GitHub gives them.
type ids struct{ seen map[string]int }

func (i *ids) Generate(heading []byte, _ ast.NodeKind) []byte {
	name := anchor(string(heading))
	n := i.seen[name]
	i.seen[name]++
	if n > 0 {
		name = fmt.Sprintf("%s-%d", name, n)
	}
	return []byte(name)
}

func (i *ids) Put([]byte) {}

func markdown(n *nodes) goldmark.Markdown {
	options := []goldmark.Option{
		// Alignment as an attribute: the policy of the pages allows no inline style.
		goldmark.WithExtensions(extension.Strikethrough, extension.Linkify, extension.TaskList,
			extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute))),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	}
	if n != nil {
		options = append(options, goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(n, 1))))
	}
	return goldmark.New(options...)
}

// nodes writes what the site shows in another way than goldmark.
type nodes struct {
	site *site
	file string
}

func (n *nodes) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	r.Register(ast.KindFencedCodeBlock, n.code)
	r.Register(ast.KindRawHTML, n.rawHTML)
	r.Register(ast.KindHTMLBlock, n.htmlBlock)
	r.Register(extast.KindTable, n.table)
}

func (n *nodes) code(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	block := node.(*ast.FencedCodeBlock)
	lines := string(block.Lines().Value(src))
	if string(block.Language(src)) != "mermaid" {
		// tabindex: a long line can be scrolled with the keyboard.
		_, err := fmt.Fprintf(w, "<pre tabindex=\"0\"><code>%s</code></pre>\n", template.HTMLEscapeString(lines))
		return ast.WalkContinue, err
	}
	about := n.site.title[n.file]
	for before := node.PreviousSibling(); before != nil; before = before.PreviousSibling() {
		if h, ok := before.(*ast.Heading); ok {
			about = plain(h, src)
			break
		}
	}
	picture := relative(address(n.file), "diagrams/"+diagramName(lines))
	_, err := fmt.Fprintf(w, "<p class=\"diagram\"><a href=\"%s\"><img src=\"%[1]s\" alt=\"Diagram: %s. The text around it describes it\"></a></p>\n", picture, template.HTMLEscapeString(about))
	return ast.WalkContinue, err
}

var (
	allowedHTML = regexp.MustCompile(`^(<br\s*/?>|<a id="[\w-]+">|</a>)$`)
	comment     = regexp.MustCompile(`(?s)^\s*(<!--.*?-->\s*)*$`)
)

func (n *nodes) rawHTML(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		tag := string(node.(*ast.RawHTML).Segments.Value(src))
		if allowedHTML.MatchString(tag) {
			_, err := w.WriteString(tag)
			return ast.WalkSkipChildren, err
		}
		n.leftOut(tag)
	}
	return ast.WalkSkipChildren, nil
}

func (n *nodes) htmlBlock(_ util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		block := node.(*ast.HTMLBlock)
		tags := string(block.Lines().Value(src))
		if block.HasClosure() {
			tags += string(block.ClosureLine.Value(src))
		}
		n.leftOut(tags)
	}
	return ast.WalkContinue, nil
}

func (n *nodes) leftOut(tags string) {
	if !comment.MatchString(tags) {
		n.site.remarks = append(n.site.remarks, fmt.Sprintf("%s has HTML that the site leaves out: %.60q", n.file, tags))
	}
}

// table puts a frame around a table, so that a wide one scrolls and not the page.
func (n *nodes) table(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
	tags := "</table></div>\n"
	if entering {
		tags = "<div class=\"table\" tabindex=\"0\"><table>\n"
	}
	_, err := w.WriteString(tags)
	return ast.WalkContinue, err
}
