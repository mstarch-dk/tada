package modelgateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"

	"tada/internal/redact"
	"tada/internal/runtoken"
)

// Bucket has the recorded requests and answers.
const Bucket = "recorded-activities"

// Values of recorded_activities.kind.
const (
	kindRequest = "model_request"
	kindAnswer  = "model_response"
)

const storageTime = 30 * time.Second // to write or read one object

var errNotRecorded = errors.New("this request is not in the recording")

// Objects is object storage.
type Objects interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
}

// S3 is the Objects of the service.
type S3 struct{ Client *s3.Client }

// Put implements Objects.
func (s S3) Put(ctx context.Context, key string, data []byte) error {
	_, err := s.Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(Bucket), Key: aws.String(key), Body: bytes.NewReader(data), ContentType: aws.String("application/json"),
	})
	return err
}

// Get implements Objects.
func (s S3) Get(ctx context.Context, key string) ([]byte, error) {
	out, err := s.Client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(Bucket), Key: aws.String(key)})
	if err != nil {
		return nil, err
	}
	defer func() { _ = out.Body.Close() }()
	return io.ReadAll(io.LimitReader(out.Body, maxAnswer))
}

// record is send, and stores the request and the answer without secrets.
func (g *Gateway) record(ctx context.Context, claims runtoken.Claims, token string, id uuid.UUID, p prepared) ([]byte, Result, *refusal) {
	secrets, err := g.secrets(token)
	if err == nil {
		// Before the call is sent, so that a problem costs nothing.
		err = g.store(ctx, claims, id, kindRequest, p.req, secrets)
	}
	if err != nil {
		return nil, Result{Err: "the request cannot be recorded: " + shorten(err.Error())},
			&refusal{status: http.StatusServiceUnavailable, message: "the request cannot be recorded, so it was not sent"}
	}
	answer, result, failure := g.send(ctx, p)
	if failure != nil {
		return nil, result, failure // nothing to replay: the agent asks again or ends
	}
	// An answer that is missing in the recording would only be noticed in the
	// replay. So the call fails, although it was paid for.
	if err := g.store(ctx, claims, id, kindAnswer, json.RawMessage(answer), secrets); err != nil {
		result.Err = "the answer cannot be recorded: " + shorten(err.Error())
		return nil, result, &refusal{status: http.StatusServiceUnavailable, message: "the answer cannot be recorded"}
	}
	return answer, result, nil
}

// store writes one redacted object, and then its row. The key starts with the
// run and the step, so an object whose row is missing can still be found.
func (g *Gateway) store(ctx context.Context, claims runtoken.Claims, id uuid.UUID, kind string, content any, secrets []string) error {
	// Also when the agent no longer waits.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storageTime)
	defer cancel()
	redacted, err := redact.Value(content, secrets)
	if err != nil {
		return err
	}
	data, err := encode(redacted)
	if err != nil {
		return err
	}
	o := Object{Kind: kind, Key: fmt.Sprintf("%s/%s/%s/%s.json", claims.RunID, claims.StepID, id, kind), SHA256: hash(data), Size: int64(len(data))}
	if kind == kindRequest {
		if o.Match, err = matchHash(redacted); err != nil {
			return err
		}
	}
	if err := g.Objects.Put(ctx, o.Key, data); err != nil {
		return err
	}
	return g.Store.Record(ctx, claims.StepID, id, o)
}

// replay gives the answer that an earlier run got to the same request. It has
// no way to a provider.
func (g *Gateway) replay(ctx context.Context, claims runtoken.Claims, token string, p prepared) ([]byte, Result, *refusal) {
	ctx, cancel := context.WithTimeout(ctx, storageTime)
	defer cancel()
	answer, match, err := g.recorded(ctx, claims, token, p.req)
	switch {
	case errors.Is(err, errNotRecorded):
		// Not a status that clients try again.
		message := fmt.Sprintf("%s of run %s, and replay never asks a provider (hash %s)", err, claims.RecordedRun, match)
		return nil, Result{Err: message}, &refusal{status: http.StatusBadRequest, message: message}
	case err != nil:
		return nil, Result{Err: "the recording cannot be read: " + shorten(err.Error())},
			&refusal{status: http.StatusServiceUnavailable, message: "the recording cannot be read"}
	}
	return p.offline(answer)
}

func (g *Gateway) recorded(ctx context.Context, claims runtoken.Claims, token string, req Request) (Answer, string, error) {
	secrets, err := g.secrets(token)
	if err != nil {
		return Answer{}, "", err
	}
	redacted, err := redact.Value(req, secrets)
	if err != nil {
		return Answer{}, "", err
	}
	match, err := matchHash(redacted)
	if err != nil {
		return Answer{}, "", err
	}
	o, err := g.Store.Recorded(ctx, claims.RunID, claims.RecordedRun, match)
	if err != nil {
		return Answer{}, match, err
	}
	data, err := g.Objects.Get(ctx, o.Key)
	if err != nil {
		return Answer{}, match, err
	}
	if hash(data) != o.SHA256 {
		return Answer{}, match, fmt.Errorf("%s is not what was recorded", o.Key)
	}
	answer, err := decodeMessages(data)
	if err == nil && answer.Usage == nil {
		err = fmt.Errorf("%s has no usage", o.Key)
	}
	return answer, match, err
}

// secrets are the values that must not be stored and that the gateway knows:
// the token of the run and the keys of all providers.
func (g *Gateway) secrets(token string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(g.Keys, "*.key"))
	if err != nil {
		return nil, err
	}
	secrets := []string{token}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if key := strings.TrimSpace(string(data)); key != "" {
			secrets = append(secrets, key)
		}
	}
	return secrets, nil
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
