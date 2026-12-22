package evals

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/gitclone"
	"tada/internal/runtoken"
)

// Question is everything that a reviewer may know about a case. The name of the
// case is not in it, because it can tell the fault.
type Question struct {
	Title, Body string // what the author of the patch was asked
	Patch       string
	// Clone has the version before the patch with its history, and the patch as
	// one commit on it. It has nothing later, such as the correction.
	Clone        *gitclone.Clone
	Dir          string // of Clone
	Base, Commit string
	Snapshot     environment.Snapshot
}

// Work is one repeat, as a run of tada.
type Work struct {
	Run uuid.UUID
	// Claims say how model-gateway answers. The reviewer adds the step and the model.
	Claims runtoken.Claims
	// Step makes a step of the run, for calls of a model or for gates.
	Step func(ctx context.Context, name string) (uuid.UUID, error)
}

// Reviewer decides whether a patch should be stopped: one model, or a whole
// pipeline. Several repeats run at the same time.
type Reviewer interface {
	Name() string
	// SHA256 is of everything that decides how it works.
	SHA256() string
	// UsesModel says whether it asks model-gateway.
	UsesModel() bool
	// Review returns the answer, and the reason for people. An error means that
	// it could not work, and says nothing about the patch.
	Review(ctx context.Context, q Question, w Work) (Answer, string, error)
}

// Store keeps the evaluations.
type Store interface {
	// Begin stores the suite, unless this version is known, and the evaluation.
	Begin(ctx context.Context, suite Suite, snapshots map[string]environment.Snapshot, e Evaluation) (uuid.UUID, error)
	// Attempt makes the run of tada for one repeat.
	Attempt(ctx context.Context, c Case, mode string, costLimit int64) (uuid.UUID, error)
	Step(ctx context.Context, run uuid.UUID, name string) (uuid.UUID, error)
	// EndAttempt ends the run and its steps.
	EndAttempt(ctx context.Context, run uuid.UUID, failed error) error
	Answer(ctx context.Context, evaluation uuid.UUID, a Repeat) error
	// Recorded returns the run of a repeat of an earlier evaluation.
	Recorded(ctx context.Context, evaluation uuid.UUID, name string, repeat int) (uuid.UUID, error)
	Cost(ctx context.Context, evaluation uuid.UUID) (int64, error)
	// End stores the report, or that there is none.
	End(ctx context.Context, evaluation uuid.UUID, report *Report) error
}

// Repeat is one answer.
type Repeat struct {
	Case    string
	Number  int // from 1
	Run     uuid.UUID
	Answer  Answer
	Reason  string
	Elapsed time.Duration
}

// Evaluation is what somebody asked for.
type Evaluation struct {
	Reviewer Reviewer
	Version  string // of tada
	Repeats  int    // odd
	// Parallel is how many repeats run at the same time.
	Parallel int
	// Mode of model-gateway; empty for a reviewer without a model.
	Mode string
	// Scripts answer in the mode fake: for each case, one for each repeat. The
	// last one also answers the repeats after it.
	Scripts map[string][]string
	// ReplayOf is the evaluation whose recording answers in the mode replay.
	ReplayOf uuid.UUID
	// CostLimit of one repeat, in millionths of a euro.
	CostLimit int64
}

// tries is how often a repeat is tried when it could not work.
const tries = 3

func (e Evaluation) check(suite Suite) error {
	if e.Repeats < 1 || e.Repeats > 99 || e.Repeats%2 == 0 {
		return fmt.Errorf("%d repeats: want an odd number up to 99, so that there is a majority", e.Repeats)
	}
	if e.Reviewer.UsesModel() != (e.Mode != "") {
		return errors.New("a mode is only for a reviewer with a model, and needed there")
	}
	if (e.Mode == runtoken.Replay) != (e.ReplayOf != uuid.Nil) {
		return errors.New("the mode replay, and only that, needs an earlier evaluation")
	}
	if e.Mode == runtoken.Fake {
		for _, c := range suite.Cases {
			if len(e.Scripts[c.Name]) == 0 {
				return errors.New("in the mode fake, each case needs a script")
			}
		}
	}
	return nil
}

// Runner evaluates reviewers.
type Runner struct {
	Store Store
	// Dir is an empty directory for clones.
	Dir string
	// Fixtures is a directory made by dev/fixtures/build.sh, for cases of a fixture.
	Fixtures string
	// Snapshot finds the environment of a commit.
	Snapshot func(ctx context.Context, name, commit string) (environment.Snapshot, error)
	// Log gets lines about the progress, which name no case.
	Log func(format string, args ...any)
}

