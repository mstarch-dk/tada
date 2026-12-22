package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	sbomDir      = "sbom"
	acceptedFile = "deploy/accepted-vulnerabilities.txt"
	platform     = "linux/amd64" // of the pilot servers
	webLock      = "web/package-lock.json"

	// Roles of an image. They decide which findings fail the scan.
	roleOwn      = "own" // built from this repository
	rolePlatform = "platform"
	roleSandbox  = "sandbox"
)

// scan fails on a vulnerability that somebody has to act on.
func scan(ctx context.Context, now time.Time) error {
	content, err := os.ReadFile(acceptedFile)
	if err != nil {
		return err
	}
	accepted, err := parseAccepted(string(content), now)
	if err != nil {
		return fmt.Errorf("%s: %w", acceptedFile, err)
	}

	fmt.Println("Modules, with govulncheck")
	failed := scanModules(ctx, ".", os.Stdout)
	sboms, err := writeSBOMs(ctx)
	if err != nil {
		return errors.Join(failed, err)
	}

	fmt.Println("\nImages and the packages of web/, with grype")
	used := map[acceptance]bool{}
	for _, s := range sboms {
		findings, err := scanSBOM(ctx, s.file)
		if err != nil {
			return errors.Join(failed, err)
		}
		urgent, rest := triage(s, findings, accepted, used)
		fmt.Printf("%-4s  %s (%s): %s\n", map[bool]string{true: "ok", false: "FAIL"}[len(urgent) == 0], s.name, s.role, rest)
		for _, f := range urgent {
			fmt.Printf("      %s\n", f)
		}
		if len(urgent) > 0 {
			failed = errors.Join(failed, fmt.Errorf("%s has %d findings to act on", s.name, len(urgent)))
		}
	}
	for _, a := range accepted {
		if !used[a] {
			fmt.Printf("note: %s for %s is accepted but was not found; remove the line\n", a.id, a.name)
		}
	}
	return failed
}

// scanModules checks the modules of a directory. It reports only what the code
// can reach, and the standard library of the Go version in use.
func scanModules(ctx context.Context, dir string, report io.Writer) error {
	cmd := exec.CommandContext(ctx, tool("govulncheck"), "./...")
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, report, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("govulncheck: %w", err)
	}
	return nil
}

// sbom is the list of contents of one image.
type sbom struct {
	name, role, file string
}

// writeSBOMs writes an SBOM for each image of the pilot, tada's own included.
// One of a pinned image is written once, because its contents cannot change.
func writeSBOMs(ctx context.Context) ([]sbom, error) {
	content, err := os.ReadFile(pilotList)
	if err != nil {
		return nil, err
	}
	list, err := pilotImages(string(content))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pilotList, err)
	}
	if err := os.MkdirAll(sbomDir, 0o755); err != nil {
		return nil, err
	}

	fmt.Printf("\nSBOMs in %s/, with syft\n", sbomDir)
	var sboms []sbom
	for name, options := range map[string][]string{"tada": nil, "tada-worker": {"--target", "worker"}} {
		own := name + ":supply-chain"
		args := append([]string{"build", "--quiet", "--platform", platform, "--file", "deploy/Dockerfile", "--tag", own}, options...)
		if _, err := output(ctx, "docker", append(args, ".")...); err != nil {
			return nil, err
		}
		id, err := output(ctx, "docker", "image", "inspect", "--format", "{{.Id}}", own)
		if err != nil {
			return nil, err
		}
		s := sbom{name, roleOwn, sbomFile(name, strings.TrimSpace(id))}
		if err := writeSBOM(ctx, "docker:"+own, s.file); err != nil {
			return nil, err
		}
		sboms = append(sboms, s)
	}
	packages, err := webSBOM(ctx)
	if err != nil {
		return nil, err
	}
	sboms = append(sboms, packages)
	for _, image := range list {
		name, _, digest, ok := split(image.image)
		if !ok {
			return nil, fmt.Errorf("%s:%d: %s is not pinned", pilotList, image.line, image.image)
		}
		s := sbom{name, image.role, sbomFile(name, digest)}
		if err := writeSBOM(ctx, "registry:"+name+"@"+digest, s.file); err != nil {
			return nil, err
		}
		sboms = append(sboms, s)
	}
	return sboms, nil
}

// webSBOM lists the npm packages of web/. The image does not show them, because
// the build puts them all into one script. Those that only build it count too:
// they run where the image is made.
func webSBOM(ctx context.Context) (sbom, error) {
	content, err := os.ReadFile(webLock)
	if err != nil {
		return sbom{}, err
	}
	s := sbom{"web", roleOwn, sbomFile("web", fmt.Sprintf("%x", sha256.Sum256(content)))}
	return s, writeSBOM(ctx, "file:"+webLock, s.file)
}

// sbomFile names the file after the contents of the image, so that the SBOM of
// a running container can be found: by the digest that it was started with, or
// for tada's own image by the image ID, because it has no digest before a push.
func sbomFile(name, digest string) string {
	return filepath.Join(sbomDir, strings.ReplaceAll(name, "/", "_")+"-"+strings.TrimPrefix(digest, "sha256:")+".spdx.json")
}

