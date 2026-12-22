//go:build auditlog

// Tests on a real Postgres and MinIO. Run them with `make audit-test`, which
// starts throwaway ones: they delete the audit log.
package auditlog

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The local users of buckets.sh, as in compose.
func storage(user, secret string) *s3.Client {
	return s3.New(s3.Options{
		BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(user, secret, ""),
	})
}

type world struct {
	*testing.T
	service, admin *pgxpool.Pool
	objects        *s3.Client // of the administrator
	audit          *pgxpool.Pool
}

func newWorld(t *testing.T) world {
	t.Helper()
	connect := func(variable string) *pgxpool.Pool {
		pool, err := Connect(t.Context(), os.Getenv(variable))
		require.NoError(t, err)
		t.Cleanup(pool.Close)
		return pool
	}
	w := world{t, connect("DATABASE_URL"), connect("ADMIN_DATABASE_URL"), storage("tada", "tada-minio"), connect("AUDIT_DATABASE_URL")}
	w.exec(w.admin, "TRUNCATE events RESTART IDENTITY CASCADE")
	pages := s3.NewListObjectVersionsPaginator(w.objects, &s3.ListObjectVersionsInput{Bucket: aws.String(Bucket)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(t.Context())
		require.NoError(t, err)
		for _, v := range page.Versions {
			w.deleteVersion(v.Key, v.VersionId)
		}
		for _, marker := range page.DeleteMarkers {
			w.deleteVersion(marker.Key, marker.VersionId)
		}
	}
	return w
}

func (w world) deleteVersion(key, version *string) {
	w.Helper()
	_, err := w.objects.DeleteObject(w.Context(), &s3.DeleteObjectInput{
		Bucket: aws.String(Bucket), Key: key, VersionId: version, BypassGovernanceRetention: aws.Bool(true),
	})
	require.NoError(w, err)
}

func (w world) copier() *Copier {
	return &Copier{Pool: w.audit, Objects: storage("audit-copier", "audit-copier-minio")}
}

func (w world) exec(pool *pgxpool.Pool, sql string, args ...any) {
	w.Helper()
	_, err := pool.Exec(w.Context(), sql, args...)
	require.NoError(w, err)
}

const insert = "INSERT INTO events (type, service, data) SELECT 'test', 'api', jsonb_build_object('n', n, 'text', E'a\\nb') FROM generate_series(1, $1::integer) n"

func (w world) copy(c *Copier, want int) {
	w.Helper()
	copied, err := c.Copy(w.Context())
	require.NoError(w, err)
	require.Equal(w, want, copied)
}

func (w world) verify(want ...string) {
	w.Helper()
	_, differences, err := w.copier().Verify(w.Context())
	require.NoError(w, err)
	all := strings.Join(differences, "\n")
	require.Len(w, differences, len(want), all)
	for _, text := range want {
		require.Contains(w, all, text)
	}
}

func TestCopy(t *testing.T) {
	w := newWorld(t)
	c := w.copier()
	w.copy(c, 0)
	w.exec(w.service, insert, perObject+1)
	w.copy(c, perObject+1)
	w.copy(c, 0)
	w.exec(w.service, insert, 1)
	w.copy(w.copier(), 1) // after a restart
	objects, err := c.list(t.Context())
	require.NoError(t, err)
	require.Len(t, objects, 3)
	w.verify()

	// The first copier does not know of the third object.
	w.exec(w.service, insert, 1)
	_, err = c.Copy(t.Context())
	require.True(t, IsBusy(err), "%v", err)
	w.copy(c, 1)
	w.verify()
}

// TestSlowTransaction: an event with a lower number commits after a higher one.
func TestSlowTransaction(t *testing.T) {
	w := newWorld(t)
	c := w.copier()
	tx, err := w.service.Begin(t.Context())
	require.NoError(t, err)
	_, err = tx.Exec(t.Context(), insert, 1)
	require.NoError(t, err)
	w.exec(w.service, insert, 1)

	_, err = c.Copy(t.Context())
	require.True(t, IsBusy(err), "%v", err)
	// A service that writes meanwhile waits for the lock, but not longer.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = w.service.Exec(ctx, insert, 1)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(t.Context()))
	w.copy(c, 3)

	// A number of a transaction that was undone is no difference.
	tx, err = w.service.Begin(t.Context())
	require.NoError(t, err)
	_, err = tx.Exec(t.Context(), insert, 1)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback(t.Context()))
	w.exec(w.service, insert, 1)
	w.copy(c, 1)
	w.verify()
}

