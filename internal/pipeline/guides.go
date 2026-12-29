package pipeline

import (
	"context"
	"fmt"
	"strings"

	"tada/internal/definition"
	"tada/internal/executor"
	"tada/internal/sandbox"
)

// GuidesDir has the guides of an agent. It is not in the repository, so a guide
// is never part of a change.
const GuidesDir = executor.Workspace + "/guides"

// guidesText tells an agent which guides it can read. They are texts of tada, so
// they are not marked as data. Without guides, a task has no word about them.
func guidesText(guides []definition.Guide) string {
	if len(guides) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nYou can read a guide with advice for the work, and you decide whether you follow it. No check asks for that:\n\n")
	for _, g := range guides {
		fmt.Fprintf(&b, "- %s/%s.md: if %s\n", GuidesDir, g.Name, g.ReadWhen)
	}
	return b.String() + "\n"
}

// putGuides writes them into a sandbox. A second call writes the same.
func putGuides(ctx context.Context, sandboxes sandbox.Provider, id string, guides []definition.Guide) error {
	for _, g := range guides {
		code, err := sandboxes.Exec(ctx, id, sandbox.Command{
			Args:  []string{"sh", "-c", `mkdir -p "$0" && cat >"$0/$1.md"`, GuidesDir, g.Name},
			Stdin: strings.NewReader(g.Text),
		})
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("the guide %s: exit code %d", g.Name, code)
		}
	}
	return nil
}
