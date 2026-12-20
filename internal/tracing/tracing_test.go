package tracing

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// TestOneTrace plays three services that know only the ids of a run and a step.
func TestOneTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(newProvider("test", sdktrace.WithSpanProcessor(recorder)))
	run, step := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	_, end := Run(t.Context(), run, "start")
	end(nil)
	_, end = Step(t.Context(), run, step, "model call")
	end(errors.New("secret detail"))
	now := time.Now()
	Finish(t.Context(), Past{ID: run, Name: "run", Start: now.Add(-time.Hour), End: now},
		[]Past{{ID: step, Name: "implement", Start: now.Add(-time.Minute), End: now}})

	spans := map[string]sdktrace.ReadOnlySpan{}
	for _, span := range recorder.Ended() {
		spans[span.Name()] = span
		assert.Equal(t, strings.ReplaceAll(run.String(), "-", ""), span.SpanContext().TraceID().String())
	}
	require.Len(t, spans, 4)
	assert.False(t, spans["run"].Parent().IsValid())
	for child, parent := range map[string]string{"start": "run", "implement": "run", "model call": "implement"} {
		assert.Equal(t, spans[parent].SpanContext().SpanID(), spans[child].Parent().SpanID(), child)
	}
	assert.NotEqual(t, spans["start"].SpanContext().SpanID(), spans["model call"].SpanContext().SpanID())
	assert.Equal(t, time.Hour, spans["run"].EndTime().Sub(spans["run"].StartTime()))
	assert.Equal(t, sdktrace.Status{Code: codes.Error}, spans["model call"].Status(), "the error can have text of a sandbox")
}
