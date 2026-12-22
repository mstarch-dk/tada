// Command protection compares the rules on staging's Forgejo and on GitHub with
// the list of protected paths, and sets them (internal/protection). It is a tool
// for a person and for a timer, not a service.
//
//	protection check [-metrics <file>|-] [-forgejo-all | <repository on Forgejo> ...]
//	protection apply-forgejo <repository on Forgejo>
//	protection apply-github <product>
//	protection codeowners <product>
//
// FORGEJO_URL and FORGEJO_TOKEN, of an administrator, are for the repositories on
// Forgejo. FORGEJO_OWNER is the user there who approves definitions, needed when
// there is a repository platform-config. GITHUB_TOKEN is optional for check, see internal/protection/README.md.
// The timer on the pilot runs `check -forgejo-all -metrics -`: the metrics go to
// standard output, and what differs to standard error.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	protectedpaths "tada/definitions/protected-paths"
	"tada/internal/protection"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "protection:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, out, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("want check, apply-forgejo, apply-github or codeowners")
	}
	products, err := protection.Products()
	if err != nil {
		return err
	}
	forgejo := protection.Forgejo{URL: getenv("FORGEJO_URL"), Token: getenv("FORGEJO_TOKEN"), Owner: getenv("FORGEJO_OWNER")}
	github := protection.GitHub{API: cmp.Or(getenv("GITHUB_API_URL"), "https://api.github.com"), Token: getenv("GITHUB_TOKEN")}
	if args[0] == "check" {
		flags := flag.NewFlagSet("check", flag.ContinueOnError)
		metrics := flags.String("metrics", "", "write the result to this file for Prometheus, or with - to standard output")
		everything := flags.Bool("forgejo-all", false, "check every repository on Forgejo")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		staging := flags.Args()
		if *everything {
			if len(staging) > 0 {
				return errors.New("-forgejo-all or repositories, not both")
			}
			var err error
			if staging, err = forgejo.Repositories(ctx); err != nil {
				return err
			}
		}
		report := out
		if *metrics == "-" {
			report = stderr
		}
		return check(ctx, forgejo, github, products, staging, *metrics, out, report)
	}
	if len(args) != 2 {
		return fmt.Errorf("%s wants one repository", args[0])
	}
	if args[0] == "apply-forgejo" {
		return forgejo.Apply(ctx, args[1])
	}
	at := slices.IndexFunc(products, func(p protection.Product) bool { return p.Name == args[1] })
	if at < 0 {
		return fmt.Errorf("there is no definitions/products/%s.yaml", args[1])
	}
	switch args[0] {
	case "apply-github":
		return github.Apply(ctx, products[at])
	case "codeowners":
		_, err := io.WriteString(out, protectedpaths.Codeowners(products[at].Name, products[at].Owner))
		return err
	}
	return fmt.Errorf("unknown command %s", args[0])
}

// check looks at everything, also after an error. It writes metrics only when it
// could see everything: a missing file raises an alert of its own.
func check(ctx context.Context, forgejo protection.Forgejo, github protection.GitHub, products []protection.Product, staging []string, metrics string, out, report io.Writer) error {
	var (
		differences []protection.Difference
		failed      error
		text        strings.Builder
	)
	for _, repository := range staging {
		found, err := forgejo.Check(ctx, repository)
		differences = append(differences, found...)
		failed = errors.Join(failed, err)
	}
	text.WriteString("# TYPE tada_ruleset_changed_seconds gauge\n")
	for _, product := range products {
		state, err := github.Check(ctx, product)
		differences = append(differences, state.Differences...)
		failed = errors.Join(failed, err)
		switch {
		case state.Hidden && github.Token != "":
			// The token of the timer is there to see them.
			differences = append(differences, protection.Difference{Host: "github", Repository: product.Repository, What: "the token may not see who has an exception"})
		case state.Hidden:
			_, _ = fmt.Fprintf(report, "github %s: this login may not see who has an exception\n", product.Repository)
		}
		for name, at := range state.Changed {
			fmt.Fprintf(&text, "tada_ruleset_changed_seconds{repository=%q,ruleset=%q} %d\n", product.Repository, name, at.Unix())
		}
	}
	text.WriteString("# TYPE tada_protection_differs gauge\n")
	for _, d := range differences {
		_, _ = fmt.Fprintln(report, d)
		fmt.Fprintf(&text, "tada_protection_differs{host=%q,repository=%q,what=%q} 1\n", d.Host, d.Repository, d.What)
	}
	fmt.Fprintf(&text, "# TYPE tada_protection_checked_seconds gauge\ntada_protection_checked_seconds %d\n", time.Now().Unix())
	if failed != nil {
		return failed
	}
	if metrics == "-" {
		_, err := io.WriteString(out, text.String())
		return err
	}
	if metrics != "" {
		// In one step, because the node exporter can read at any time. Differences
		// are not an error here: the metric raises the alert.
		if err := os.WriteFile(metrics+".new", []byte(text.String()), 0o644); err != nil { //nolint:gosec // everybody may read metrics
			return err
		}
		return os.Rename(metrics+".new", metrics)
	}
	if len(differences) > 0 {
		return fmt.Errorf("%d differences", len(differences))
	}
	_, _ = fmt.Fprintf(out, "The rules are those of the list: %d on Forgejo, %d on GitHub.\n", len(staging), len(products))
	return nil
}
