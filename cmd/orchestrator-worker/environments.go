package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"tada/internal/environment"
	"tada/internal/gen/db"
	"tada/internal/pipeline"
)

// environments says whether the sandbox server has what the runs of each
// repository start: the snapshot, and the images of its services. It asks the
// same way as a run, so through docker-proxy.
func (c console) environments(ctx context.Context) error {
	place, err := newPlace(ctx, c.getenv)
	if err != nil {
		return err
	}
	if place == nil {
		return errors.New("this installation has no sandboxes")
	}
	repositories, err := db.New(c.pool).ListRepositories(ctx)
	if err != nil {
		return err
	}
	var products []string
	for _, r := range repositories {
		products = append(products, r.ProductName)
	}
	return c.checkEnvironments(ctx, place.snapshots, products)
}

func (c console) checkEnvironments(ctx context.Context, images pipeline.Snapshots, products []string) error {
	lacking := 0
	lacks := func(product, format string, args ...any) {
		lacking++
		c.say("MISSING  %s: %s", product, fmt.Sprintf(format, args...))
	}
	for _, product := range products {
		spec, ok, err := environment.Of(product)
		if err != nil {
			return err
		}
		if !ok {
			c.say("none     %s: no file in definitions/environments, so no run can work there", product)
			continue
		}
		// A run starts what its snapshot names, and the next snapshot what the file names.
		services := slices.Clone(spec.Services)
		before := lacking
		snapshot, err := images.Latest(ctx, spec.Name)
		switch {
		case errors.Is(err, environment.ErrNoSnapshot):
			lacks(product, "the snapshot of %s. Build and ship it: docs/admin/repositories.md", spec.Name)
		case err != nil:
			return err
		}
		for _, service := range snapshot.Specification.Services {
			if !slices.ContainsFunc(services, func(s environment.Service) bool { return s.Image == service.Image }) {
				services = append(services, service)
			}
		}
		missing, err := images.Missing(ctx, services)
		if err != nil {
			return err
		}
		for _, service := range missing {
			lacks(product, "the image of the service %s. Run: pilot ship %s", service.Name, service.Image)
		}
		if lacking == before {
			c.say("ok       %s: the snapshot of %.12s, and the images of %d services", product, snapshot.Commit, len(services))
		}
	}
	if lacking > 0 {
		return fmt.Errorf("%d things are missing on the sandbox server", lacking)
	}
	return nil
}