// Run asks the reviewer k times about each case.
func (r *Runner) Run(ctx context.Context, suite Suite, e Evaluation) (id uuid.UUID, report Report, err error) {
	if err := e.check(suite); err != nil {
		return uuid.Nil, Report{}, err
	}
	questions, err := r.Questions(ctx, suite)
	if err != nil {
		return uuid.Nil, Report{}, err
	}
	snapshots := map[string]environment.Snapshot{}
	for i, c := range suite.Cases {
		snapshots[c.Name] = questions[i].Snapshot
	}
	if id, err = r.Store.Begin(ctx, suite, snapshots, e); err != nil {
		return uuid.Nil, Report{}, err
	}
	defer func() {
		if err != nil { // also when the person gave up
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			err = errors.Join(err, r.Store.End(ctx, id, nil))
		}
	}()

	answers, reasons := make([][]Answer, len(suite.Cases)), make([][]string, len(suite.Cases))
	working, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wait sync.WaitGroup
	free := make(chan struct{}, max(e.Parallel, 1))
	var lock sync.Mutex
	done := 0
	for repeat := 1; repeat <= e.Repeats; repeat++ {
		for i, c := range suite.Cases {
			if repeat == 1 {
				answers[i], reasons[i] = make([]Answer, e.Repeats), make([]string, e.Repeats)
			}
			free <- struct{}{}
			if working.Err() != nil {
				<-free
				continue
			}
			wait.Go(func() {
				defer func() { <-free }()
				answer, reason, err := r.repeat(working, id, c, questions[i], e, repeat)
				if err != nil {
					cancel(err)
					return
				}
				lock.Lock()
				defer lock.Unlock()
				answers[i][repeat-1], reasons[i][repeat-1] = answer, reason
				done++
				r.Log("%d of %d", done, len(suite.Cases)*e.Repeats)
			})
		}
	}
	wait.Wait()
	if working.Err() != nil {
		return id, Report{}, context.Cause(working)
	}
	results := make([]CaseResult, len(suite.Cases))
	for i, c := range suite.Cases {
		results[i] = CaseResult{Name: c.Name, Verdict: c.Verdict, Answers: answers[i], Reasons: reasons[i]}
	}
	report = Score(e.Repeats, results)
	if a, ok := e.Reviewer.(interface{ Family() string }); ok {
		report.SameFamily, report.UnknownAuthor = authors(suite, a.Family())
	}
	if report.CostMicroeuro, err = r.Store.Cost(ctx, id); err != nil {
		return id, Report{}, err
	}
	return id, report, r.Store.End(ctx, id, &report)
}

// authors counts the cases whose author is of a family of models, and those
// without an author.
func authors(suite Suite, family string) (same, unknown int) {
	for _, c := range suite.Cases {
		switch definition.Known.Models[c.Author] {
		case "":
			unknown++
		case family:
			same++
		}
	}
	return same, unknown
}

// repeat asks once, and again when the reviewer could not work.
func (r *Runner) repeat(ctx context.Context, id uuid.UUID, c Case, q Question, e Evaluation, number int) (Answer, string, error) {
	claims := runtoken.Claims{Mode: e.Mode}
	switch e.Mode {
	case runtoken.Fake:
		scripts := e.Scripts[c.Name]
		claims.Script = scripts[min(number, len(scripts))-1]
	case runtoken.Replay:
		var err error
		if claims.RecordedRun, err = r.Store.Recorded(ctx, e.ReplayOf, c.Name, number); err != nil {
			return "", "", fmt.Errorf("the recording: %w", err)
		}
	}
	var failed error
	for range tries {
		run, err := r.Store.Attempt(ctx, c, e.Mode, e.CostLimit)
		if err != nil {
			return "", "", err
		}
		claims.RunID = run
		started := time.Now()
		answer, reason, err := e.Reviewer.Review(ctx, q, Work{
			Run: run, Claims: claims,
			Step: func(ctx context.Context, name string) (uuid.UUID, error) { return r.Store.Step(ctx, run, name) },
		})
		ending, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		ended := r.Store.EndAttempt(ending, run, err)
		cancel()
		if err == nil {
			return answer, reason, errors.Join(ended, r.Store.Answer(ctx, id, Repeat{
				Case: c.Name, Number: number, Run: run, Answer: answer, Reason: reason, Elapsed: time.Since(started),
			}))
		}
		failed = errors.Join(err, ended)
		if ctx.Err() != nil {
			break
		}
		r.Log("a repeat could not work: %v", err)
	}
	return "", "", failed
}

