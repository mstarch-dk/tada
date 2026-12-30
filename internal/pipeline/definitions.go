package pipeline

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"tada/internal/agentrun"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/platformconfig"
)

// Versions finds the versions of the definitions that the owner signed (ADR-0036).
// platformconfig.Store does it.
type Versions interface {
	// Follow returns the version with this number, or the newest one for 0. It never
	// takes another one instead: platformconfig.NeedsPerson says which errors are for
	// a person.
	Follow(ctx context.Context, number int) (platformconfig.Loaded, error)
}

// Supported says why this version of tada cannot run definitions that are valid.
// It is asked before a version is stored and each time somebody follows one, so that
// a run finds out before it costs anything.
func Supported(set *definition.Set) error {
	for _, name := range []string{pipelineName, workName, backlog.Planner, backlog.Rework} {
		if _, ok := set.Pipelines[name]; !ok {
			return fmt.Errorf("there is no pipeline %s, which tada starts by this name", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(set.Pipelines)) {
		if err := supported(set, set.Pipelines[name]); err != nil {
			return fmt.Errorf("the pipeline %s cannot run: %w", name, err)
		}
	}
	return nil
}

// version returns the definitions of a run. The number is in its plan, so that they
// stay the same to its end; 0 is the newest version, for a run that begins and for
// one from before TASK-21.34.
func (a *Activities) version(ctx context.Context, number int) (platformconfig.Loaded, error) {
	if a.Definitions == nil {
		return platformconfig.Loaded{}, errors.New("this worker has no definitions")
	}
	found, err := a.Definitions.Follow(ctx, number)
	if platformconfig.NeedsPerson(err) {
		return found, person("%v. See docs/runbooks/platform-config.md", err)
	}
	return found, err
}

// pipelineOf returns a pipeline that this worker can run.
func pipelineOf(set *definition.Set, name string) (definition.Pipeline, error) {
	pipeline, ok := set.Pipelines[name]
	if !ok {
		return definition.Pipeline{}, person("there is no pipeline %s", name)
	}
	if err := supported(set, pipeline); err != nil {
		return definition.Pipeline{}, person("the pipeline %s cannot run: %v", name, err)
	}
	return pipeline, nil
}

// usedBy returns the definitions for the manifest of a step. A run from before
// TASK-21.34 kept only its pipeline.
func usedBy(followed platformconfig.Loaded, settings Settings, in StepInput) ([]agentrun.Definition, error) {
	used, err := followed.Used(settings.pipeline())
	if err != nil {
		return nil, err
	}
	if at := slices.IndexFunc(used, isPipeline); at >= 0 && in.Plan.Pipeline != nil {
		used[at] = *in.Plan.Pipeline
	}
	return used, nil
}

func isPipeline(d agentrun.Definition) bool { return d.Kind == "pipeline" }

// newestSet is for whoever makes a run or prepares one. The error is for a person if
// it is unusable.
func newestSet(ctx context.Context, versions Versions) (*definition.Set, error) {
	found, err := versions.Follow(ctx, 0)
	if platformconfig.NeedsPerson(err) {
		return nil, unusablef("%w", err)
	}
	return found.Set, err
}
