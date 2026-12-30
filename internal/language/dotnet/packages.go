package dotnet

import (
	"bytes"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"tada/internal/language"
)

var (
	exact   = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	isBuild = regexp.MustCompile(`\.(props|targets|projitems|[^./]*proj|[^./]*proj\.user)$`)
	// isProject has the files that a restore can begin with.
	isProject = regexp.MustCompile(`\.[^./]*proj$`)
	property  = regexp.MustCompile(`\$\(([A-Za-z_][A-Za-z0-9_-]*)\)`)
	fileAbove = regexp.MustCompile(`(?i)GetPathOfFileAbove\(\s*['"]?([^'",)]+)`)
	bom       = []byte("\xef\xbb\xbf")
)

// packageName is the one form of a name: NuGet and deps.dev do not tell letters
// of different case apart.
func packageName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// more has the files with a pattern. They are compared in lower case, because
// MSBuild and NuGet do so on some systems.
func more(file string) (language.File, bool) {
	name := strings.ToLower(path.Base(file))
	is := func(pattern string) bool { ok, _ := path.Match(pattern, name); return ok }
	switch {
	case strings.HasSuffix(name, ".pbxproj"): // Xcode
		return language.File{}, false
	case isBuild.MatchString(name):
		return language.File{Read: buildFile}, true
	case is("packages.*.lock.json"):
		return language.File{Read: lockFile}, true
	case is("packages.lock.json"), is("dotnet-tools.json"), // in other letters
		is("packages.config"), is("packages.*.config"), is("*.nuspec"),
		is("paket.dependencies"), is("paket.references"), is("paket.lock"):
		return language.File{}, true
	}
	return language.File{}, false
}

// lock is a packages.lock.json: for each target framework, all packages.
type lock struct {
	Version      int                             `json:"version"`
	Dependencies map[string]map[string]lockEntry `json:"dependencies"`
}

type lockEntry struct {
	Type      string `json:"type"`
	Requested string `json:"requested"`
	Resolved  string `json:"resolved"`
}

func readLock(text []byte) (l lock, err error) {
	if err := json.Unmarshal(bytes.TrimPrefix(text, bom), &l); err != nil {
		return lock{}, err
	}
	if l.Version != 1 && l.Version != 2 {
		return lock{}, fmt.Errorf("the version %d of the lock file; tada reads 1 and 2", l.Version)
	}
	for _, entries := range l.Dependencies {
		for name, e := range entries {
			switch e.Type {
			case "Project":
			case "Direct", "Transitive", "CentralTransitive":
				if !exact.MatchString(e.Resolved) {
					return lock{}, fmt.Errorf("%s has the version %q", name, e.Resolved)
				}
			default:
				return lock{}, fmt.Errorf("%s has the type %q", name, e.Type)
			}
		}
	}
	return l, nil
}

func lockFile(_ string, text []byte) (language.Content, error) {
	l, err := readLock(text)
	if err != nil {
		return language.Content{}, err
	}
	var c language.Content
	for _, entries := range l.Dependencies {
		for name, e := range entries {
			if name = packageName(name); e.Type == "Project" {
				c.Local = append(c.Local, name)
				continue
			}
			p := language.Package{System: system, Name: name, Version: plain(e.Resolved)}
			if !slices.Contains(c.Packages, p) {
				c.Packages = append(c.Packages, p)
			}
			if e.Type == "Direct" {
				c.Direct = append(c.Direct, name)
			}
		}
	}
	return c, nil
}

// add takes a package whose file fixes its version.
func add(c *language.Content, what, name, version string) {
	version = strings.TrimSpace(version)
	if !exact.MatchString(version) {
		c.Unclear = append(c.Unclear, fmt.Sprintf("the %s %s %s does not fix a version", what, name, version))
		return
	}
	name = packageName(name)
	c.Packages = append(c.Packages, language.Package{System: system, Name: name, Version: plain(version)})
	c.Direct = append(c.Direct, name)
}

