package pipeline

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/workflow"

	"tada/internal/auth"
	"tada/internal/definition"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gitclone"
	"tada/internal/pg"
	"tada/internal/runcontrol"
	"tada/internal/runcreds"
)

// A run that a person takes over (TASK-21.18 [Live steering]). It waits as in a
// pause. The workflow knows its base and its head, so it prepares the change for
// the person. What they hand back goes the way of the patch of an agent.

// mostHanded is the limit for a change that comes back, as it is in a patch. An
// agent has the same one.
const mostHanded = 20 << 20

// takeBack puts the change of a person on the branch of the run, and lets the
// gates judge it. If tada cannot take it, the run waits for the person again:
// no agent has seen that change, so none can repair it.
func (r *pipelineRun) takeBack(ctx workflow.Context, resumed Resumed) (waits bool, err error) {
	r.Lent = true
	refused := resumed.Refused
	if refused == "" && resumed.Changed {
		var a *Activities
		r.Count[stepCommit]++
		in := r.Next
		in.Name, in.Attempt, in.From, in.Source = stepCommit, r.Count[stepCommit], stepResume, r.Count[stepResume]
		in.Handed, in.Unfinished = true, false
		var committed Committed
		if err := workflow.ExecuteActivity(r.short, a.Commit, in).Get(ctx, &committed); err != nil {
			return false, err
		}
		if refused = committed.Refused; refused == "" {
			r.Next.Head, r.Next.Handed, r.Next.Review, r.Next.TimedOut = committed.Head, true, nil, nil
		}
	}
	if refused != "" {
		return true, r.give(ctx, refused)
	}
	r.Next.From, r.Next.Source, r.Next.Unfinished = "", 0, false
	r.Skip, r.Ended = true, ""
	return false, nil
}

func (r *pipelineRun) give(ctx workflow.Context, reason string) error {
	var a *Activities
	return workflow.ExecuteActivity(r.short, a.GiveAgain, r.Next.Run, reason).Get(ctx, nil)
}

// lend gives the run back to the person who had it, and returns when it goes on.
// Without a change of theirs, an agent then tries again.
func (r *pipelineRun) lend(ctx workflow.Context, reason string) error {
	if err := r.give(ctx, reason); err != nil {
		return err
	}
	_, err := r.sleep(ctx)
	return err
}

// exhausted: no try is left. A run that a person had goes back to them.
func (r *pipelineRun) exhausted(ctx workflow.Context, _ definition.Step, problem string) (bool, error) {
	if !r.Lent {
		return false, nil
	}
	return true, r.lend(ctx, "No try of the agent is left, and the change is not good enough: "+problem)
}

// GiveAgain lets the run wait for the person who had taken it over. It can be
// repeated.
func (a *Activities) GiveAgain(ctx context.Context, run uuid.UUID, reason string) error {
	return a.guard(ctx, run, func(ctx context.Context) error {
		if err := runcontrol.GiveAgain(ctx, a.Pool, run, shorten(reason, 2000)); err != nil {
			return err
		}
		a.sweep(ctx)
		return a.Keeper.End(ctx, run)
	})
}

// prepareTakeover stores the change so far for the person who has taken the run
// over, if nobody has yet. api cannot reach Forgejo.
func (a *Activities) prepareTakeover(ctx context.Context, in StepInput) error {
	q := db.New(a.Pool)
	wanted, err := q.IsTakeoverToPrepare(ctx, pg.UUID(in.Run))
	if err != nil || !wanted {
		return err
	}
	run, err := q.GetRun(ctx, pg.UUID(in.Run))
	if err != nil {
		return err
	}
	c, _, remove, err := a.clone(ctx, a.remote(run.StagingName, runcreds.Branch(in.Run)))
	if err != nil {
		return err
	}
	defer remove()
	patch, err := c.Patch(ctx, in.Plan.Base.Commit, in.Head.Commit)
	if err != nil {
		return err
	}
	change, err := compress(patch)
	if err != nil {
		return err
	}
	return q.SetTakeoverReady(ctx, db.SetTakeoverReadyParams{RunID: pg.UUID(in.Run), BaseCommit: in.Plan.Base.Commit, Tree: in.Head.Tree, Change: change})
}

