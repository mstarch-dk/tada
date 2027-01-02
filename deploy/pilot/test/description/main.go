// Command description prints the label of a snapshot of an environment, so that
// run.sh can make one without its toolchains and dependencies.
package main

import (
	"encoding/json"
	"log"
	"os"
	"strings"

	"tada/internal/environment"
)

func main() {
	spec, err := environment.Load(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	snapshot := environment.Snapshot{Specification: spec, Commit: strings.Repeat("a", 40), Day: "2027-01-01"}
	if err := json.NewEncoder(os.Stdout).Encode(snapshot); err != nil {
		log.Fatal(err)
	}
}