// tools reads the list of local tools. A tool brings no other packages.
func tools(_ string, text []byte) (c language.Content, err error) {
	var file struct {
		Tools map[string]struct {
			Version string `json:"version"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(text, bom), &file); err != nil {
		return language.Content{}, err
	}
	for name, tool := range file.Tools {
		add(&c, "tool", name, tool.Version)
	}
	return c, nil
}

// globalJSON reads the versions of SDKs that are packages. Other projects have
// translations in a file of this name.
func globalJSON(_ string, text []byte) (c language.Content, err error) {
	var file struct {
		SDKs map[string]string `json:"msbuild-sdks"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(text, bom), &file); err != nil {
		if bytes.Contains(text, []byte("sdk")) || bytes.Contains(text, []byte(`\u`)) {
			return language.Content{}, err
		}
		return language.Content{}, nil
	}
	for name, version := range file.SDKs {
		add(&c, "SDK", name, version)
	}
	return c, nil
}

// build is what a file of MSBuild says about packages. Conditions do not count:
// what holds only in some case is there too.
type build struct {
	asks       []item // PackageReference and GlobalPackageReference
	updates    []item // versions for those of another file
	central    []item // PackageVersion
	downloads  []item // PackageDownload, which no lock file has
	sdks       []item
	properties map[string][]string // by their names in lower case
	imports    []string
	unclear    []string
}

type item struct {
	name     string
	versions []string // as written. Empty: another file has it
}

// sources are properties that say where packages or their list come from. The lock
// file does not name a source, so nobody would see another one.
var sources = []string{
	"RestoreSources", "RestoreAdditionalProjectSources", "RestoreConfigFile", "RestoreFallbackFolders",
	"RestoreAdditionalProjectFallbackFolders", "RestorePackagesPath", "NuGetPackageRoot", "NuGetLockFilePath",
}

type element struct {
	name       string
	attributes map[string][]string // in lower case
	children   map[string][]string // the texts of the elements in it
	text       strings.Builder
}

func readBuild(text []byte) (*build, error) {
	b := &build{properties: map[string][]string{}}
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(text, bom)))
	var open []*element
	seen := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) && seen {
			return b, nil
		}
		if err != nil {
			return nil, err
		}
		switch token := token.(type) {
		case xml.Directive:
			return nil, errors.New("a declaration that MSBuild does not have")
		case xml.CharData:
			if len(open) > 0 {
				open[len(open)-1].text.Write(token)
			}
		case xml.StartElement:
			e := &element{name: strings.ToLower(token.Name.Local), attributes: map[string][]string{}, children: map[string][]string{}}
			for _, a := range token.Attr {
				name := strings.ToLower(a.Name.Local)
				e.attributes[name] = append(e.attributes[name], a.Value)
			}
			if len(open) == 0 && e.name != "project" {
				return nil, fmt.Errorf("it begins with <%s> and not with <Project>", token.Name.Local)
			}
			seen = true
			open = append(open, e)
		case xml.EndElement:
			e := open[len(open)-1]
			open = open[:len(open)-1]
			parent := ""
			if len(open) > 0 {
				up := open[len(open)-1]
				up.children[e.name] = append(up.children[e.name], strings.TrimSpace(e.text.String()))
				parent = up.name
			}
			b.take(e, parent)
		}
	}
}

func (e *element) first(name string) string {
	if values := e.attributes[name]; len(values) > 0 {
		return strings.TrimSpace(values[0])
	}
	return ""
}

func (b *build) take(e *element, parent string) {
	if parent == "propertygroup" {
		b.properties[e.name] = append(b.properties[e.name], strings.TrimSpace(e.text.String()))
		return
	}
	if name := strings.ToLower(e.first("itemname")); strings.HasPrefix(name, "package") || strings.HasPrefix(name, "globalpackage") {
		b.unclear = append(b.unclear, "a task makes items of the type "+e.first("itemname"))
	}
	for _, sdk := range e.attributes["sdk"] { // of Project and Import
		for one := range strings.SplitSeq(sdk, ";") {
			name, version, _ := strings.Cut(strings.TrimSpace(one), "/")
			if version == "" {
				version = e.first("version")
			}
			b.sdk(name, version)
		}
	}
	switch e.name {
	case "sdk":
		b.sdk(e.first("name"), e.first("version"))
	case "import":
		if len(e.attributes["sdk"]) == 0 {
			b.imports = append(b.imports, e.attributes["project"]...)
		}
	case "packagereference", "globalpackagereference", "packageversion", "packagedownload", "dotnetclitoolreference":
		var versions []string
		for _, key := range []string{"version", "versionoverride"} {
			for _, version := range slices.Concat(e.attributes[key], e.children[key]) {
				if version = strings.TrimSpace(version); version != "" {
					versions = append(versions, version)
				}
			}
		}
		each := func(key string, to *[]item) {
			for _, names := range e.attributes[key] {
				for name := range strings.SplitSeq(names, ";") {
					if name = strings.TrimSpace(name); name != "" {
						*to = append(*to, item{name: name, versions: versions})
					}
				}
			}
		}
		switch e.name {
		case "packageversion":
			each("include", &b.central)
			each("update", &b.central)
		case "packagedownload":
			each("include", &b.downloads)
			each("update", &b.downloads)
		case "dotnetclitoolreference":
			var old []item
			each("include", &old)
			for _, tool := range old {
				b.unclear = append(b.unclear, fmt.Sprintf("tada does not read the tool %s %s in a project. Use the list of local tools", tool.name, strings.Join(tool.versions, " ")))
			}
		default:
			each("include", &b.asks)
			if len(versions) > 0 {
				each("update", &b.updates)
			}
		}
	}
}

