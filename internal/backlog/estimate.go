package backlog

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// What a release will probably cost, from what earlier runs did. It is no promise:
// the limits are what holds.

const (
	fewestRuns = 3  // fewer say nothing
	mostRuns   = 20 // the last ones, because models and prompts change
)

// Cost is what a person sees about money before a release.
type Cost struct {
	Model     string // of the agent that does the work; empty if none is set
	Estimates []Estimate
	// RunLimit ends a run. DayLeft is what runs may still begin with in 24 hours,
	// of DayLimit.
	RunLimit, DayLimit, DayLeft int64
	Free                        bool // tada starts runs here without a paid model
}

// Estimate is for one type of work with that model and the pipeline of the repository, in millionths of a euro.
type Estimate struct {
	Type            string
	Runs            int // none: there is no estimate
	Median, Highest int64
	Elsewhere       bool // from all repositories, because this one has too few
}

func (b Backlog) cost(ctx context.Context, q *db.Queries, repository uuid.UUID, startSettings []byte) (c Cost, err error) {
	var settings struct {
		Mode string `json:"gateway_mode"`
	}
	if len(startSettings) > 0 && json.Unmarshal(startSettings, &settings) != nil {
		settings.Mode = "" // PreviewRelease says that they cannot be read
	}
	limits, err := q.GetControls(ctx)
	if err != nil {
		return c, err
	}
	use, err := q.GetUse(ctx)
	if err != nil {
		return c, err
	}
	c = Cost{
		RunLimit: limits.RunCostMicroeuro, DayLimit: limits.DayCostMicroeuro,
		DayLeft: max(0, limits.DayCostMicroeuro-use.SpentMicroeuro-use.ReservedMicroeuro), Free: settings.Mode == "fake" || settings.Mode == "replay",
	}
	if b.Model != nil {
		c.Model = b.Model(ctx, q, pg.UUID(repository))
	}
	var rows []db.ListCostsOfWorkRow
	if c.Model != "" {
		if rows, err = q.ListCostsOfWork(ctx, db.ListCostsOfWorkParams{RepositoryID: pg.UUID(repository), Model: c.Model, Pipeline: pipelineOf(startSettings), Most: mostRuns}); err != nil {
			return c, err
		}
	}
	for _, workType := range ReleaseTypes(startSettings) {
		e := Estimate{Type: workType}
		for _, row := range rows { // those of this repository come first
			if row.WorkType == workType && row.Runs >= fewestRuns && e.Runs == 0 {
				e.Runs, e.Median, e.Highest, e.Elsewhere = int(row.Runs), row.Median, row.Highest, !row.Own
			}
		}
		c.Estimates = append(c.Estimates, e)
	}
	return c, nil
}
