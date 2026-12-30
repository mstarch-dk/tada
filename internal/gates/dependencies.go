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
	packageage "tada/definitions/package-age"
	"tada/internal/gates/packages"
	"tada/internal/gates/rule"
	"tada/internal/language"
)

// lookups is how many packages are looked up at the same time.
const lookups = 8

// dependencies lists the packages that a change adds or changes, and what is
// known about them. It reads files and runs nothing, so it needs no sandbox.
func (j *job) dependencies(ctx context.Context) (Result, error) {
	result := Result{NotChecked: []string{
		"Whether a new package is needed, and whether it is the one that its name promises.",
		"Vulnerabilities that nobody has published yet, and those of packages that main has already.",
		"Packages that only code or a script names" + suchAs("", j.languages.Elsewhere()) + ", and changes in a copy of a package" + suchAs("in ", j.languages.Copies()) + ".",
	}}
	before, err := j.named(ctx, j.before.files)
	if err != nil {
		return Result{}, err
	}
	after, err := j.named(ctx, j.after.files)
	if err != nil {
		return Result{}, err
	}
	changes := packages.Compare(j.languages, before, after)
	allowed, err := packages.LicencesFor(j.languages, licences.Files, j.spec.Name)
	if err != nil {
		return Result{}, err
	}
	days, err := packages.DaysFor(packageage.Files, j.spec.Name)
	if err != nil {
		return Result{}, err
	}
	found := rule.Dependencies{WaitDays: days, Unreadable: changes.Unreadable, Unclear: changes.Unclear}
	if found.Changed, err = j.lookUp(ctx, changes.Changes, allowed, days); err != nil {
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
		return some(d.NewVulnerabilities)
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
	// One day more, because a package manager can take the whole of the day that it is told.
	oldEnough := j.now.AddDate(0, 0, -days-1).UTC().Format(time.DateOnly)
	problem(fmt.Sprintf("These versions are too new. This repository takes only versions that are at least %d days old, because a malicious one is often found within days. Take one from %s or before, also of the packages that only other packages need, or leave this update for later%s", days, oldEnough, older(j.languages, oldEnough)), func(d rule.Dependency) string {
		if !d.Known || !tooNew(d, days) || len(d.Fixes) > 0 {
			return ""
		}
		if d.Published == "" {
			return "no date of publication, so take another version"
		}
		text := "passes from " + d.PassesFrom // first: a long text is cut
		if d.FixedBy != "" {
			text += "; " + d.FixedBy + " has the repair too"
		}
		return text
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
		var early []string
		for _, d := range found.Changed {
			if len(d.Fixes) > 0 {
				early = append(early, d.System+" "+d.Name+" "+d.Version+" ("+some(d.Fixes)+")")
			}
		}
		if len(early) > 0 {
			good = fmt.Sprintf("%s(%d): %s%s %s", passedEarly, len(early), list(early), lookFirst, good)
		}
	}
	err = j.judge(Dependencies, &result, found, problems, good)
	return result, err
}

// suchAs names examples, if there are any.
func suchAs(where string, examples []string) string {
	if len(examples) == 0 {
		return ""
	}
	return ", such as " + where + strings.Join(examples, " or ")
}

// older says how package managers choose versions from a day or before.
func older(languages language.Set, day string) string {
	var text strings.Builder
	var after []string
	for _, registry := range languages.Registries() {
		if registry.Older == nil {
			continue
		}
		command, then := registry.Older(day)
		if text.Len() == 0 {
			text.WriteString(". \"" + command + "\" chooses such versions")
		} else {
			text.WriteString(", and so does \"" + command + "\"")
		}
		if then != "" {
			after = append(after, then)
		}
	}
	for _, then := range after {
		text.WriteString(". " + then)
	}
	return text.String()
}

const (
	passedEarly = "Newer than this repository wants, and let through because they repair a known vulnerability of the version on main that no older version repairs "
	lookFirst   = ". Look at them first."
)

// EarlyPackages returns the versions that did not have to wait, each with the
// vulnerability that it repairs, from the summary of a result of dependencies
// that is good, or nothing. The registry has them, so nobody made up a name.
func EarlyPackages(summary string) string {
	names, ok := strings.CutPrefix(summary, passedEarly)
	if !ok {
		return ""
	}
	names, _, _ = strings.Cut(names, lookFirst)
	return names
}

// some shows the first of the names of vulnerabilities.
func some(ids []string) string {
	const most = 3
	if more := len(ids) - most; more > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(ids[:most], ", "), more)
	}
	return strings.Join(ids, ", ")
}

