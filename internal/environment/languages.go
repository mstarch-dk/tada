package environment

import (
	"fmt"
	"strings"

	"tada/internal/language"
	"tada/internal/language/languages"
	"tada/internal/language/present"
)

// capabilities says which languages the files are in, and what tada can check in
// each, before the repository is connected. The verdict does not depend on it.
func (r Report) capabilities(line func(string, ...any)) {
	line("")
	line("## What tada can check")
	line("")
	line("By the names of %d files, without what package managers installed.", r.Files.All)
	for _, found := range r.Files.Languages {
		for _, p := range languages.All {
			if p.Name != found.Name {
				continue
			}
			line("")
			line("### %s", p.Name)
			line("")
			if len(found.Endings) > 0 {
				line("Files: %d (%s)", found.Files, code(strings.Join(found.Endings, " ")))
			} else {
				line("Files: %d, which only name packages", found.Files)
			}
			line("")
			line("| | Level | What tada does | What that means for the work |")
			line("| --- | --- | --- | --- |")
			for _, c := range p.Capabilities() {
				line("| %s | %s | %s | %s |", c.Title, strings.ReplaceAll(string(c.Level), "_", " "), c.Means, c.Work)
			}
		}
	}
	if len(r.Files.Others) > 0 {
		var others []string
		for _, other := range r.Files.Others {
			others = append(others, fmt.Sprintf("%s %d", code(other.Ending), other.Files))
		}
		line("")
		line("### Other files")
		line("")
		line("The most frequent endings: %s. %s", strings.Join(others, ", "), language.Unknown)
	}
}

func countFiles(names []string) present.Files { return present.Count(languages.All, names) }
