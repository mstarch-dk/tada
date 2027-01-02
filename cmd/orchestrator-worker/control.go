package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/agentrun"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/pipeline"
	"tada/internal/runcontrol"
	"tada/internal/runcreds"
)

const usage = `usage, for an administrator on the server:
  orchestrator-worker status
  orchestrator-worker stop run <id> "who you are, and why"
  orchestrator-worker stop repository <owner/name in staging> "who you are, and why"
  orchestrator-worker stop all "who you are, and why"
  orchestrator-worker resume repository <owner/name in staging> "who you are, and why"
  orchestrator-worker resume all "who you are, and why"
  orchestrator-worker limits [<name>=<number>... "who you are, and why"]
  orchestrator-worker auto-start <owner/name in staging> on [pipeline=bugfix|work] [mode=live|record] "who you are, and why"
  orchestrator-worker auto-start <owner/name in staging> off "who you are, and why"
  orchestrator-worker patch <run id>
  orchestrator-worker environments
  orchestrator-worker attention
  orchestrator-worker definitions`

// stopTime is how long a stop may take in total (ADR-0026).
const stopTime = 30 * time.Second

// console is a command on the server. It works without a login and without api,
// Temporal and the worker itself (ADR-0019). docs/runbooks/stop-runs.md
type console struct {
	getenv func(string) string
	out    io.Writer
	pool   *pgxpool.Pool
}

func (c console) run(args []string) error {
	at := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	if at(0) == "stop-all-runs" { // its name before there were others
		args = append([]string{"stop", "all"}, args[1:]...)
	}
	target, rest := runcontrol.Target{}, 0
	switch name := at(0) + " " + at(1); {
	case name == "stop all", name == "resume all":
		rest = 2
	case name == "stop repository", name == "resume repository":
		if target.Repository, rest = at(2), 3; strings.Count(target.Repository, "/") != 1 {
			return errors.New(usage)
		}
	case name == "stop run":
		id, err := uuid.Parse(at(2))
		if err != nil || id == uuid.Nil {
			return errors.New(usage)
		}
		target.Run, rest = id, 3
	case at(0) == "auto-start":
		if target.Repository, rest = at(1), 2; strings.Count(target.Repository, "/") != 1 {
			return errors.New(usage)
		}
		for at(rest) == "off" || at(rest) == "on" || strings.Contains(at(rest), "=") && !strings.Contains(at(rest), " ") {
			rest++
		}
		if rest == 2 {
			return errors.New(usage)
		}
	case at(0) == "patch" && len(args) == 2, (at(0) == "status" || at(0) == "environments" || at(0) == "attention" || at(0) == "definitions") && len(args) == 1, at(0) == "limits":
	default:
		return errors.New(usage)
	}
	if at(0) == "limits" {
		for rest = 1; strings.Contains(at(rest), "=") && !strings.Contains(at(rest), " "); rest++ {
		}
	}
	var reason string
	if at(0) == "stop" || at(0) == "resume" || at(0) == "auto-start" || at(0) == "limits" && len(args) > 1 {
		var err error
		reason, err = runcontrol.Reason(strings.Join(args[min(rest, len(args)):], " "))
		if err != nil || strings.HasPrefix(reason, "-") || at(0) == "limits" && rest == 1 {
			return errors.Join(err, errors.New(usage))
		}
	}

	if c.getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), stopTime)
	defer cancel()
	var err error
	if c.pool, err = pgxpool.New(ctx, c.getenv("DATABASE_URL")); err != nil {
		return err
	}
	defer c.pool.Close()
	by := runcontrol.By{Service: "orchestrator-worker", Command: strings.Join(args[:min(rest, len(args))], " ")}
	switch at(0) {
	case "stop":
		return c.stop(ctx, target, by, reason)
	case "resume":
		if err := runcontrol.Resume(ctx, c.pool, target, by, "on the server: "+reason); err != nil {
			return err
		}
		c.say("%s goes on", target)
		return nil
	case "limits":
		if rest > 1 {
			if err := runcontrol.SetLimits(ctx, c.pool, args[1:rest], by, "on the server: "+reason); err != nil {
				return err
			}
		}
		lines, err := runcontrol.Limits(ctx, c.pool)
		c.say("%s", strings.Join(lines, "\n"))
		return err
	case "auto-start":
		settings, err := pipeline.ParseAutoStart(args[2:rest])
		if err != nil {
			return err
		}
		config, err := newDefinitions(c.pool, c.getenv)
		if err != nil {
			return fmt.Errorf("definitions: %w", err)
		}
		ended, err := pipeline.SetAutoStart(ctx, c.pool, config, target.Repository, settings, by, "on the server: "+reason)
		if err != nil {
			return err
		}
		if settings == nil {
			c.say("tada starts nothing by itself in %s any more; runs that work go on", target)
			return nil
		}
		c.say("tada starts released items of %s by itself, with the pipeline %s, the agent %s (%s) and the models of tada models", target, cmp.Or(settings.Pipeline, "bugfix"), settings.Executor, settings.GatewayMode)
		if len(ended) > 0 {
			c.say("this pipeline does not do the type of work of these items, so their release has ended: %s", strings.Join(ended, ", "))
		}
		return nil
	case "patch":
		return c.patch(ctx, at(1))
	case "environments":
		return c.environments(ctx)
	case "attention": // for the timer that raises alerts: deploy/pilot/platform/attention.sh
		metrics, err := runcontrol.Attention(ctx, c.pool, time.Now())
		_, _ = io.WriteString(c.out, metrics)
		return err
	case "definitions": // the same timer
		config, err := newDefinitions(c.pool, c.getenv)
		if err != nil {
			return err
		}
		if len(config.Signers) == 0 {
			return errors.New("DEFINITION_SIGNERS is not set, so nobody copies the definitions")
		}
		metrics, err := config.Metrics(ctx, time.Now())
		_, _ = io.WriteString(c.out, metrics)
		return err
	}
	return c.status(ctx)
}

