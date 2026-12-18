package hello

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

var input = Input{Name: "tada", Repository: "acme/go-stockroom"}

func TestWorkflowRetriesActivity(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	var activities *Activities
	env.OnActivity(activities.Record, mock.Anything, input).Return(errors.New("not now")).Once()
	env.OnActivity(activities.Record, mock.Anything, input).Return(nil).Once()

	env.ExecuteWorkflow(Workflow, input)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

// TestReplay runs the current workflow code against a recorded history. It
// fails when the code would make other decisions than that run did, which would
// break workflows that are running during a deploy. Then use workflow.GetVersion
// to keep the old behaviour; do not record a new history over this one.
// testdata/README.md says how to add one.
func TestReplay(t *testing.T) {
	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(Workflow)
	if err := replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/history-v1.json"); err != nil {
		t.Fatal(err)
	}
}

func TestCreateBranch(t *testing.T) {
	for _, test := range []struct {
		status    int
		ok, retry bool
	}{
		{status: http.StatusCreated, ok: true},
		{status: http.StatusConflict, ok: true}, // from an earlier attempt
		{status: http.StatusUnauthorized},
		{status: http.StatusNotFound},
		{status: http.StatusServiceUnavailable, retry: true},
	} {
		t.Run(http.StatusText(test.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Method + " " + r.URL.Path; got != "POST /api/v1/repos/acme/go-stockroom/branches" {
					t.Errorf("request is %s", got)
				}
				if got := r.Header.Get("Authorization"); got != "token secret" {
					t.Errorf("authorization is %q", got)
				}
				w.WriteHeader(test.status)
			}))
			defer server.Close()

			err := Forgejo{URL: server.URL, Token: "secret"}.CreateBranch(context.Background(), input.Repository, "b", "main")
			if (err == nil) != test.ok {
				t.Fatalf("error is %v", err)
			}
			var application *temporal.ApplicationError
			final := errors.As(err, &application) && application.NonRetryable()
			if err != nil && final == test.retry {
				t.Errorf("want retry %v for %v", test.retry, err)
			}
		})
	}
}

func TestStartHelloRejectsBadInput(t *testing.T) {
	for _, req := range []*tadav1.StartHelloRequest{
		{Repository: "acme/go-stockroom"},
		{Name: "tada"},
		{Name: "tada", Repository: "go-stockroom"},
		{Name: "tada", Repository: "acme/../../admin"},
		{Name: "tada", Repository: "acme/.."},
		{Name: "tada", Repository: "acme/go-stockroom?x=/y"},
	} {
		_, err := (&API{}).StartHello(context.Background(), connect.NewRequest(req))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%v: error is %v", req, err)
		}
	}
}
