// Package auditlog copies the audit log, the table events, to object storage
// where nobody can change it for a while, and compares the two (threat T28).
// docs/runbooks/check-audit-log.md says how strong this is.
package auditlog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
)

// Bucket has the copies. It must have object lock with a default retention.
const Bucket = "audit-log"

// An object has one event per line, as JSON. Its key is the first number that
// it can have: one more than the last number of the object before. So each
// object follows from the one before, and two copiers cannot write two
// different ones.
const prefix = "events/"

func key(first int64) string { return fmt.Sprintf("%s%020d.jsonl", prefix, first) }

const (
	perObject   = 500              // events are at most about 20 KiB
	lockTime    = time.Second      // services that write an event wait as long, at most
	storageTime = 30 * time.Second // for one round trip
)

// Copier copies events in the order of their numbers. Its methods are not safe
// for concurrent use.
type Copier struct {
	Pool    *pgxpool.Pool
	Objects *s3.Client

	started bool
	last    int64 // the last number that was copied
}

// Connect opens the database with times in UTC, so that a row always gives the
// same text.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	config.ConnConfig.RuntimeParams["timezone"] = "UTC"
	return pgxpool.NewWithConfig(ctx, config)
}

// Copy stores the events that have no copy yet and returns their number. After
// an error, the next call goes on where this one ended.
func (c *Copier) Copy(ctx context.Context) (copied int, err error) {
	if !c.started {
		if err := c.start(ctx); err != nil {
			return 0, err
		}
	}
	queries := db.New(c.Pool)
	given, err := queries.GetLastEventNumber(ctx)
	if err != nil {
		return 0, err
	}
	if given < c.last {
		return 0, fmt.Errorf("the database has given out numbers up to %d, but event %d is copied already: "+
			"it was replaced by an older one, see docs/runbooks/check-audit-log.md", given, c.last)
	}
	newest, err := queries.GetLastEvent(ctx)
	if err != nil || newest <= c.last {
		return 0, err
	}
	until, err := c.settled(ctx)
	if err != nil {
		return 0, err
	}
	for {
		rows, err := queries.ListEventsForAudit(ctx, db.ListEventsForAuditParams{After: c.last, Until: until, MaxRows: perObject})
		if err != nil || len(rows) == 0 {
			return copied, err
		}
		var lines strings.Builder
		for _, row := range rows {
			lines.WriteString(row.Entry + "\n")
		}
		if err := c.put(ctx, key(c.last+1), lines.String()); err != nil {
			return copied, err
		}
		c.last = rows[len(rows)-1].ID
		copied += len(rows)
	}
}

// settled returns the number of the newest event, such that no event with a
// lower number can still appear. Numbers are given out before the commit, so a
// slow transaction could add one later. The lock waits for all that write.
func (c *Copier) settled(ctx context.Context) (last int64, err error) {
	err = pgx.BeginFunc(ctx, c.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL lock_timeout = %d", lockTime.Milliseconds())); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "LOCK TABLE events IN SHARE MODE"); err != nil {
			return err
		}
		last, err = db.New(tx).GetLastEvent(ctx)
		return err
	})
	return last, err
}

func (c *Copier) put(ctx context.Context, key, body string) error {
	ctx, cancel := context.WithTimeout(ctx, storageTime)
	defer cancel()
	_, err := c.Objects.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(Bucket), Key: aws.String(key), Body: strings.NewReader(body),
		ContentType: aws.String("application/x-ndjson"), IfNoneMatch: aws.String("*"),
	})
	if err != nil {
		// Also after a write that arrived although its answer was lost, or by
		// another copier: look again what is there.
		c.started = false
		return fmt.Errorf("store %s: %w", key, err)
	}
	return nil
}

// start finds out how far the copy is. It asks the storage and not the
// database, whose answer an attacker could have changed.
func (c *Copier) start(ctx context.Context) error {
	if err := c.checkLock(ctx); err != nil {
		return err
	}
	objects, err := c.list(ctx)
	if err != nil {
		return err
	}
	c.last = 0
	if len(objects) > 0 {
		entries, err := c.get(ctx, objects[len(objects)-1])
		if err != nil {
			return err
		}
		c.last = entries[len(entries)-1].id
		differences, err := c.compare(ctx, entries[0].id-1, entries)
		if err != nil {
			return err
		}
		for _, difference := range differences {
			log.Printf("WARNING: %s; run audit-copier verify", difference)
		}
	}
	c.started = true
	log.Printf("the audit log is copied up to event %d", c.last)
	return nil
}

// checkLock refuses a bucket in which a copy could be deleted.
func (c *Copier) checkLock(ctx context.Context) error {
	out, err := c.Objects.GetObjectLockConfiguration(ctx, &s3.GetObjectLockConfigurationInput{Bucket: aws.String(Bucket)})
	if err != nil {
		return fmt.Errorf("the object lock of the bucket %s: %w", Bucket, err)
	}
	if l := out.ObjectLockConfiguration; l == nil || l.ObjectLockEnabled != types.ObjectLockEnabledEnabled ||
		l.Rule == nil || l.Rule.DefaultRetention == nil {
		return fmt.Errorf("the bucket %s has no object lock with a default retention, so copies could be deleted", Bucket)
	}
	return nil
}