func (c console) say(format string, args ...any) { _, _ = fmt.Fprintf(c.out, format+"\n", args...) }

// stop ends the runs in the database, and then does what the worker would do
// too: it can be the part that does not work.
func (c console) stop(ctx context.Context, target runcontrol.Target, by runcontrol.By, reason string) error {
	began := time.Now()
	stopped, err := runcontrol.Stop(ctx, c.pool, target, by, "stopped on the server: "+reason)
	switch {
	case errors.Is(err, runcontrol.ErrEnded):
		c.say("%v; what it left behind is removed now", err)
	case err != nil:
		return fmt.Errorf("NOTHING was stopped: %w", err)
	}
	for _, id := range stopped {
		c.say("%s", id)
	}
	c.say("stopped %d runs after %s; no model answers them any more", len(stopped), since(began))
	if target.Run == uuid.Nil {
		c.say("%s is paused until `orchestrator-worker resume`", target)
	}

	// Two looks: a worker that was about to start a sandbox or to make a user
	// notices the stop within 5 seconds.
	place, noPlace := newPlace(ctx, c.getenv)
	for look := range 2 {
		var failed []error
		if look == 1 {
			select {
			case <-ctx.Done():
			case <-time.After(6 * time.Second):
			}
		}
		if noPlace == nil && place != nil {
			removed, err := agentrun.Sweep(ctx, place.provider, agentrun.Postgres{Pool: c.pool})
			for _, id := range removed {
				c.say("removed the sandbox %s after %s", id, since(began))
			}
			failed = append(failed, err)
		} else {
			failed = append(failed, noPlace)
		}
		keeper, err := newKeeper(c.getenv, c.pool)
		if err == nil {
			err = keeper.Sweep(ctx)
		}
		err = errors.Join(append(failed, err)...)
		if look == 0 {
			continue // the second look says what remains
		}
		if err != nil {
			return fmt.Errorf("the runs are stopped, but this did not work, and the worker or a person must do it (docs/runbooks/stop-runs.md): %w", err)
		}
	}
	if place == nil {
		c.say("this installation has no sandboxes")
	}
	c.say("no sandbox and no Forgejo user of a stopped run is left after %s", since(began))
	return nil
}

func since(t time.Time) time.Duration { return time.Since(t).Round(100 * time.Millisecond) }

func (c console) status(ctx context.Context) error {
	s, err := runcontrol.GetStatus(ctx, c.pool)
	if err != nil {
		return err
	}
	for _, p := range s.Pauses {
		c.say("PAUSED %s since %s: %s", cmp.Or(p.Repository, "everything"), p.Since.Format(time.DateTime), p.Reason)
	}
	for _, r := range s.Active {
		c.say("active  %s %s since %s", r.Run, r.Repository, r.Since.Format(time.DateTime))
	}
	for _, r := range s.Waiting {
		c.say("waiting %s %s: %s", r.Run, r.Repository, r.Reason)
	}
	c.say("%d of %d runs at once; %s of %s spent in 24 hours, and active runs may still spend %s",
		len(s.Active), s.RunsAtOnce, runcontrol.Euro(s.Spent), runcontrol.Euro(s.DayLimit), runcontrol.Euro(s.Reserved))
	c.say("planning, which works on the backlog itself: %s of %s of that in 24 hours", runcontrol.Euro(s.PlanningSpent), runcontrol.Euro(s.PlanningLimit))
	return nil
}

// patch writes the last change that an agent of the run has left.
func (c console) patch(ctx context.Context, run string) error {
	id, err := uuid.Parse(run)
	if err != nil {
		return errors.New(usage)
	}
	row, err := db.New(c.pool).GetLastPatch(ctx, pg.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New("no agent of this run has left a change")
	}
	if err != nil {
		return err
	}
	object, err := newObjects(c.getenv).GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(agentrun.Bucket), Key: aws.String(row.ObjectKey)})
	if err != nil {
		return err
	}
	defer func() { _ = object.Body.Close() }()
	patch, err := io.ReadAll(io.LimitReader(object.Body, 32<<20))
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(patch); hex.EncodeToString(sum[:]) != row.Sha256 {
		return errors.New("the patch is not the one that was stored")
	}
	// The agent chose the text, so it must not control the terminal.
	patch = slices.DeleteFunc(patch, func(b byte) bool { return b < ' ' && b != '\n' && b != '\t' && b != '\r' || b == 0x7f })
	_, err = c.out.Write(patch)
	return err
}

// watch ends runs that nobody else ends, until the context ends.
func watch(ctx context.Context, pool *pgxpool.Pool, interval time.Duration, log func(string, ...any)) {
	for {
		done, err := runcontrol.Watch(ctx, pool)
		for _, line := range done {
			log("%s", line)
		}
		if err != nil && ctx.Err() == nil {
			log("look for lost runs: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cmp.Or(interval, runcreds.SweepInterval)):
		}
	}
}
