package golang

import (
	"path"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"tada/internal/language"
)

// goMod reads go.mod, which since Go 1.17 names every module that a build needs.
func goMod(name string, text []byte) (language.Content, error) {
	file, err := modfile.Parse(name, text, nil)
	if err != nil {
		return language.Content{}, err
	}
	var c language.Content
	if file.Module != nil {
		c.Itself = file.Module.Mod.Path
	}
	for _, r := range file.Require {
		mod, local := replaced(r.Mod, file.Replace)
		if local {
			continue
		}
		c.Packages = append(c.Packages, language.Package{System: system, Name: mod.Path, Version: mod.Version})
		if !r.Indirect {
			c.Direct = append(c.Direct, mod.Path)
		}
	}
	return c, nil
}

// replaced returns what a build takes for a module. local is a directory of the
// repository.
func replaced(mod module.Version, replace []*modfile.Replace) (found module.Version, local bool) {
	found = mod
	for _, r := range replace {
		if r.Old.Path != mod.Path || r.Old.Version != "" && r.Old.Version != mod.Version {
			continue
		}
		found, local = r.New, r.New.Version == ""
		if r.Old.Version != "" { // it wins over one for every version
			break
		}
	}
	return found, local
}

func goWork(name string, text []byte) (language.Content, error) {
	file, err := modfile.ParseWork(name, text, nil)
	if err != nil {
		return language.Content{}, err
	}
	var c language.Content
	for _, use := range file.Use {
		c.Uses = append(c.Uses, path.Join(use.Path, "go.mod"))
	}
	for _, r := range file.Replace {
		if r.New.Version != "" {
			c.Packages = append(c.Packages, language.Package{System: system, Name: r.New.Path, Version: r.New.Version})
			c.Direct = append(c.Direct, r.New.Path)
		}
	}
	return c, nil
}