// object is the first version of a copy. Later versions and deletions do not
// remove it, but nobody has a reason to make them.
type object struct {
	key, version string
	changed      bool
}

// list returns the copies in order.
func (c *Copier) list(ctx context.Context) ([]object, error) {
	var objects []object
	deleted := map[string]bool{}
	pages := s3.NewListObjectVersionsPaginator(c.Objects, &s3.ListObjectVersionsInput{Bucket: aws.String(Bucket), Prefix: aws.String(prefix)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list the copies: %w", err)
		}
		for _, marker := range page.DeleteMarkers {
			deleted[aws.ToString(marker.Key)] = true
		}
		for _, v := range page.Versions { // by key, and the newest version first
			next := object{key: aws.ToString(v.Key), version: aws.ToString(v.VersionId)}
			if n := len(objects); n > 0 && objects[n-1].key == next.key {
				next.changed = true
				objects[n-1] = next
			} else {
				objects = append(objects, next)
			}
		}
	}
	for i := range objects {
		objects[i].changed = objects[i].changed || deleted[objects[i].key]
	}
	return objects, nil
}

// entry is an event as it was copied, with the JSON of each column.
type entry struct {
	id      int64
	columns map[string]json.RawMessage
}

func parse(line string) (entry, error) {
	var e entry
	if err := json.Unmarshal([]byte(line), &e.columns); err != nil {
		return e, err
	}
	return e, json.Unmarshal(e.columns["id"], &e.id)
}

func (c *Copier) get(ctx context.Context, o object) ([]entry, error) {
	ctx, cancel := context.WithTimeout(ctx, storageTime)
	defer cancel()
	out, err := c.Objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(Bucket), Key: aws.String(o.key), VersionId: aws.String(o.version)})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", o.key, err)
	}
	defer func() { _ = out.Body.Close() }()
	content, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", o.key, err)
	}
	var entries []entry
	for line := range strings.Lines(string(content)) {
		e, err := parse(line)
		if err != nil {
			return nil, fmt.Errorf("%s is not a copy of events: %w", o.key, err)
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%s is empty", o.key)
	}
	return entries, nil
}

// compare returns how the events after a number differ from their copies.
func (c *Copier) compare(ctx context.Context, after int64, copies []entry) ([]string, error) {
	var differences []string
	rows := map[int64]entry{}
	until := copies[len(copies)-1].id
	for next := after; ; {
		page, err := db.New(c.Pool).ListEventsForAudit(ctx, db.ListEventsForAuditParams{After: next, Until: until, MaxRows: perObject})
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		for _, row := range page {
			if rows[row.ID], err = parse(row.Entry); err != nil {
				return nil, err
			}
			next = row.ID
		}
	}
	for _, copied := range copies {
		row, ok := rows[copied.id]
		delete(rows, copied.id)
		if !ok {
			differences = append(differences, fmt.Sprintf("event %d was deleted from the database", copied.id))
			continue
		}
		// Only what the copy has: a column can be new.
		for name, value := range copied.columns {
			if !bytes.Equal(value, row.columns[name]) {
				differences = append(differences, fmt.Sprintf("event %d was changed in the database: %s was %s", copied.id, name, value))
			}
		}
	}
	for id := range rows {
		differences = append(differences, fmt.Sprintf("event %d was added to the database later", id))
	}
	return differences, nil
}

// Verify compares every copy with the database. It returns how many events are
// copied, and what differs.
func (c *Copier) Verify(ctx context.Context) (copied int, differences []string, err error) {
	if err := c.checkLock(ctx); err != nil {
		return 0, nil, err
	}
	objects, err := c.list(ctx)
	if err != nil {
		return 0, nil, err
	}
	var last int64
	for _, o := range objects {
		if o.changed {
			differences = append(differences, o.key+" was written again or deleted; its first version is compared")
		}
		if o.key != key(last+1) {
			differences = append(differences, fmt.Sprintf("%s does not follow event %d: a copy is missing", o.key, last))
			if last, err = before(o.key); err != nil {
				return copied, differences, err
			}
		}
		entries, err := c.get(ctx, o)
		if err != nil {
			return copied, differences, err
		}
		found, err := c.compare(ctx, last, entries)
		if err != nil {
			return copied, differences, err
		}
		differences = append(differences, found...)
		copied += len(entries)
		last = entries[len(entries)-1].id
	}
	return copied, differences, nil
}

// before returns the number before the first one that an object can have.
func before(key string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(key, prefix), ".jsonl"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s is not a copy of events", key)
	}
	return n - 1, nil
}

// IsBusy tells whether an error only means that somebody writes events right
// now or that another copier was first. The next round will do.
func IsBusy(err error) bool {
	var answer interface{ SQLState() string }
	if errors.As(err, &answer) && answer.SQLState() == "55P03" { // lock_not_available
		return true
	}
	var api smithy.APIError
	return errors.As(err, &api) && api.ErrorCode() == "PreconditionFailed"
}