// TestVerify changes the database as somebody with the role for migrations can.
func TestVerify(t *testing.T) {
	w := newWorld(t)
	w.exec(w.service, insert, 6)
	w.exec(w.admin, "DELETE FROM events WHERE id = 5") // like one that was undone
	w.copy(w.copier(), 5)
	w.exec(w.admin, "ALTER TABLE events ADD COLUMN later text")
	w.verify()
	w.exec(w.admin, "ALTER TABLE events DROP COLUMN later")

	w.exec(w.admin, `UPDATE events SET data = '{"n": 2}' WHERE id = 2`)
	w.exec(w.admin, "DELETE FROM events WHERE id IN (3, 4)")
	w.exec(w.admin, "INSERT INTO events (id, type, service) OVERRIDING SYSTEM VALUE VALUES (5, 'test', 'api')")
	w.verify("event 2 was changed in the database: data", "event 3 was deleted", "event 4 was deleted", "event 5 was added")
}

// TestOlderDatabase: after a restore, numbers would be given out again.
func TestOlderDatabase(t *testing.T) {
	w := newWorld(t)
	w.exec(w.service, insert, 5)
	w.copy(w.copier(), 5)
	w.exec(w.admin, "TRUNCATE events RESTART IDENTITY CASCADE")
	w.exec(w.service, insert, 2)
	_, err := w.copier().Copy(t.Context())
	require.ErrorContains(t, err, "replaced by an older one")

	w.exec(w.admin, "ALTER TABLE events ALTER COLUMN id RESTART WITH 6") // as in the runbook
	w.exec(w.service, insert, 1)
	w.copy(w.copier(), 1)
}

// TestWriteOnce tries to remove a copy with every user of the storage.
func TestWriteOnce(t *testing.T) {
	w := newWorld(t)
	w.exec(w.service, insert, 2)
	w.copy(w.copier(), 2)
	objects, err := w.copier().list(t.Context())
	require.NoError(t, err)
	require.Len(t, objects, 1)
	o := objects[0]
	bucket, name, version := aws.String(Bucket), aws.String(o.key), aws.String(o.version)

	denied := func(what string, err error) {
		t.Helper()
		var answer smithy.APIError
		require.ErrorAs(t, err, &answer, what)
		require.Contains(t, []string{"AccessDenied", "InvalidRequest"}, answer.ErrorCode(), "%s: %v", what, err)
	}
	for user, client := range map[string]*s3.Client{
		"tada":                w.objects,
		"audit-copier":        storage("audit-copier", "audit-copier-minio"),
		"orchestrator-worker": storage("orchestrator-worker", "orchestrator-worker-minio"),
	} {
		_, err := client.DeleteObject(t.Context(), &s3.DeleteObjectInput{Bucket: bucket, Key: name, VersionId: version})
		denied(user+" deletes the version", err)
		if user == "tada" {
			continue // the administrator may ask to go around the retention, see the runbook
		}
		_, err = client.DeleteObject(t.Context(), &s3.DeleteObjectInput{Bucket: bucket, Key: name, VersionId: version, BypassGovernanceRetention: aws.Bool(true)})
		denied(user+" deletes the version in spite of the retention", err)
		_, err = client.DeleteObject(t.Context(), &s3.DeleteObjectInput{Bucket: bucket, Key: name})
		denied(user+" hides the object", err)
		_, err = client.PutObjectRetention(t.Context(), &s3.PutObjectRetentionInput{Bucket: bucket, Key: name, VersionId: version,
			BypassGovernanceRetention: aws.Bool(true),
			Retention:                 &types.ObjectLockRetention{Mode: types.ObjectLockRetentionModeGovernance, RetainUntilDate: aws.Time(time.Now().Add(time.Minute))}})
		denied(user+" shortens the retention", err)
		_, err = client.PutObjectLockConfiguration(t.Context(), &s3.PutObjectLockConfigurationInput{Bucket: bucket,
			ObjectLockConfiguration: &types.ObjectLockConfiguration{ObjectLockEnabled: types.ObjectLockEnabledEnabled}})
		denied(user+" ends the retention of the bucket", err)
	}

	// The copier can write over its own object, but the first version stays,
	// and verify finds both that and a deletion.
	_, err = storage("audit-copier", "audit-copier-minio").PutObject(t.Context(), &s3.PutObjectInput{Bucket: bucket, Key: name, Body: strings.NewReader("{}")})
	require.NoError(t, err)
	w.verify("written again or deleted")
	_, err = w.objects.DeleteObject(t.Context(), &s3.DeleteObjectInput{Bucket: bucket, Key: name})
	require.NoError(t, err)
	w.verify("written again or deleted")
	w.exec(w.service, insert, 1)
	w.copy(w.copier(), 1)
}

