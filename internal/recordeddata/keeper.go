// Package recordeddata decides who may read what runs have left behind, and
// deletes it when its time is over (threat T13, ADR-0027).
package recordeddata

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/agentrun"
	"tada/internal/gen/db"
	"tada/internal/modelgateway"
	"tada/internal/promotion"
)

// Interval between two rounds. The times are in days, so an hour is exact enough.
const Interval = time.Hour

// Keeper deletes expired data. Two at the same time do no harm.
type Keeper struct {
	Pool    *pgxpool.Pool
	Objects *s3.Client
	// Branches deletes the branches of deleted runs in staging; nil: nothing.
	Branches Branches
	// Interval between two rounds; zero means the constant.
	Interval time.Duration
}

// Branches are those of runs in staging (runcreds.Keeper).
type Branches interface {
	DeleteBranches(ctx context.Context) error
}

// Run works until the context ends.
func (k *Keeper) Run(ctx context.Context) {
	for {
		if err := k.Round(ctx); err != nil && ctx.Err() == nil {
			log.Printf("delete expired data: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cmp.Or(k.Interval, Interval)):
		}
	}
}

// Round deletes what has expired. The rows go last: they are how the next round
// finds what a crash left behind.
func (k *Keeper) Round(ctx context.Context) error {
	q := db.New(k.Pool)
	var failed []error
	transcripts, err := q.ListExpiredTranscripts(ctx)
	failed = append(failed, err)
	for _, run := range transcripts {
		failed = append(failed, about(run, k.transcript(ctx, q, run)))
	}
	runs, err := q.ListExpiredRuns(ctx)
	failed = append(failed, err)
	for _, run := range runs {
		failed = append(failed, about(run, k.run(ctx, q, run)))
	}
	items, err := q.DeleteUntouchedWorkItems(ctx)
	if items > 0 {
		log.Printf("deleted %d work items that have no run any more", items)
	}
	failed = append(failed, err)
	// After the runs, and in every round: the database must know a run as
	// deleted first, and a crash leaves branches that the next round finds.
	if k.Branches != nil {
		failed = append(failed, k.Branches.DeleteBranches(ctx))
	}
	return errors.Join(failed...)
}

func about(run pgtype.UUID, err error) error {
	if err != nil {
		err = fmt.Errorf("run %s: %w", uuid.UUID(run.Bytes), err)
	}
	return err
}

func (k *Keeper) transcript(ctx context.Context, q *db.Queries, run pgtype.UUID) error {
	if err := k.recordings(ctx, q, run); err != nil {
		return err
	}
	deleted, err := q.DeleteTranscript(ctx, run)
	if deleted > 0 {
		log.Printf("deleted the transcript of run %s", uuid.UUID(run.Bytes))
	}
	return err
}

// recordings are in the bucket by the run (calls of models) or by the step
// (events of agents). Whole prefixes are deleted, because an object can have no
// row after a crash.
func (k *Keeper) recordings(ctx context.Context, q *db.Queries, run pgtype.UUID) error {
	prefixes, err := prefixes(ctx, q, run)
	if err != nil {
		return err
	}
	return k.remove(ctx, modelgateway.Bucket, prefixes...)
}

// prefixes of a run and its steps.
func prefixes(ctx context.Context, q *db.Queries, run pgtype.UUID) ([]string, error) {
	steps, err := q.ListStepIDs(ctx, run)
	if err != nil {
		return nil, err
	}
	found := []string{uuid.UUID(run.Bytes).String() + "/"}
	for _, step := range steps {
		found = append(found, uuid.UUID(step.Bytes).String()+"/")
	}
	return found, nil
}

func (k *Keeper) run(ctx context.Context, q *db.Queries, run pgtype.UUID) error {
	if err := k.recordings(ctx, q, run); err != nil { // again: the transcript has perhaps just expired too
		return err
	}
	own, err := prefixes(ctx, q, run)
	if err != nil {
		return err
	}
	if err := k.remove(ctx, agentrun.Bucket, append(own, promotion.Prefix+uuid.UUID(run.Bytes).String()+"/")...); err != nil {
		return err
	}
	// The results of the tests of main have a key of their own.
	keys, err := q.ListArtifactKeys(ctx, run)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := k.delete(ctx, agentrun.Bucket, key); err != nil {
			return err
		}
	}
	deleted, err := q.DeleteExpiredRun(ctx, run)
	if err == nil && !deleted {
		err = errors.New("the database did not delete it, because its time is not over")
	}
	if err == nil {
		log.Printf("deleted the run %s", uuid.UUID(run.Bytes))
	}
	return err
}

func (k *Keeper) remove(ctx context.Context, bucket string, prefixes ...string) error {
	for _, prefix := range prefixes {
		if len(prefix) < len(uuid.Nil.String()) || !strings.HasSuffix(prefix, "/") {
			return fmt.Errorf("%q does not name one run or step", prefix) // it would delete the data of others
		}
		pages := s3.NewListObjectsV2Paginator(k.Objects, &s3.ListObjectsV2Input{Bucket: aws.String(bucket), Prefix: aws.String(prefix)})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				return fmt.Errorf("list %s/%s: %w", bucket, prefix, err)
			}
			for _, object := range page.Contents {
				if err := k.delete(ctx, bucket, aws.ToString(object.Key)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// delete also succeeds if there is no such object.
func (k *Keeper) delete(ctx context.Context, bucket, key string) error {
	if _, err := k.Objects.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)}); err != nil {
		return fmt.Errorf("delete %s/%s: %w", bucket, key, err)
	}
	return nil
}
