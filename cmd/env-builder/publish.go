package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tada/internal/environment"
	"tada/internal/sandbox"
	"tada/internal/sandbox/kubernetes"
)

// publisher reads the registries from variables. SNAPSHOT_LOGIN is a directory
// with the files user and password, as a Secret is mounted.
func publisher(getenv func(string) string) (environment.Publisher, error) {
	login := environment.Login{}
	if dir := getenv("SNAPSHOT_LOGIN"); dir != "" {
		user, err := os.ReadFile(filepath.Join(dir, "user"))
		if err != nil {
			return environment.Publisher{}, err
		}
		password, err := os.ReadFile(filepath.Join(dir, "password"))
		if err != nil {
			return environment.Publisher{}, err
		}
		login = environment.Login{User: strings.TrimSpace(string(user)), Password: strings.TrimSpace(string(password))}
	}
	p := environment.Publisher{
		Snapshots:  environment.Registry{URL: getenv("SNAPSHOT_REGISTRY"), Repository: getenv("SNAPSHOT_REPOSITORY"), Login: login},
		Toolchains: environment.Registry{URL: getenv("TOOLCHAIN_REGISTRY"), Repository: getenv("TOOLCHAIN_REPOSITORY")},
		Agent:      getenv("AGENT_IMAGE"),
	}
	return p, nil
}

// publish builds in sandboxes of Kubernetes. Each name is a repository of its
// own: one that fails does not stop the others, and keeps its snapshot.
func publish(ctx context.Context, getenv func(string) string, names []string) error {
	if len(names) == 0 {
		return errors.New("want one or more names")
	}
	p, err := publisher(getenv)
	if err == nil {
		err = p.Check()
	}
	if err != nil {
		return err
	}
	config, err := kubernetes.FromEnv(getenv)
	if err != nil {
		return err
	}
	provider, err := kubernetes.New(ctx, config)
	if err != nil {
		return err
	}
	// The namespace is for builds alone, and two jobs can run at the same time,
	// so this removes only what is too old.
	if _, err := sandbox.Sweep(ctx, provider, func(string) bool { return true }); err != nil {
		return err
	}
	var token string
	if file := getenv("FIXTURES_TOKEN"); file != "" {
		data, err := os.ReadFile(file) //nolint:gosec // a path of the deployment
		if err != nil {
			return err
		}
		token = strings.TrimSpace(string(data))
	}
	builder := environment.Builder{Provider: provider, Store: p}
	var failed []error
	for _, name := range names {
		if err := publishOne(ctx, builder, p, name, getenv("FIXTURES_URL"), token); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
			failed = append(failed, fmt.Errorf("%s: %w", name, err))
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(failed...)
}

func publishOne(ctx context.Context, builder environment.Builder, p environment.Publisher, name, fixtures, token string) (err error) {
	spec, err := environment.Load(name)
	if err != nil {
		return err
	}
	var address string
	if fixture, ok := strings.CutPrefix(spec.Repository, "fixture:"); ok {
		if fixtures == "" {
			return errors.New("a fixture, and FIXTURES_URL is not set")
		}
		address = strings.TrimSuffix(fixtures, "/") + "/" + fixture + ".git"
	} else {
		token = ""
	}
	dir, err := os.MkdirTemp("", "tada-env-builder-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	source, err := environment.FetchWithToken(ctx, dir, spec, address, token)
	if err != nil {
		return err
	}
	tip, err := source.Commit(ctx, "")
	if err != nil {
		return err
	}
	if current, same, err := p.Current(ctx, spec, tip); err != nil {
		return err
	} else if same {
		fmt.Fprintf(os.Stderr, "%s: the newest snapshot is that of %s already: %s\n", name, tip, current.Image)
		return nil
	}
	started := time.Now()
	snapshot, err := builder.Build(ctx, spec, source, "")
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s: published %s at %s in %s\n", name, snapshot.Image, snapshot.Commit, time.Since(started).Round(time.Second))
	fmt.Println(snapshot.Image)
	return nil
}

func withdraw(ctx context.Context, getenv func(string) string, image string) error {
	p, err := publisher(getenv)
	if err == nil {
		err = p.Snapshots.Check()
	}
	if err == nil && p.Snapshots.Login.User == "" {
		err = errors.New("SNAPSHOT_LOGIN is not set")
	}
	if err != nil {
		return err
	}
	newest, err := p.Withdraw(ctx, image)
	if errors.Is(err, environment.ErrNoSnapshot) {
		fmt.Fprintf(os.Stderr, "withdrew %s; there is no other, so runs find none until the job builds one\n", image)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "withdrew %s; the newest is now %s, of %s\n", image, newest.Image, newest.Commit)
	return nil
}