func writeSBOM(ctx context.Context, source, file string) error {
	if _, err := os.Stat(file); err == nil {
		fmt.Println("ok    " + file)
		return nil
	}
	part := file + ".part" // an interrupted run must not leave half an SBOM
	// syft unpacks the image, some of which are larger than a /tmp in memory.
	unpacked, err := filepath.Abs(file + ".tmp")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(unpacked, 0o755); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(unpacked) }()
	args := []string{"TMPDIR=" + unpacked, "SYFT_JAVASCRIPT_INCLUDE_DEV_DEPENDENCIES=true", tool("syft"), "scan", "--output", "spdx-json=" + part, source}
	if !strings.HasPrefix(source, "file:") { // syft refuses it for a file
		args = append(args, "--platform", platform)
	}
	_, err = output(ctx, "env", args...)
	if err != nil {
		return errors.Join(err, os.RemoveAll(part))
	}
	fmt.Println("new   " + file)
	return os.Rename(part, file)
}

// finding is one known vulnerability in one package of an image.
type finding struct {
	id       string
	aliases  []string
	severity string
	pkg      string
	version  string
	fix      string // empty when there is no fixed version
	known    bool   // known to be exploited, from CISA's list
}

func (f finding) String() string {
	text := fmt.Sprintf("%s %s %s %s", f.id, strings.ToLower(f.severity), f.pkg, f.version)
	if f.fix != "" {
		text += ", fixed in " + f.fix
	}
	if f.known {
		text += ", KNOWN TO BE EXPLOITED"
	}
	return text
}

func scanSBOM(ctx context.Context, file string) ([]finding, error) {
	out, err := output(ctx, tool("grype"), "--quiet", "--output", "json", "sbom:"+file)
	if err != nil {
		return nil, err
	}
	return parseGrype(out)
}

func parseGrype(out string) ([]finding, error) {
	type related struct {
		ID             string `json:"id"`
		KnownExploited []any  `json:"knownExploited"`
	}
	var report struct {
		Matches []struct {
			Vulnerability struct {
				related
				Severity string `json:"severity"`
				Fix      struct {
					State    string   `json:"state"`
					Versions []string `json:"versions"`
				} `json:"fix"`
			} `json:"vulnerability"`
			Related  []related `json:"relatedVulnerabilities"`
			Artifact struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"artifact"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		return nil, fmt.Errorf("grype: %w", err)
	}
	if report.Matches == nil {
		return nil, errors.New("grype: the report has no list of matches")
	}
	var findings []finding
	for _, m := range report.Matches {
		f := finding{
			id: m.Vulnerability.ID, severity: m.Vulnerability.Severity,
			pkg: m.Artifact.Name, version: m.Artifact.Version,
			known: len(m.Vulnerability.KnownExploited) > 0,
		}
		for _, r := range m.Related {
			f.aliases = append(f.aliases, r.ID)
			f.known = f.known || len(r.KnownExploited) > 0
		}
		if m.Vulnerability.Fix.State == "fixed" {
			f.fix = cmp.Or(strings.Join(m.Vulnerability.Fix.Versions, " or "), "a later version")
		}
		// Two programs in one image can contain the same module.
		if !slices.ContainsFunc(findings, func(o finding) bool { return o.String() == f.String() }) {
			findings = append(findings, f)
		}
	}
	return findings, nil
}

// actOn says whether a finding fails the scan.
func actOn(role string, f finding) bool {
	switch {
	case f.known:
		return true
	case role == roleOwn:
		return f.fix != "" // an update of our own is enough
	case role == rolePlatform:
		return f.severity == "Critical" && f.fix != ""
	}
	return false // a sandbox runs untrusted code anyway
}

// triage returns the findings to act on, and a summary of all others.
func triage(s sbom, findings []finding, accepted []acceptance, used map[acceptance]bool) ([]finding, string) {
	var urgent []finding
	acceptedCount, count := 0, map[string]int{}
	for _, f := range findings {
		if !actOn(s.role, f) {
			count[f.severity]++
			continue
		}
		i := slices.IndexFunc(accepted, func(a acceptance) bool {
			return a.name == s.name && (a.id == f.id || slices.Contains(f.aliases, a.id))
		})
		if i < 0 {
			urgent = append(urgent, f)
			continue
		}
		used[accepted[i]] = true
		acceptedCount++
	}
	return urgent, fmt.Sprintf("%d to act on, %d accepted; not urgent: %d critical, %d high, %d medium, %d others",
		len(urgent), acceptedCount, count["Critical"], count["High"], count["Medium"],
		len(findings)-len(urgent)-acceptedCount-count["Critical"]-count["High"]-count["Medium"])
}

// acceptance is the owner's decision to live with a finding until a date.
type acceptance struct {
	id, name string
}

// longestAcceptance makes somebody look at each accepted finding again.
const longestAcceptance = 92 * 24 * time.Hour

func parseAccepted(content string, now time.Time) ([]acceptance, error) {
	var list []acceptance
	for i, line := range strings.Split(content, "\n") {
		entry, reason, _ := strings.Cut(line, "#")
		fields := strings.Fields(entry)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 3 || strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("line %d: want \"id image until # reason\"", i+1)
		}
		until, err := time.ParseInLocation(time.DateOnly, fields[2], now.Location())
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		if until.Sub(now) > longestAcceptance {
			return nil, fmt.Errorf("line %d: %s is more than three months ahead", i+1, fields[2])
		}
		if now.Before(until.AddDate(0, 0, 1)) {
			list = append(list, acceptance{fields[0], fields[1]})
		}
	}
	return list, nil
}
