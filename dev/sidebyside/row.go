// Package sidebyside is the prototype of TASK-30.1: several changes of tada
// (Think, Architect, Develop, Assure) are open on the product at the same time,
// each made on its main alone. Nothing in use imports it, and the promotion in
// internal/promotion does not know it. README.md has the results.
package sidebyside

import (
	"context"
	"slices"
	"strings"

	"tada/internal/gitclone"
)

// Change is an open pull request.
type Change struct {
	ID   string
	Head string // the tip of its branch on the product, with the commits of people
}

// Step is a change brought up to date with a main. The first step of a row is
// for the main of today. The others are for the main that is foreseen after the
// merges before them, so their commits are never pushed to a pull request: only
// their trees count, and a later step for the real main has the same tree.
type Step struct {
	Change
	Commit string // Head itself if it contains the main already
	Tree   string
}

// Left is a change that has no place in the row. Its branch stays as it is.
type Left struct {
	Change
	Files []string // in conflict with the main or with a change before it; empty if the tree was refused
}

// Row puts changes in a row on top of main, each on the result of the one
// before. A change that conflicts there, or whose tree is refused, is left out,
// and the others go on. It publishes nothing. The same input gives the same
// commits.
func Row(ctx context.Context, git *gitclone.Clone, main string, changes []Change, refused func(tree string) bool) ([]Step, []Left, error) {
	var row []Step
	var left []Left
	for _, change := range changes {
		step, files, err := bring(ctx, git, main, change)
		switch {
		case err != nil:
			return nil, nil, err
		case len(files) > 0 || refused(step.Tree):
			left = append(left, Left{Change: change, Files: files})
			continue
		}
		row = append(row, step)
		main = step.Commit
	}
	return row, left, nil
}

// bring merges main into a change. The commit has the old head as its first
// parent, so an ordinary push publishes it, and nothing of the branch is lost.
func bring(ctx context.Context, git *gitclone.Clone, main string, change Change) (Step, []string, error) {
	head, err := git.Read(ctx, change.Head)
	if err != nil {
		return Step{}, nil, err
	}
	if current, err := git.IsAncestor(ctx, main, change.Head); err != nil {
		return Step{}, nil, err
	} else if current {
		return Step{Change: change, Commit: head.Hash, Tree: head.Tree}, nil, nil
	}
	base, err := git.Run(ctx, "merge-base", main, change.Head)
	if err != nil {
		return Step{}, nil, err
	}
	tree, files, err := git.Merge(ctx, strings.TrimSpace(base), main, change.Head)
	if err != nil || len(files) > 0 {
		return Step{}, slices.Compact(files), err
	}
	below, err := git.Read(ctx, main)
	if err != nil {
		return Step{}, nil, err
	}
	commit, err := git.Write(ctx, tree, "Bring "+change.ID+" up to date with main", below.Date, below.Date, change.Head, main)
	return Step{Change: change, Commit: commit, Tree: tree}, nil, err
}

// Update publishes a step on the branch of its pull request. It never forces:
// if somebody pushed there meanwhile, it returns gitclone.ErrMoved, and the row
// has to be made again with their commit.
func Update(ctx context.Context, git *gitclone.Clone, branch gitclone.Remote, step Step) error {
	return git.Push(ctx, branch, step.Commit)
}

// Candidate makes the next commit of the branch candidate: the main that is
// presumed if everything in the row gets merged. It is calculated anew each
// time, also when a change was rejected or amended, and nothing is reverted.
// The old candidate is the first parent, so an ordinary push publishes it. For
// the first one, old is empty. It returns old if nothing changed.
func Candidate(ctx context.Context, git *gitclone.Clone, old, main string, row []Step) (string, error) {
	tip, names := main, []string{"main"}
	for _, step := range row {
		tip = step.Commit
		names = append(names, step.ID)
	}
	last, err := git.Read(ctx, tip)
	if err != nil {
		return "", err
	}
	parents := []string{tip}
	if old != "" {
		current, err := git.IsAncestor(ctx, tip, old)
		if err != nil {
			return "", err
		}
		before, err := git.Read(ctx, old)
		if err != nil {
			return "", err
		}
		if current && before.Tree == last.Tree {
			return old, nil
		}
		parents = []string{old, tip}
	}
	return git.Write(ctx, last.Tree, "Candidate: "+strings.Join(names, ", "), last.Date, last.Date, parents...)
}