// handedBack looks at what a person handed back, and writes it as the artifact
// diff for the gates and the reviewer.
func (a *Activities) handedBack(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow, resumed *Resumed) error {
	handed, patch, err := a.handedPatch(ctx, in.Run)
	if err != nil || handed.Handed == nil {
		return err // given back without a word about its change: an agent goes on
	}
	resumed.Handed, resumed.Changed = true, len(patch) > 0
	if in.Head.Tree == in.Plan.Base.Tree && len(patch) == 0 {
		resumed.Refused = "There is no change yet that the gates could judge. Commit yours, or let tada go on without one: tada resume run"
		return nil
	}
	if len(patch) > 0 {
		if resumed.Refused, err = a.sameTree(ctx, in, run, patch, handed.HandedTree); err != nil || resumed.Refused != "" {
			return err
		}
	}
	if !in.Plan.Typed {
		return nil
	}
	_, ended, err := a.begin(ctx, step, definition.Inputs{}, true)
	if err != nil {
		return err
	}
	if ended { // by an earlier call, so the artifact is there or cannot be made
		if _, err := a.artifacts().Written(ctx, step, definition.Diff); err != nil {
			resumed.Refused = "tada could not hand your change to the gates. Hand it back again"
		}
		return nil
	}
	in.Handed = true
	resumed.Refused, err = a.keepDiff(ctx, in, step, run.StagingName, patch, handed.Message)
	return err
}

// sameTree says what is wrong if the patch does not give the tree that the person
// has. A patch that git refuses is for Commit, which has the words.
func (a *Activities) sameTree(ctx context.Context, in StepInput, run db.GetRunRow, patch []byte, want string) (problem string, err error) {
	c, _, remove, err := a.clone(ctx, a.remote(run.StagingName, runcreds.Branch(in.Run)))
	if err != nil {
		return "", err
	}
	defer remove()
	in.Handed, in.Source = true, in.Attempt
	commit, err := write(ctx, c, in, patch)
	if commit.Tree != "" && commit.Tree != want {
		return "The change that arrived does not give the files that you have, so tada did not take it. Hand it back again, and tell an administrator if that does not help.", nil
	}
	if errors.Is(err, gitclone.ErrRefused) {
		return "", nil
	}
	return "", err
}

// refuseHanded ends a commit whose change the person gets back. The run can go on
// without that change, so the change that stands is the newest one again for the
// gates and the reviewer.
func (a *Activities) refuseHanded(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow, reason string) error {
	if in.Plan.Typed && in.Head.Tree != in.Plan.Base.Tree {
		if _, ended, err := a.begin(ctx, step, definition.Inputs{}, true); err != nil || ended {
			return err
		}
		if problem, err := a.keepDiff(ctx, in, step, run.StagingName, nil, ""); err != nil || problem != "" {
			return errors.Join(err, errors.New(problem))
		}
	}
	return a.endStep(ctx, step, "failed", reason)
}

// handedPatch returns what a person handed back last.
func (a *Activities) handedPatch(ctx context.Context, run uuid.UUID) (db.GetHandedBackRow, []byte, error) {
	row, err := db.New(a.Pool).GetHandedBack(ctx, pg.UUID(run))
	if err != nil || row.Handed == nil {
		return row, nil, err
	}
	patch, err := decompress(row.Handed)
	return row, patch, err
}

func compress(data []byte) ([]byte, error) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write(data)
	err = errors.Join(err, w.Close()) // it writes the end
	return b.Bytes(), err
}

func decompress(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	all, err := io.ReadAll(io.LimitReader(r, mostHanded+1))
	if err == nil && len(all) > mostHanded {
		err = fmt.Errorf("it is larger than %d MB", mostHanded>>20)
	}
	return all, err
}