// sdk without a version comes with .NET, or global.json has the version.
func (b *build) sdk(name, version string) {
	if version != "" {
		b.sdks = append(b.sdks, item{name: name, versions: []string{version}})
	}
}

// buildFile has only what a file fixes by itself. What a project asks for is
// compared with its lock file in together, and that has the packages.
func buildFile(_ string, text []byte) (language.Content, error) {
	b, err := readBuild(text)
	if err != nil {
		return language.Content{}, err
	}
	c := language.Content{Unclear: b.unclear}
	for _, sdk := range b.sdks {
		add(&c, "SDK", sdk.name, sdk.versions[0])
	}
	for _, d := range b.downloads {
		for _, version := range d.fixed() {
			add(&c, "download", d.name, version)
		}
	}
	return c, nil
}

// fixed returns the versions of a download, which are written as [1.0.0]. Nothing:
// a property has them, and together looks at it.
func (i item) fixed() (versions []string) {
	for _, list := range i.versions {
		if strings.Contains(i.name+list, "$(") {
			return nil
		}
		for version := range strings.SplitSeq(list, ";") {
			version = strings.TrimSpace(version)
			if inner, ok := strings.CutPrefix(version, "["); ok && strings.HasSuffix(inner, "]") {
				version = strings.TrimSuffix(inner, "]")
				if low, high, two := strings.Cut(version, ","); two && strings.TrimSpace(low) == strings.TrimSpace(high) {
					version = low
				}
			}
			versions = append(versions, version)
		}
	}
	return versions
}

// plain is a version as NuGet writes it: three numbers, or four if the last one is
// not zero, and nothing after a plus.
func plain(version string) string {
	version, _, _ = strings.Cut(strings.TrimSpace(version), "+")
	numbers, label, preview := strings.Cut(version, "-")
	if strings.Contains(numbers, "*") {
		return version
	}
	parts := strings.Split(numbers, ".")
	for i, part := range parts {
		if parts[i] = strings.TrimLeft(part, "0"); parts[i] == "" {
			parts[i] = "0"
		}
	}
	for len(parts) < 3 {
		parts = append(parts, "0")
	}
	if len(parts) == 4 && parts[3] == "0" {
		parts = parts[:3]
	}
	if numbers = strings.Join(parts, "."); preview {
		return numbers + "-" + label
	}
	return numbers
}

// asked is a version as a lock file repeats it: 4.2 means [4.2.0, ).
func asked(version string) string {
	version = strings.ToLower(strings.ReplaceAll(version, " ", ""))
	if version == "" {
		return ""
	}
	if !strings.ContainsAny(version[:1], "[(") {
		return "[" + plain(version) + ",)"
	}
	inner := strings.Trim(version, "[]()")
	low, high, two := strings.Cut(inner, ",")
	if !two {
		high = low
	}
	for _, bound := range []*string{&low, &high} {
		if *bound != "" {
			*bound = plain(*bound)
		}
	}
	return version[:1] + low + "," + high + version[len(version)-1:]
}

// repository has all files of a repository that name packages.
type repository struct {
	builds map[string]*build
	locks  map[string]lock
	texts  map[string][]byte
}

// together compares each project with its lock file: dotnet restore brings an old
// one up to date without a word, and then with packages that nobody saw.
func together(files map[string][]byte) map[string][]string {
	r := repository{builds: map[string]*build{}, locks: map[string]lock{}, texts: files}
	for name, text := range files {
		if strings.HasSuffix(strings.ToLower(name), ".lock.json") {
			if l, err := readLock(text); err == nil { // otherwise as if it were missing
				r.locks[name] = l
			}
		} else if file, ok := more(name); ok && file.Read != nil {
			if b, err := readBuild(text); err == nil {
				r.builds[name] = b
			}
		}
	}
	unclear := map[string][]string{}
	say := func(file, text string) {
		if !slices.Contains(unclear[file], text) {
			unclear[file] = append(unclear[file], text)
		}
	}
	shared := map[string]map[string]bool{} // what other files ask for, and whether a lock file has it
	for _, name := range slices.Sorted(maps.Keys(r.builds)) {
		b, scope := r.builds[name], r.scope(name)
		r.places(name, b, scope, say)
		if !isProject.MatchString(strings.ToLower(name)) {
			for _, ask := range b.asks {
				if shared[name] == nil {
					shared[name] = map[string]bool{}
				}
				for _, one := range scope.expand(ask.name) {
					text := one + scope.says(ask)
					if !shared[name][text] {
						shared[name][text] = false // named, and not found yet
					}
				}
			}
			continue
		}
		r.project(name, scope, shared, say)
	}
	for file, asks := range shared {
		for ask, found := range asks {
			if !found {
				say(file, ask+" is in no packages.lock.json")
			}
		}
	}
	return unclear
}