// tooNew says that a version has to wait, if nothing excuses it. Without a date,
// nobody knows.
func tooNew(d rule.Dependency, days int) bool {
	return days > 0 && (d.Published == "" || d.AgeDays < days)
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
		if !j.namesPackages(name) || f.mode == link || f.mode == submodule {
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
func (j *job) lookUp(ctx context.Context, changes []packages.Change, allowed packages.Licences, days int) ([]rule.Dependency, error) {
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
			if found[i], err = j.about(ctx, change, allowed, days); err != nil {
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

func (j *job) about(ctx context.Context, change packages.Change, allowed packages.Licences, days int) (rule.Dependency, error) {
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
		const day = 24 * time.Hour
		d.AgeDays = int(j.now.Sub(info.Published) / day)
		if d.AgeDays < days {
			// A minute later, because the seconds are cut.
			d.PassesFrom = info.Published.Add(time.Duration(days)*day + time.Minute).UTC().Format("2006-01-02 15:04 UTC")
		}
	}
	early := tooNew(d, days) && len(change.Gone) > 0
	d.Licence, d.LicenceAllowed = allowed.Of(change.Package, info.Licences)
	if len(d.Vulnerabilities) == 0 && d.LicenceAllowed && !early {
		return d, nil
	}
	replaced := map[string]packages.Info{} // by version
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
		if slices.Contains(change.Gone, version) {
			replaced[version] = old
		}
	}
	if early {
		d.Fixes, d.FixedBy, err = j.repairs(ctx, change, info, replaced, days)
	}
	return d, err
}

// alternatives is how many older versions are looked up for a version that may
// not have to wait.
const alternatives = 10

// repairs returns the known vulnerabilities of the replaced versions that a
// version repairs, and that no version repairs that is old enough. Without the
// second half, a version of today could come in wherever main has an old
// vulnerability. by is such an older version, if there is one.
func (j *job) repairs(ctx context.Context, change packages.Change, info packages.Info, replaced map[string]packages.Info, days int) (fixes []string, by string, err error) {
	var since time.Time // the oldest version that has one of them
	main := map[string]bool{}
	majors := []string{major(change.Version)}
	for version, old := range replaced {
		vulnerable := false
		for _, id := range old.Advisories {
			main[id] = true
			if slices.Contains(info.Advisories, id) {
				continue
			}
			vulnerable = true
			if !slices.Contains(fixes, id) {
				fixes = append(fixes, id)
			}
		}
		if vulnerable {
			majors = append(majors, major(version))
			if since.IsZero() || old.Published.Before(since) {
				since = old.Published
			}
		}
	}
	if len(fixes) == 0 {
		return nil, "", nil
	}
	slices.Sort(fixes)
	releases, err := j.packages.Releases(ctx, change.Package)
	if err != nil {
		return nil, "", err
	}
	limit := j.now.Add(-time.Duration(days) * 24 * time.Hour)
	preview := previewOf(j.languages.Registry(change.System))
	releases = slices.DeleteFunc(slices.Clone(releases), func(r packages.Release) bool {
		return r.Published.IsZero() || r.Published.After(limit) || !r.Published.After(since) || r.Deprecated || !slices.Contains(majors, major(r.Version))
	})
	slices.SortStableFunc(releases, func(a, b packages.Release) int {
		if before := preview(a.Version); before != preview(b.Version) {
			if before {
				return 1
			}
			return -1
		}
		return b.Published.Compare(a.Published)
	})
	for _, r := range releases[:min(len(releases), alternatives)] {
		other := change.Package
		other.Version = r.Version
		older, err := j.packages.Find(ctx, other)
		if err != nil {
			return nil, "", err
		}
		if !older.Known || slices.ContainsFunc(older.Advisories, func(id string) bool { return !main[id] }) {
			continue // the gate would not let it through
		}
		left := slices.DeleteFunc(slices.Clone(fixes), func(id string) bool { return !slices.Contains(older.Advisories, id) })
		if len(left) < len(fixes) && by == "" {
			by = r.Version
		}
		if fixes = left; len(fixes) == 0 {
			break
		}
	}
	return fixes, by, nil
}

// major is the first number of a version.
func major(version string) string {
	if _, rest, ok := strings.Cut(version, "!"); ok { // an epoch, which some registries have
		version = rest
	}
	version = strings.TrimPrefix(version, "v")
	if end := strings.IndexFunc(version, func(r rune) bool { return r < '0' || r > '9' }); end >= 0 {
		return version[:end]
	}
	return version
}

// previewOf returns what says that a version is one before a release.
func previewOf(registry *language.Packages) func(version string) bool {
	if registry != nil && registry.Preview != nil {
		return registry.Preview
	}
	return func(version string) bool {
		version, _, _ = strings.Cut(version, "+")
		return strings.Contains(version, "-")
	}
}