// TakeOverRun implements tadav1connect.RunServiceHandler.
func (a API) TakeOverRun(ctx context.Context, req *connect.Request[tadav1.TakeOverRunRequest]) (*connect.Response[tadav1.TakeOverRunResponse], error) {
	caller, run, err := steers(ctx, req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	reason, err := reasonOf(req.Msg.Reason)
	if err != nil {
		return nil, err
	}
	if err := runcontrol.TakeOver(ctx, a.Pool, run, runcontrol.By{Service: "api", Person: caller.ID}, reason); err != nil {
		return nil, aboutPause(err)
	}
	return connect.NewResponse(&tadav1.TakeOverRunResponse{}), nil
}

// GetTakeover implements tadav1connect.RunServiceHandler.
func (a API) GetTakeover(ctx context.Context, req *connect.Request[tadav1.GetTakeoverRequest]) (*connect.Response[tadav1.GetTakeoverResponse], error) {
	caller, run, err := steers(ctx, req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	q := db.New(a.Pool)
	row, err := q.GetTakeover(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		hold, err := q.GetHold(ctx, pg.UUID(run))
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !hold.Takeover {
			return nil, aboutPause(runcontrol.ErrNotTakenOver)
		}
		if err != nil {
			return nil, internal(err)
		}
		if hold.AskedBy != pg.UUID(caller.ID) {
			return nil, aboutPause(fmt.Errorf("%w: %s", runcontrol.ErrOtherHolder, hold.Login))
		}
		return connect.NewResponse(&tadav1.GetTakeoverResponse{}), nil
	}
	if err != nil {
		return nil, internal(err)
	}
	if row.AskedBy != pg.UUID(caller.ID) {
		return nil, aboutPause(fmt.Errorf("%w: %s", runcontrol.ErrOtherHolder, row.Login))
	}
	return connect.NewResponse(&tadav1.GetTakeoverResponse{
		Ready: row.Ready, Repository: row.Product, Item: row.Item, Title: row.Title, BaseCommit: row.BaseCommit, Change: row.Change, Tree: row.Tree, Reason: row.Reason,
	}), nil
}

var treeHash = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// HandBackRun implements tadav1connect.RunServiceHandler. The worker looks at the
// change, because api has no git.
func (a API) HandBackRun(ctx context.Context, req *connect.Request[tadav1.HandBackRunRequest]) (*connect.Response[tadav1.HandBackRunResponse], error) {
	caller, run, err := steers(ctx, req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	message := req.Msg.Message
	if len(message) > messageBytes || strings.ContainsRune(message, 0) {
		return nil, invalid("the message can have at most 64 KB and no zero byte")
	}
	if !treeHash.MatchString(req.Msg.Tree) || !treeHash.MatchString(req.Msg.TakenTree) {
		return nil, invalid("a tree must be the hash of one")
	}
	if patch, err := decompress(req.Msg.Change); err != nil {
		return nil, invalid("tada cannot read the change: " + err.Error())
	} else if (len(patch) == 0) != (req.Msg.Tree == req.Msg.TakenTree) {
		return nil, invalid("the change does not fit to its trees")
	}
	cleaned, _ := clean(message)
	err = runcontrol.HandBack(ctx, a.Pool, run, runcontrol.By{Service: "api", Person: caller.ID}, runcontrol.Handed{
		Taken: req.Msg.TakenTree, Tree: req.Msg.Tree, Change: req.Msg.Change, Message: strings.TrimSpace(cleaned),
	})
	if err != nil {
		return nil, aboutPause(err)
	}
	return connect.NewResponse(&tadav1.HandBackRunResponse{HiddenText: hiddenIn("", message)}), nil
}

func steers(ctx context.Context, id string) (auth.Caller, uuid.UUID, error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return caller, uuid.Nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := parseID(id)
	return caller, run, err
}