// TestDeleteThroughAnotherBucket: orchestrator-worker may delete in two other
// buckets. A key such as ../audit-log/x must not lead from there to a locked
// copy, also not in a request for several objects (SN-2026-020 of the fork).
func TestDeleteThroughAnotherBucket(t *testing.T) {
	w := newWorld(t)
	w.exec(w.service, insert, perObject+1)
	w.copy(w.copier(), perObject+1)
	// The storage keeps a large copy and one with a second version differently.
	before, err := w.copier().list(t.Context())
	require.NoError(t, err)
	require.Len(t, before, 2)
	_, err = w.copier().Objects.PutObject(t.Context(), &s3.PutObjectInput{Bucket: aws.String(Bucket), Key: aws.String(before[1].key), Body: strings.NewReader("{}")})
	require.NoError(t, err)
	before[1].changed = true
	w.verify("written again or deleted")
	worker := storage("orchestrator-worker", "orchestrator-worker-minio")

	// The answer alone is not enough, so each attempt also reads the copies.
	attempt := func(what, bucket string, keys ...types.ObjectIdentifier) {
		t.Helper()
		answer, err := worker.DeleteObjects(t.Context(), &s3.DeleteObjectsInput{
			Bucket: aws.String(bucket), Delete: &types.Delete{Objects: keys}, BypassGovernanceRetention: aws.Bool(true),
		})
		if err != nil {
			var refused smithy.APIError
			assert.ErrorAs(t, err, &refused, "%s in %s: no answer", what, bucket)
		} else {
			assert.Empty(t, answer.Deleted, "%s in %s: reported as deleted", what, bucket)
			assert.Len(t, answer.Errors, len(keys), "%s in %s", what, bucket)
		}
		after, err := w.copier().list(t.Context())
		assert.NoError(t, err, "%s in %s", what, bucket)
		assert.Equal(t, before, after, "%s in %s: the copies changed", what, bucket)
		_, differences, err := w.copier().Verify(t.Context())
		assert.NoError(t, err, "%s in %s: the copies cannot be read", what, bucket)
		assert.Len(t, differences, 1, "%s in %s", what, bucket) // the second version from above
	}
	var plain, versions, outside, outsideVersions []types.ObjectIdentifier
	for _, o := range before {
		plain = append(plain, types.ObjectIdentifier{Key: aws.String(o.key)})
		versions = append(versions, types.ObjectIdentifier{Key: aws.String(o.key), VersionId: aws.String(o.version)})
		key := aws.String("../" + Bucket + "/" + o.key)
		outside = append(outside, types.ObjectIdentifier{Key: key})
		outsideVersions = append(outsideVersions, types.ObjectIdentifier{Key: key, VersionId: aws.String(o.version)})
	}
	attempt("objects", Bucket, plain...)
	attempt("versions", Bucket, versions...)
	for _, bucket := range []string{"artifacts", "recorded-activities"} { // where it may delete
		attempt("versions through another bucket", bucket, outsideVersions...)
		settings := aws.String("../.minio.sys/buckets/" + Bucket + "/.metadata.bin")
		attempt("the settings of the bucket", bucket, types.ObjectIdentifier{Key: settings}, types.ObjectIdentifier{Key: settings, VersionId: aws.String("null")})
		attempt("objects through another bucket", bucket, outside...)
	}
}

// TestBucketWithoutLock: in a hosted environment, a person makes the bucket.
func TestBucketWithoutLock(t *testing.T) {
	w := newWorld(t)
	set := func(rule *types.ObjectLockRule) {
		t.Helper()
		_, err := w.objects.PutObjectLockConfiguration(context.Background(), &s3.PutObjectLockConfigurationInput{Bucket: aws.String(Bucket),
			ObjectLockConfiguration: &types.ObjectLockConfiguration{ObjectLockEnabled: types.ObjectLockEnabledEnabled, Rule: rule}})
		require.NoError(t, err)
	}
	set(nil)
	defer set(&types.ObjectLockRule{DefaultRetention: &types.DefaultRetention{Mode: types.ObjectLockRetentionModeGovernance, Days: aws.Int32(30)}})
	_, err := w.copier().Copy(t.Context())
	require.ErrorContains(t, err, "no object lock")
}
