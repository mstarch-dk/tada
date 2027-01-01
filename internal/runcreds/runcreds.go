// Package runcreds gives each run credentials of its own, and ends them with
// the run (ADR-0019, threat T14): a signed token for tada's services, and a
// Forgejo user that can push only to the branch of the run, or to nothing.
package runcreds

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/runtoken"
)

// SweepInterval is how long a user can stay after a run whose worker was
// killed, plus the time that the worker needs to start again. The worker looks
// as often for sandboxes, so that a stop takes effect within 30 seconds also if
// nothing else notices it (ADR-0026).
const SweepInterval = 15 * time.Second

// ErrNotActive means that the run or the step is unknown or does not run.
var ErrNotActive = errors.New("the run or the step is not active")

// Keeper issues and ends the credentials of runs.
type Keeper struct {
	Queries *db.Queries
	// Pool holds the lock that keeps runs out of a repository while
	// DeleteBranches has taken the rule for all branches away.
	Pool *pgxpool.Pool
	// Admin is an administrator with the scopes write:admin, write:repository
	// and write:issue. It makes users and branch rules, and deletes the
	// branches and pull requests of deleted runs, but the rule for all
	// branches does not let it push.
	Admin Forgejo
	// Bot is tada-bot, which makes branches and cannot change rules.
	Bot        Forgejo
	SigningKey string // file with the private key for run tokens
	// Interval between two sweeps; zero means SweepInterval.
	Interval time.Duration

	// unfinished has the users who are blocked, and whose access could not be taken
	// away. Sweep tries it again; from Forgejo it cannot tell them from the others.
	unfinished sync.Map

	window func() // for tests: called while the rule for all branches is away
}

// Credentials are for one sandbox. Whatever is in here counts as known to the
// agent.
//
// They must not be the result of a Temporal activity, because Temporal would
// keep them in its history. Issue them in the activity that passes them on.
// Encoding them as JSON fails for this reason, and printing them hides them.
type Credentials struct {
	ModelToken    string    // for model-gateway
	ArtifactToken string    // for the inputs of the step (artifact.Handler)
	ToolToken     string    // for agentgateway; empty for an agent without tools
	Expires       time.Time // of all three; the Forgejo token ends only with End

	// Empty after Renew.
	ForgejoUser  string
	ForgejoToken string // the password for git over HTTP
	Branch       string // the only one that the user can push to; after IssueReadOnly, not even this one
}

// MarshalJSON always fails.
func (Credentials) MarshalJSON() ([]byte, error) {
	return nil, errors.New("the credentials of a run must not be stored")
}

// Format implements fmt.Formatter for every verb.
func (Credentials) Format(s fmt.State, _ rune) { _, _ = s.Write([]byte("[credentials of a run]")) }

// Branch is the branch of a run on staging.
func Branch(run uuid.UUID) string { return "run/" + run.String() }

// Issue returns new credentials for a step of a run, and ends those that the
// run had before. Call it when the run starts and when it goes on after it
// waited for a person, after the database says that run and step are running.
// Calling it again after an error or a crash is safe.
//
// It makes the branch of the run from its base commit, if there is none yet.
func (k *Keeper) Issue(ctx context.Context, claims runtoken.Claims, lifetime time.Duration) (Credentials, error) {
	return k.issue(ctx, claims, lifetime, true)
}

// IssueReadOnly is Issue for an agent whose change nobody takes, such as a
// planner: its Forgejo user can fetch the repository and push nothing.
func (k *Keeper) IssueReadOnly(ctx context.Context, claims runtoken.Claims, lifetime time.Duration) (Credentials, error) {
	return k.issue(ctx, claims, lifetime, false)
}

func (k *Keeper) issue(ctx context.Context, claims runtoken.Claims, lifetime time.Duration, push bool) (Credentials, error) {
	c, run, err := k.sign(ctx, claims, lifetime)
	if err != nil {
		return Credentials{}, err
	}
	earlier, err := k.usersOf(ctx, claims.RunID)
	if err != nil {
		return Credentials{}, err
	}
	u := user{run: claims.RunID, number: 1}
	for _, old := range earlier {
		u.number = max(u.number, old.number+1)
		if err := k.end(ctx, old, run.StagingName); err != nil {
			return Credentials{}, fmt.Errorf("end the earlier user of the run: %w", err)
		}
	}
	c.ForgejoUser, c.Branch = u.name(), Branch(claims.RunID)
	if err := k.Bot.branch(ctx, run.StagingName, c.Branch, run.BranchCommit); err != nil {
		return Credentials{}, fmt.Errorf("make the branch of run %s: %w", claims.RunID, err)
	}
	// Access only under the lock, and only with the rule for all branches:
	// DeleteBranches may have taken it away, or have died while it was away.
	err = k.exclusive(ctx, run.StagingName, func() error {
		if _, err := k.allBranches(ctx, run.StagingName); err != nil {
			return err
		}
		token, err := k.Admin.create(ctx, u, run.StagingName, push)
		c.ForgejoToken = token
		if err == nil && push {
			err = k.Admin.open(ctx, u, run.StagingName, c.Branch)
		}
		return err
	})
	if err != nil {
		// Nobody has the token, and the next call or Sweep ends the user.
		return Credentials{}, fmt.Errorf("make the Forgejo user of run %s: %w", claims.RunID, err)
	}
	return c, nil
}

// Renew returns new signed tokens and leaves the Forgejo user as it is. It is
// for a step that lasts longer than a token, and for the next step of the run.
// The sandbox cannot ask for it.
func (k *Keeper) Renew(ctx context.Context, claims runtoken.Claims, lifetime time.Duration) (Credentials, error) {
	c, _, err := k.sign(ctx, claims, lifetime)
	return c, err
}

