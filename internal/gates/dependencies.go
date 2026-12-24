package gates

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"tada/definitions/licences"
	"tada/internal/gates/packages"
	"tada/internal/gates/rule"
)

// lookups is how many packages are looked up at the same time.
const lookups = 8

// dependencies lists the packages that a change adds or changes, and what is
// known about them. It reads files and runs nothing, so it needs no sandbox.
func (j *job) dependencies(ctx context.Context) (Result, error) {
	result := Result{NotChecked: []string{
		"Whether a new package is needed, and whether it is the one that its name promises.",
		"Vulnerabilities that nobody has published yet, and those of packages that main has already.",
		"Packages that only code or a script names, such as setup.py, and changes in a copy of a package, such as in vendor.",
	}}
	before, err := j.named(ctx, j.before.files)
	if err != nil {
		return Result{}, err
	}
	after, err := j.named(ctx, j.after.files)
	if err != nil {
		return Result{}, err
	}
	changes := packages.Compare(before, after)
	allowed, err := packages.LicencesFor(licences.Files, j.spec.Name)
	if err != nil {
		return Result{}, err
	}
	found := rule.Dependencies{Unreadable: changes.Unreadable, Unclear: changes.Unclear}
	if found.Changed, err = j.lookUp(ctx, changes.Changes, allowed); err != nil {
		return Result{}, err
	}

	var problems []string
	problem := func(text string, bad func(rule.Dependency) string) {
		var names []string
		for _, d := range found.Changed {
			if about := bad(d); about != "" {
				names = append(names, d.System+" "+d.Name+" "+d.Version+" ("+about+")")
			}
		}
		if len(names) > 0 {
			problems = append(problems, text+": "+list(names)+".")
		}
	}
	problem("These packages have known vulnerabilities that main does not have. Take a version without them, or do without the package", func(d rule.Dependency) string {
		const most = 3
		if more := len(d.NewVulnerabilities) - most; more > 0 {
			return fmt.Sprintf("%s and %d more", strings.Join(d.NewVulnerabilities[:most], ", "), more)
		}
		return strings.Join(d.NewVulnerabilities, ", ")
	})
	problem("The licence of these packages is not on the list of the owner, or is not known. Do without the package, or take another one", func(d rule.Dependency) string {
		if !d.Known || d.Source != "" || d.LicenceAllowed || d.LicenceOnMain {
			return ""
		}
		return d.Licence
	})
	problem("These packages do not come from the public registry. Take them from there", func(d rule.Dependency) string { return d.Source })
	problem("The registry data of tada does not have these packages. Check the name. A version that is only some hours old is not there yet: take an older one", func(d rule.Dependency) string {
		if d.Known || d.Source != "" {
			return ""
		}
		return "unknown"
	})
	if len(found.Unreadable) > 0 {
		problems = append(problems, "tada cannot read the packages in these changed files: "+list(found.Unreadable)+".")
	}
	if len(found.Unclear) > 0 {
		problems = append(problems, "It is not clear which packages this brings. Fix an exact version, and bring the lock file up to date with the package manager: "+list(found.Unclear)+".")
	}
	good := "No new or changed packages."
	if count := len(found.Changed); count > 0 {
		names := make([]string, count)
		for i, d := range found.Changed {
			names[i] = describe(d)
		}
		good = fmt.Sprintf("%d new or changed packages, without new known vulnerabilities and with allowed licences: %s.", count, list(names))
	}
	err = j.judge(Dependencies, &result, found, problems, good)
	return result, err
}

func describe(d rule.Dependency) string {
	text := d.System + " " + d.Name + " " + d.Version + " ("
	if len(d.Before) == 0 {
		text += "new, "
	} else {
		text += "before " + strings.Join(d.Before, " and ") + ", "
	}
	return text + d.Licence + ")"
}

// named reads the files that name packages. One that is too large was there
// before, because changed_files refuses it in a change.
func (j *job) named(ctx context.Context, all files) (map[string][]byte, error) {
	texts := map[string][]byte{}
	for name, f := range all {
		if !packages.Is(name) || f.mode == link || f.mode == submodule {
			continue
		}
		text, ok, err := j.change.Repository.text(ctx, f)
		if err != nil {
			return nil, err
		}
		if ok {
			texts[name] = []byte(text)
		}
	}
	return texts, nil
}

// lookUp asks what is known about each package, and about those that it
// replaces if that matters.
func (j *job) lookUp(ctx context.Context, changes []packages.Change, allowed packages.Licences) ([]rule.Dependency, error) {
	if len(changes) > 0 && j.packages == nil {
		return nil, errors.New("the change has new packages, and nothing here knows packages")
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	found := make([]rule.Dependency, len(changes))
	var group sync.WaitGroup
	places := make(chan struct{}, lookups)
	for i, change := range changes {
		group.Go(func() {
			places <- struct{}{}
			defer func() { <-places }()
			if ctx.Err() != nil {
				return
			}
			var err error
			if found[i], err = j.about(ctx, change, allowed); err != nil {
				cancel(err)
			}
		})
	}
	group.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return found, nil
}

func (j *job) about(ctx context.Context, change packages.Change, allowed packages.Licences) (rule.Dependency, error) {
	d := rule.Dependency{
		System: change.System, Name: change.Name, Version: change.Version, Source: change.Source,
		Before: change.Before, Direct: change.Direct, Files: change.Files, Licence: "unknown",
	}
	if change.Source != "" {
		return d, nil // the registry would answer for another package
	}
	info, err := j.packages.Find(ctx, change.Package)
	if err != nil || !info.Known {
		return d, err
	}
	d.Known, d.Vulnerabilities, d.NewVulnerabilities = true, info.Advisories, info.Advisories
	if !info.Published.IsZero() {
		d.Published = info.Published.UTC().Format(time.DateOnly)
	}
	d.Licence, d.LicenceAllowed = allowed.Of(change.Package, info.Licences)
	if len(d.Vulnerabilities) == 0 && d.LicenceAllowed {
		return d, nil
	}
	// An update is no worse for what main has already.
	for _, version := range change.Before {
		was := change.Package
		was.Version = version
		old, err := j.packages.Find(ctx, was)
		if err != nil {
			return d, err
		}
		if !old.Known {
			continue
		}
		d.NewVulnerabilities = slices.DeleteFunc(slices.Clone(d.NewVulnerabilities), func(id string) bool { return slices.Contains(old.Advisories, id) })
		if licence, _ := allowed.Of(was, old.Licences); licence == d.Licence {
			d.LicenceOnMain = true
		}
	}
	return d, nil
}
