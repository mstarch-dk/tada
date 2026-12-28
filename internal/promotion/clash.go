package promotion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	protectedpaths "tada/definitions/protected-paths"
	"tada/internal/gitclone"
	"tada/internal/untrusted"
)

// Clash is a pull request that does not fit together with main. Without Files, it
// does.
type Clash struct {
	// Tree has the marks of git in the files.
	Tree  string
	Files []string
	// Hopeless says why no agent may try it, or nothing.
	Hopeless string
}

// Meet merges the end of a pull request into main. Both are full hashes, because
// git writes them into its marks, and Marked looks for them there.
func Meet(ctx context.Context, clone *gitclone.Clone, product, main, head string) (Clash, error) {
	if within, err := clone.IsAncestor(ctx, main, head); err != nil || within {
		return Clash{}, err
	}
	base, err := clone.Run(ctx, "merge-base", main, head)
	if failed, ok := errors.AsType[*gitclone.Error](err); ok && failed.Code == 1 {
		return Clash{}, nil // nothing in common, which the row says
	}
	if err != nil {
		return Clash{}, err
	}
	tree, files, err := clone.Merge(ctx, strings.TrimSpace(base), main, head)
	if err != nil || len(files) == 0 {
		return Clash{}, err
	}
	slices.Sort(files)
	clash := Clash{Tree: tree, Files: slices.Compact(files)}
	marked, err := labelled(ctx, clone, tree, main, head)
	if err != nil {
		return Clash{}, err
	}
	_, name, _ := strings.Cut(product, "/")
	patterns := protectedpaths.For(name)
	for _, file := range clash.Files {
		switch {
		case slices.ContainsFunc(patterns, func(p string) bool { return protectedpaths.Match(p, file) }):
			clash.Hopeless = fmt.Sprintf("no agent may change %s", quoted(file))
		case !slices.Contains(marked, file): // git keeps one side and says nothing in the file
			clash.Hopeless = fmt.Sprintf("git cannot show both sides of %s, because it is not text, or one side deleted or moved it", quoted(file))
		default:
			continue
		}
		break
	}
	return clash, nil
}

// Marked returns the files in which a mark of git is left, after somebody has
// repaired the conflict between main and head.
func Marked(ctx context.Context, clone *gitclone.Clone, tree, main, head string, files []string) ([]string, error) {
	left, err := labelled(ctx, clone, tree, main, head)
	if err != nil {
		return nil, err
	}
	// The line in the middle has no label, and can be a heading in a text.
	const middle = "^=======\r?$"
	now, err := grep(ctx, clone, tree, files, "-E", "-e", middle)
	if err != nil {
		return nil, err
	}
	for _, side := range []string{main, head} {
		before, err := grep(ctx, clone, side, files, "-E", "-e", middle)
		if err != nil {
			return nil, err
		}
		now = slices.DeleteFunc(now, func(file string) bool { return slices.Contains(before, file) })
	}
	left = append(left, now...)
	slices.Sort(left)
	return slices.Compact(left), nil
}

// labelled returns all the files with a mark that names one of the two commits.
func labelled(ctx context.Context, clone *gitclone.Clone, tree, main, head string) ([]string, error) {
	return grep(ctx, clone, tree, nil, "-F", "-e", "<<<<<<< "+main, "-e", ">>>>>>> "+head)
}

func grep(ctx context.Context, clone *gitclone.Clone, tree string, files []string, how ...string) ([]string, error) {
	args := append([]string{"grep", "-l", "-z", "-a", "--full-name"}, how...)
	args = append(args, tree, "--")
	for _, file := range files {
		args = append(args, ":(top,literal)"+file)
	}
	out, err := clone.Run(ctx, args...)
	if failed, ok := errors.AsType[*gitclone.Error](err); ok && failed.Code == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var found []string
	for line := range strings.SplitSeq(strings.Trim(out, "\x00"), "\x00") {
		found = append(found, strings.TrimPrefix(line, tree+":"))
	}
	return found, nil
}

// quoted is the name of a file as code in a comment on GitHub. It is from the
// repository, so it cannot be trusted.
func quoted(file string) string {
	name := strings.Join(strings.Fields(untrusted.Reveal(strings.ToValidUTF8(file, "?"))), " ")
	return "`" + strings.ReplaceAll(shorten(name, 200), "`", "'") + "`"
}

func allQuoted(files []string) string {
	const most = 20
	var names []string
	for _, file := range files[:min(len(files), most)] {
		names = append(names, quoted(file))
	}
	if more := len(files) - most; more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	return strings.Join(names, ", ")
}
