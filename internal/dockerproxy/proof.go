package dockerproxy

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"tada/internal/sandbox/docker"
)

// Proof is what deploy/pilot/proof.sh leaves on a server that has passed the
// proof of ADR-0005: the time, the release of the kernel, and the sha256 of the
// files on which the isolation depends. The set-up, a deployment and an open way
// to the internet delete it.
type Proof struct {
	Record string
	Files  []string // must be in the record as they are now
	Kernel string   // the file with the release of the running kernel
}

// NewProof returns the proof of a server that deploy/pilot has set up. proof.sh
// writes the same files.
func NewProof(record string) *Proof {
	return &Proof{
		Record: record, Kernel: "/proc/sys/kernel/osrelease",
		Files: []string{"/etc/tada/firewall.nft", "/etc/docker/daemon.json", "/etc/tada/images.env"},
	}
}

// check fails unless the server has passed and is still the same. It reads
// everything again each time, so that a change counts at once.
func (p *Proof) check() error {
	record, err := os.ReadFile(p.Record)
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("there is no record of it")
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(record), "\n")
	if !strings.HasPrefix(lines[0], "passed ") {
		return errors.New("the record does not say that it passed")
	}
	kernel, err := os.ReadFile(p.Kernel)
	if err != nil {
		return err
	}
	if !slices.Contains(lines, "kernel "+strings.TrimSpace(string(kernel))) {
		return errors.New("it had another kernel")
	}
	for _, file := range p.Files {
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		// As sha256sum writes it.
		if !slices.Contains(lines, fmt.Sprintf("%x  %s", sha256.Sum256(content), file)) {
			return fmt.Errorf("%s has changed", file)
		}
	}
	return nil
}

// proven refuses new sandboxes on a server without a proof that fits.
func (p *Proxy) proven() error {
	if p.Proof == nil {
		return nil
	}
	if err := p.Proof.check(); err != nil {
		return refuse("%s: %s; run pilot proof", docker.Unproven, err)
	}
	return nil
}