// Questions prepares each case, in the order of the suite.
func (r *Runner) Questions(ctx context.Context, suite Suite) ([]Question, error) {
	sources := map[string]*source{}
	questions := make([]Question, len(suite.Cases))
	for i, c := range suite.Cases {
		if sources[c.Environment] == nil {
			s, err := r.source(ctx, c.Environment)
			if err != nil {
				return nil, fmt.Errorf("the repository of %s: %w", c.Environment, err)
			}
			sources[c.Environment] = s
		}
		q, err := sources[c.Environment].question(ctx, filepath.Join(r.Dir, fmt.Sprintf("case-%d.git", i+1)), i+1, c)
		if err != nil {
			return nil, fmt.Errorf("case %s: %w", c.Name, err)
		}
		if q.Snapshot, err = r.Snapshot(ctx, c.Environment, c.Commit); err != nil {
			return nil, fmt.Errorf("case %s: %w", c.Name, err)
		}
		questions[i] = q
	}
	return questions, nil
}

// source is a clone of the default branch of a repository.
type source struct {
	dir   string
	clone *gitclone.Clone
}

const defaultBranch = "refs/heads/default"

func (r *Runner) source(ctx context.Context, name string) (*source, error) {
	spec, err := environment.Load(name)
	if err != nil {
		return nil, err
	}
	address := spec.Repository
	if fixture, ok := strings.CutPrefix(address, "fixture:"); ok {
		if r.Fixtures == "" {
			return nil, errors.New("a fixture needs the directory made by dev/fixtures/build.sh")
		}
		if address, err = filepath.Abs(filepath.Join(r.Fixtures, fixture)); err != nil {
			return nil, err
		}
	}
	s := &source{dir: filepath.Join(r.Dir, "source-"+name+".git")}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	if s.clone, err = gitclone.Open(ctx, s.dir); err != nil {
		return nil, err
	}
	_, err = s.clone.Run(ctx, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--", address, "+HEAD:"+defaultBranch)
	return s, err
}

// question makes a clone that ends with the commit of the case, so that no
// reviewer can see what came later, and adds the patch.
func (s *source) question(ctx context.Context, dir string, number int, c Case) (Question, error) {
	if ok, err := s.clone.IsAncestor(ctx, c.Commit, defaultBranch); err != nil || !ok {
		return Question{}, errors.Join(errors.New("its commit is not on the default branch"), err)
	}
	branch := fmt.Sprintf("case-%d", number)
	if _, err := s.clone.Run(ctx, "update-ref", "refs/heads/"+branch, c.Commit); err != nil {
		return Question{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Question{}, err
	}
	clone, err := gitclone.Open(ctx, dir)
	if err != nil {
		return Question{}, err
	}
	if _, err := clone.Fetch(ctx, gitclone.Remote{URL: s.dir, Branch: branch}, "refs/heads/base"); err != nil {
		return Question{}, err
	}
	q := Question{Title: c.Title, Body: c.Body, Clone: clone, Dir: dir, Base: c.Commit}
	if q.Commit, err = add(ctx, clone, c.Commit, c.Patch); err != nil {
		return Question{}, err
	}
	// Made again, because the file can have a text before the patch that says
	// more than the author of the case wants.
	var cut bool
	if q.Patch, cut, err = clone.Diff(ctx, q.Base, q.Commit, maxPatch); err != nil || cut {
		return Question{}, errors.Join(errors.New("its patch cannot be shown whole"), err)
	}
	return q, clone.Check(ctx, c.Commit, q.Commit)
}

// add puts a patch on a commit.
func add(ctx context.Context, clone *gitclone.Clone, commit string, patch []byte) (string, error) {
	about, err := clone.Read(ctx, commit)
	if err != nil {
		return "", err
	}
	tree, err := clone.Apply(ctx, commit, patch)
	if err != nil {
		return "", err
	}
	if tree == about.Tree {
		return "", errors.New("the patch changes nothing")
	}
	return clone.Write(ctx, tree, "The patch to review", about.Date, cmp.Or(about.Author, about.Date), commit)
}
