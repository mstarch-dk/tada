package review

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"connectrpc.com/connect"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/artifact"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/pg"
	"tada/internal/rpc"
)

// typeShown is the artifact with the findings for the approver. Its object is
// under changes/, the one place with work of a run that the service api can read.
const typeShown = "change_review"

// Store keeps the findings for the person who decides, as an artifact of the step
// that delivers the change. It can be repeated.
func Store(ctx context.Context, q *db.Queries, objects *s3.Client, bucket string, run, step uuid.UUID, found artifact.ReviewFindings) error {
	data, err := json.Marshal(found)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	key := fmt.Sprintf("changes/%s/review/%s.json", run, hex.EncodeToString(sum[:]))
	if _, err := objects.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket), Key: aws.String(key), Body: bytes.NewReader(data), ContentType: aws.String("application/json"),
	}); err != nil {
		return fmt.Errorf("store the findings for the approver: %w", err)
	}
	_, err = q.CreateArtifactIfNew(ctx, db.CreateArtifactIfNewParams{
		StepID: pg.UUID(step), Type: typeShown, ObjectKey: key, Sha256: hex.EncodeToString(sum[:]), SizeBytes: int64(len(data)),
	})
	return err
}

// ChangeAPI is the ChangeService of promotion.API, and adds the findings to a
// change. Only the service api has it.
type ChangeAPI struct {
	tadav1connect.ChangeServiceHandler
	Pool    *pgxpool.Pool
	Objects *s3.Client
	Bucket  string
}

// GetChange implements tadav1connect.ChangeServiceHandler.
func (a ChangeAPI) GetChange(ctx context.Context, req *connect.Request[tadav1.GetChangeRequest]) (*connect.Response[tadav1.GetChangeResponse], error) {
	answer, err := a.ChangeServiceHandler.GetChange(ctx, req)
	if err != nil {
		return answer, err
	}
	if err := a.addHandedIn(ctx, req.Msg.RunId, answer.Msg); err != nil {
		return nil, rpc.Internal("changes: the handed in reviews of run "+req.Msg.RunId, err)
	}
	if !looked(answer.Msg.Review) {
		return answer, nil
	}
	found, err := a.read(ctx, req.Msg.RunId, answer.Msg.Tree)
	if err != nil {
		return nil, rpc.Internal("changes: the findings of run "+req.Msg.RunId, err)
	}
	if found != nil {
		Show(answer.Msg.Review, *found)
	}
	return answer, nil
}

// read returns nil if no findings are stored, as for a run from before this.
func (a ChangeAPI) read(ctx context.Context, id, tree string) (*artifact.ReviewFindings, error) {
	run, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	stored, err := db.New(a.Pool).GetEvidence(ctx, db.GetEvidenceParams{RunID: pg.UUID(run), Types: []string{typeShown}})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	object, err := a.Objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(a.Bucket), Key: aws.String(stored.ObjectKey)})
	if err != nil {
		return nil, fmt.Errorf("object %s: %w", stored.ObjectKey, err)
	}
	defer func() { _ = object.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(object.Body, 32<<20)) // as internal/artifact
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != stored.Sha256 {
		return nil, fmt.Errorf("the object %s is not the one that was stored", stored.ObjectKey)
	}
	var found artifact.ReviewFindings
	if err := json.Unmarshal(data, &found); err != nil {
		return nil, err
	}
	if found.Tree != tree {
		return nil, fmt.Errorf("the object %s is about the tree %s, and not %s", stored.ObjectKey, found.Tree, tree)
	}
	return &found, nil
}

// looked: there is a review that says something.
func looked(r *tadav1.Review) bool { return r.GetResult() == "passed" || r.GetResult() == "blocked" }

// Show adds the words of the reviewer to what the approver sees. It is here and
// not in internal/promotion, because nothing that writes to GitHub can read
// findings (threat T20). A change that no reviewer has looked at gets none.
func Show(to *tadav1.Review, found artifact.ReviewFindings) {
	if !looked(to) {
		return
	}
	to.Tree, to.Summary, to.NotChecked = found.Tree, found.Summary, found.NotChecked
	to.Findings = nil
	for _, blocks := range []bool{true, false} { // what blocks comes first
		for _, f := range found.Findings {
			if f.Blocks == blocks {
				to.Findings = append(to.Findings, &tadav1.ReviewFinding{
					Severity: f.Severity, Blocks: f.Blocks, Title: f.Title, Explanation: f.Explanation, File: f.File, Line: int32(f.Line), //nolint:gosec // of a file of at most 10 MB
				})
			}
		}
	}
	for _, answer := range to.Warnings {
		if at := slices.IndexFunc(found.Warnings, func(w artifact.WarningReview) bool { return w.Gate == answer.Gate }); at >= 0 {
			answer.Answered, answer.Acceptable, answer.Explanation = true, found.Warnings[at].Acceptable, found.Warnings[at].Explanation
		}
	}
}
