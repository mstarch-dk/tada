package backlogimport

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/redact"
)

// Import stores a plan in the backlog of a repository, or nothing. Only a
// person with the role admin may. accepted is how many losses they accept: it
// must be all of them, so that nobody loses something without having seen it.
//
// A second import of the same project changes nothing, and there is true. It is
// refused if an item was changed or deleted in tada since, or if the project is
// another one now: tada does not merge two backlogs.
//
// confirm gets the texts just before they would be stored, and its error stops
// the import: a person has to confirm secrets in them.
func Import(ctx context.Context, b backlog.Backlog, who backlog.Actor, repository uuid.UUID, p Plan, accepted int, confirm func([]auth.Typed) error) (there bool, err error) {
	err = b.Import(ctx, who, repository, func(q *db.Queries) (int, error) {
		if accepted != len(p.Losses) {
			return 0, backlog.Refuse(backlog.ErrRefused, "%d values of the project have no place in tada, and you accepted %d. Nothing was imported", len(p.Losses), accepted)
		}
		if len(p.Items) == 0 {
			return 0, backlog.Refuse(backlog.ErrInvalid, "the project has no tasks")
		}
		used, err := q.ListUsedNumbers(ctx, pg.UUID(repository))
		if err != nil {
			return 0, err
		}
		now, err := backlog.ReadWhole(ctx, q, repository)
		if err != nil {
			return 0, err
		}
		if fresh(p, used, now) {
			if err := confirm(p.Texts()); err != nil {
				return 0, err
			}
			return len(p.Items), Write(ctx, q, repository, p)
		}
		if differences := since(p, used, now); len(differences) > 0 {
			const most = 20
			more := ""
			if len(differences) > most {
				more = fmt.Sprintf("\n  and %d more", len(differences)-most)
				differences = differences[:most]
			}
			return 0, backlog.Refuse(backlog.ErrRefused, "This backlog has items or milestones of the project already, and they are not the same. Nothing was imported:\n  %s%s", strings.Join(differences, "\n  "), more)
		}
		there = true
		return 0, nil
	})
	return there, err
}

// fresh says that nothing of the plan is there.
func fresh(p Plan, used []string, now backlog.Whole) bool {
	return !slices.ContainsFunc(p.Items, func(i Item) bool { return slices.Contains(used, i.Number) }) &&
		!slices.ContainsFunc(p.Milestones, func(g Goal) bool {
			return slices.ContainsFunc(now.Milestones, func(m backlog.Milestone) bool { return m.Key == g.Key })
		})
}

// since names what is not as the import of this plan left it.
func since(p Plan, used []string, now backlog.Whole) []string {
	var found []string
	add := func(format string, args ...any) { found = append(found, fmt.Sprintf(format, args...)) }
	stored := Unmap(now)
	for _, g := range p.Milestones {
		i := slices.IndexFunc(stored.Milestones, func(m OutMilestone) bool { return m.Key == g.Key })
		switch {
		case i < 0:
			add("%s is not in tada", g.Key)
		case stored.Milestones[i].Goal != g: // its description is not in the import, so it does not count
			add("%s is another milestone in tada, or was changed", g.Key)
		}
	}
	// The way out and in again gives the plan that an import now would need.
	var back Project
	for _, t := range stored.Tasks {
		if strings.HasPrefix(t.ID, draftPrefix) {
			back.Drafts = append(back.Drafts, t.Summary) // as Backlog.md gives them
		} else {
			back.Tasks = append(back.Tasks, t)
		}
	}
	for _, m := range stored.Milestones {
		back.ArchivedMilestones = append(back.ArchivedMilestones, ArchivedMilestone{ID: m.Key, Title: m.Title})
	}
	planned := map[string]Item{}
	for _, i := range Map(back, p.At).Items {
		planned[i.Number] = i
	}
	history := map[string][]backlog.Entry{}
	for _, i := range now.Items {
		history[i.Number] = i.History
	}
	for _, i := range p.Items {
		entries, exists := history[i.Number]
		if !exists {
			if slices.Contains(used, i.Number) {
				add("%s was deleted in tada", i.Number)
			} else {
				add("%s is new in Backlog.md", i.Number)
			}
			continue
		}
		if !slices.ContainsFunc(entries, func(e backlog.Entry) bool { return e.Imported }) {
			add("%s was made in tada, and is another item", i.Number)
			continue
		}
		at := made(entries)
		if changed := slices.IndexFunc(entries, func(e backlog.Entry) bool { return !e.Imported && !e.At.Equal(at) }); changed >= 0 {
			e := entries[changed]
			add("%s was changed in tada since: %s, by %s, %s", i.Number, e.Field, e.By, stamp(e.At))
			continue
		}
		if fields := differ(i, planned[i.Number]); len(fields) > 0 {
			add("%s was changed in Backlog.md since: %s", i.Number, strings.Join(fields, ", "))
		}
	}
	return found
}

// differ names the fields in which two items are not the same.
func differ(a, b Item) []string {
	x, y := fieldsOf(a), fieldsOf(b)
	var names []string
	for _, name := range slices.Sorted(maps.Keys(x)) {
		if x[name] != y[name] {
			names = append(names, name)
		}
	}
	return names
}

func fieldsOf(i Item) map[string]string {
	// These have no order in tada.
	i.BlockedBy, i.Assignees = slices.Sorted(slices.Values(i.BlockedBy)), slices.Sorted(slices.Values(i.Assignees))
	i.History = slices.Clone(i.History)
	slices.SortStableFunc(i.History, func(a, b Event) int { return cmp.Or(a.At.Compare(b.At), strings.Compare(a.Field, b.Field)) })
	var fields map[string]json.RawMessage
	raw, err := json.Marshal(i)
	if err == nil {
		err = json.Unmarshal(raw, &fields)
	}
	if err != nil {
		return map[string]string{"everything": err.Error()} // cannot happen: it has only texts, numbers and times
	}
	texts := map[string]string{}
	for name, value := range fields {
		if text := string(value); text != "[]" { // the same as none
			texts[name] = text
		} else {
			texts[name] = "null"
		}
	}
	return texts
}

// Texts are those that an import would store, by the item and the field.
func (p Plan) Texts() []auth.Typed {
	var texts []auth.Typed
	for _, g := range p.Milestones {
		texts = append(texts, auth.Typed{Field: g.Key + ", title", Text: g.Title})
	}
	for _, i := range p.Items {
		fields := fieldsOf(i)
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			var value any
			if json.Unmarshal([]byte(fields[name]), &value) != nil {
				continue // cannot happen: fieldsOf wrote it
			}
			var all []string
			redact.MapStrings(value, func(s string) string {
				all = append(all, s)
				return s
			})
			texts = append(texts, auth.Typed{Field: i.Number + ", " + named(name), Text: strings.Join(all, "\n")})
		}
	}
	return texts
}

var capital = regexp.MustCompile(`\B[A-Z]`)

// named has the name of a field of Item for a person.
func named(field string) string {
	switch field {
	case "Body":
		return "description"
	case "DoneList":
		return "definition of done"
	}
	return strings.ToLower(capital.ReplaceAllString(field, " $0"))
}