func (k *Keeper) sign(ctx context.Context, claims runtoken.Claims, lifetime time.Duration) (Credentials, db.GetRunForCredentialsRow, error) {
	run, err := k.Queries.GetRunForCredentials(ctx, db.GetRunForCredentialsParams{StepID: pg.UUID(claims.StepID), RunID: pg.UUID(claims.RunID)})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !run.Active {
		err = ErrNotActive
	}
	if err != nil {
		return Credentials{}, run, err
	}
	// Read each time, so that the key can be changed without a restart.
	key, err := runtoken.ReadSigningKey(k.SigningKey)
	if err != nil {
		return Credentials{}, run, err
	}
	expires := time.Now().Add(lifetime)
	c := Credentials{Expires: expires}
	// Only who asks, and what the service must know. The rest is for models.
	who := runtoken.Claims{RunID: claims.RunID, StepID: claims.StepID}
	if c.ArtifactToken, err = runtoken.Sign(key, runtoken.Artifacts, lifetime, who); err != nil {
		return Credentials{}, run, err
	}
	if len(claims.Tools) > 0 {
		who.Tools = claims.Tools
		if c.ToolToken, err = runtoken.Sign(key, runtoken.MCPGateway, lifetime, who); err != nil {
			return Credentials{}, run, err
		}
	}
	claims.Tools = nil
	if c.ModelToken, err = runtoken.Sign(key, runtoken.ModelGateway, lifetime, claims); err != nil {
		return Credentials{}, run, err
	}
	return c, run, nil
}

// End ends the Forgejo user of a run. Call it when the run has ended or waits
// for a person, after the database says so: that is what ends the signed
// tokens. It can be repeated. If it is never called, Sweep does it.
func (k *Keeper) End(ctx context.Context, run uuid.UUID) error {
	users, err := k.usersOf(ctx, run)
	if err != nil {
		return err
	}
	runs, err := k.runs(ctx, users)
	if err != nil {
		return err
	}
	// Also those that are blocked already: perhaps only that worked before.
	var failed []error
	for _, u := range users {
		failed = append(failed, k.end(ctx, u, runs[u.run].StagingName))
	}
	return errors.Join(failed...)
}

// end remembers a user of whom only a part was ended.
func (k *Keeper) end(ctx context.Context, u user, repository string) error {
	err := k.Admin.end(ctx, u, repository)
	if err != nil {
		k.unfinished.Store(u.name(), true)
	} else {
		k.unfinished.Delete(u.name())
	}
	return err
}

// Close lets only tada-bot push to the branch of a run, also a change of a
// protected file: the rule for all branches counts then. Call it while the run has
// no user. Issue makes the rule of the branch again.
func (k *Keeper) Close(ctx context.Context, run uuid.UUID, repository string) error {
	return k.exclusive(ctx, repository, func() error {
		if _, err := k.allBranches(ctx, repository); err != nil { // it can be away for a moment
			return err
		}
		return k.Admin.close(ctx, repository, Branch(run))
	})
}

// Sweep ends every user that should have ended: the run does not run, or has a
// newer user. It deletes a user when its run is no longer in the database.
func (k *Keeper) Sweep(ctx context.Context) error {
	// Users before runs. The other way round, a run that started in between
	// would look as if it did not exist.
	users, err := k.Admin.users(ctx)
	if err != nil {
		return err
	}
	runs, err := k.runs(ctx, users)
	if err != nil {
		return err
	}
	newest := map[uuid.UUID]int{}
	for _, u := range users {
		newest[u.run] = max(newest[u.run], u.number)
	}
	var failed []error
	for _, u := range users {
		run, known := runs[u.run]
		_, unfinished := k.unfinished.Load(u.name())
		switch {
		case u.blocked && known && !unfinished, run.Active && u.number == newest[u.run]:
			continue
		case u.blocked && !known:
			err = k.Admin.remove(ctx, u)
			log.Printf("clean-up: delete %s, whose run no longer exists: %s", u.name(), result(err))
		default:
			err = k.end(ctx, u, run.StagingName)
			log.Printf("clean-up: end %s, which was left behind: %s", u.name(), result(err))
		}
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// Run calls Sweep now and then regularly, until the context ends.
func (k *Keeper) Run(ctx context.Context) {
	interval := cmp.Or(k.Interval, SweepInterval)
	for {
		limited, cancel := context.WithTimeout(ctx, 2*time.Minute)
		if err := k.Sweep(limited); err != nil && ctx.Err() == nil {
			log.Printf("the clean-up of Forgejo users failed and is tried again: %v", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (k *Keeper) usersOf(ctx context.Context, run uuid.UUID) ([]user, error) {
	all, err := k.Admin.users(ctx)
	var own []user
	for _, u := range all {
		if u.run == run {
			own = append(own, u)
		}
	}
	return own, err
}

func (k *Keeper) runs(ctx context.Context, users []user) (map[uuid.UUID]db.ListRunsForCredentialsRow, error) {
	ids := make([]pgtype.UUID, len(users))
	for i, u := range users {
		ids[i] = pg.UUID(u.run)
	}
	rows, err := k.Queries.ListRunsForCredentials(ctx, ids)
	runs := map[uuid.UUID]db.ListRunsForCredentialsRow{}
	for _, row := range rows {
		runs[row.ID.Bytes] = row
	}
	return runs, err
}

func split(repository string) (owner, name string, err error) {
	owner, name, ok := strings.Cut(repository, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", "", fmt.Errorf("%q is not owner/name", repository)
	}
	return owner, name, nil
}

func result(err error) string {
	if err != nil {
		return err.Error()
	}
	return "done"
}
