package promotion

import (
	"fmt"
	"strings"

	"tada/internal/environment"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// What GitHub demands before a merge and tada does not check. The texts are from
// the environment of the repository, which the owner of tada reviewed.

func checksMessage(checks []environment.Check, compared bool) *tadav1.RequiredChecks {
	all := &tadav1.RequiredChecks{Compared: compared}
	for _, check := range checks {
		all.NotCovered = append(all.NotCovered, &tadav1.RequiredCheck{Name: check.Name, Missing: check.NotCovered})
	}
	return all
}

// pullChecks are rows of the table of a pull request. If tada covers all of them,
// there is none.
func pullChecks(checks []environment.Check, compared bool) string {
	if !compared {
		return "| Can still fail here | Nobody has compared the required checks of this repository with those of tada |\n"
	}
	var b strings.Builder
	for _, check := range checks {
		fmt.Fprintf(&b, "| Can still fail here | `%s`. tada does not check: %s |\n", harmless(check.Name), strings.ReplaceAll(harmless(strings.Join(check.NotCovered, ". ")), "|", "/"))
	}
	return b.String()
}
