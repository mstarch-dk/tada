// Package producthost is what tada needs from the git host of a product: where
// runs start, and where finished work goes as a pull request. Each host has a
// provider in a package below this one, and the list of them is in producthosts.
// The core names no host: producthosts.TestCore.
//
// Only integrations opens a provider, because it writes and holds a credential.
// Staging is no product host: that is internal/protection and internal/runcreds.
package producthost

import (
	"context"
	"errors"
	"time"

	"tada/internal/gitclone"
	"tada/internal/pg"
	"tada/internal/untrusted"
)

// Provider is a kind of host that tada knows.
type Provider struct {
	Name string // in the configuration
	// Words that only this provider may use, in lower case: TestCore.
	Words []string
}

// Host is the contract of a provider. A repository has the name that the host gives
// it. What people wrote comes back as it is, and whoever calls decides what counts.
//
// No provider may have a way to merge, to approve, or to let the host merge by
// itself: TestWrites and promotion.TestNothingMerges.
type Host interface {
	// Title is what people call the host.
	Title() string
	// Address is what comes before the name of a repository, for git.
	Address() string

	// Ready says why the credential does not work at all.
	Ready(ctx context.Context) error
	// Check says why tada cannot work on a repository now. It changes nothing.
	Check(ctx context.Context, repository string) error
	// Conditions says what the host enforces for this repository now, and what the
	// account of tada could do there. Conditions.Judge decides what that means. The
	// clone is for what main has.
	Conditions(ctx context.Context, repository string, clone *gitclone.Clone) (Conditions, error)

	// Remote is a branch of a product, with the credential in it.
	Remote(ctx context.Context, repository, branch string) (gitclone.Remote, error)

	// Pull returns one pull request.
	Pull(ctx context.Context, repository string, number int32) (Pull, error)
	// FindPull returns the newest pull request from a branch of the repository
	// itself, or nil. It is for a service that stopped before it stored the number.
	FindPull(ctx context.Context, repository, branch string) (*Pull, error)
	// OpenPull opens a pull request to main, or a draft of one. If there can be no
	// draft, the error is ErrNoDrafts.
	OpenPull(ctx context.Context, repository, branch, title, body string, draft bool) (Pull, error)
	// ClosePull closes a pull request and says why in its text.
	ClosePull(ctx context.Context, repository string, pull Pull, why string) error
	// PullAddress is where a person sees a pull request.
	PullAddress(repository string, number int32) string
	// MergedPulls returns the pull requests to main that were merged and changed
	// after since, newest first. It reads at most pages of 50.
	MergedPulls(ctx context.Context, repository string, since time.Time, pages int) ([]Pull, error)
	// PullCommits returns the commits of a pull request, in the order of the host:
	// from the oldest or from the newest.
	PullCommits(ctx context.Context, repository string, number int32) ([]PullCommit, error)

	// CanWrite says whether a person may push to the repository now.
	CanWrite(ctx context.Context, repository, login string) (bool, error)
	// ValidLogin says whether a name can be that of an account.
	ValidLogin(login string) bool

	// Remarks returns everything that is written on a pull request, except its own text.
	Remarks(ctx context.Context, repository string, pull Pull) ([]Remark, error)
	// Comment writes on a pull request, unless a program has written a comment that
	// begins with this mark already. A person who copies the mark changes nothing.
	Comment(ctx context.Context, repository string, pull Pull, mark, text string) error

	// ReadsChecks returns ErrNoChecks if tada may not read what CI says.
	ReadsChecks(ctx context.Context, repository string) error
	// Checks returns what CI says about a commit, or ErrNoChecks.
	Checks(ctx context.Context, repository, commit string) ([]Check, error)
	// Why returns what the host knows about a failed check.
	Why(ctx context.Context, repository string, check Check) string

	// PullMark stands before the number of a pull request in a text, such as #.
	PullMark() string
	// Reverts returns the pull requests of the repository that a text says it
	// reverts, in the words of the button of the host.
	Reverts(text, repository string) []int32
}

// Signer is a host that signs commits which tada makes through its API. With any
// other, the commits of tada stay as git pushed them.
type Signer interface {
	// Sign lets the host make a commit like this one, which it signs. The tree must
	// be there already.
	Sign(ctx context.Context, repository string, commit gitclone.Commit) (string, error)
	// SetBranch makes a branch point to a commit that the host has, whatever it had
	// before. Only before the pull request is open: afterwards, people push there too.
	SetBranch(ctx context.Context, repository, branch, commit string) error
	// MoveBranch puts a commit that the host has on top of a branch. It never forces:
	// if somebody pushed meanwhile, the error is gitclone.ErrMoved.
	MoveBranch(ctx context.Context, repository, branch, commit string) error
}

// User is who wrote something.
type User struct {
	Login string
	Bot   bool // as far as the host says it
}

// The states of a pull request. A host can have said something else.
const (
	Open   = "open"
	Closed = "closed"
)

// Pull is a pull request.
type Pull struct {
	Number      int32
	State       string
	Draft       bool
	Merged      bool
	MergedAt    *time.Time
	MergeCommit string
	Body        string
	UpdatedAt   time.Time
	Author      User
	Branch      string
	Head        string // the last commit of the branch
	Base        string // the branch that it goes to
}

// PullCommit is a commit of a pull request, as it was before the merge.
type PullCommit struct {
	Message  string
	Authored time.Time
	Parents  int
}

// The kinds of remarks, as pull_feedback stores them.
const (
	KindComment = "comment"
	KindLine    = "line"
	KindReview  = "review"
)

// Remark is a comment, a comment on a line, or the text of a review.
type Remark struct {
	Kind, ID string
	Author   User
	// ByProgram: no person wrote it.
	ByProgram bool
	About     string // the file and the line
	Text      string
	At        time.Time
}

// Check is what one part of CI says about a commit.
type Check struct {
	Name          string
	Ended, Failed bool
	At            time.Time
	Text          string // what it says itself
	// Source is for Why of the same provider.
	Source any
}

// Conditions is what a repository has now (ADR-0040, ADR-0054).
type Conditions struct {
	Private bool
	// RulesChanged is when somebody last changed the rules, or zero.
	RulesChanged time.Time
	// Findings are about the abilities. One that is not here is not checked.
	Findings []Finding
	// NoProduct says why nothing here is a product that needs the hard minimum: the
	// host is only for development and tests. Every change then needs an approval.
	// Empty for each real host.
	NoProduct string
}

var (
	// ErrNoDrafts means that there can be no drafts in this repository. The provider
	// puts the name of the host before it.
	ErrNoDrafts = errors.New("does not allow drafts in this repository")
	// ErrNoChecks means that tada may not read what CI says, so it answers only
	// comments. The provider says who may not, and what is missing.
	ErrNoChecks = errors.New("may not read checks")
)

// StatusError is an answer of a host that is not a success.
type StatusError struct {
	Status int
	// Text can have words of the host, which are not for everybody.
	Text string
}

func (e *StatusError) Error() string { return e.Text }

// Short cuts a text of a host, and takes out what the database refuses.
func Short(text string, most int) string { return untrusted.Shorten(pg.Clean(text), most) }
