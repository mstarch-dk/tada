// Package tracing gives each run one trace through all services. The ids follow
// from those of the run and its steps. So a service needs no header to add to
// the trace, and a sandbox cannot bring one that leads somewhere else.
package tracing

import (
	"context"
	"crypto/rand"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Start sends the spans of this process to OTEL_EXPORTER_OTLP_ENDPOINT. Without
// it, all spans are dropped. Call stop before the process ends.
func Start(ctx context.Context, service string) (stop func(), err error) {
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
		return func() {}, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { log.Printf("traces: %v", err) }))
	provider := newProvider(service, sdktrace.WithBatcher(exporter))
	otel.SetTracerProvider(provider)
	return func() {
		limited, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := provider.Shutdown(limited); err != nil {
			log.Printf("traces: %v", err)
		}
	}, nil
}

func newProvider(service string, options ...sdktrace.TracerProviderOption) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(append(options,
		sdktrace.WithIDGenerator(ids{}),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))),
	)...)
}

// Run starts a span below a run.
func Run(ctx context.Context, run uuid.UUID, name string, attributes ...attribute.KeyValue) (context.Context, func(error)) {
	return below(ctx, run, run, name, attributes)
}

// Step starts a span below a step of a run.
func Step(ctx context.Context, run, step uuid.UUID, name string, attributes ...attribute.KeyValue) (context.Context, func(error)) {
	return below(ctx, run, step, name, attributes)
}

func below(ctx context.Context, run, parent uuid.UUID, name string, attributes []attribute.KeyValue) (context.Context, func(error)) {
	ctx = trace.ContextWithRemoteSpanContext(ctx, spanContext(run, parent))
	ctx, span := tracer().Start(ctx, name, trace.WithAttributes(attributes...))
	return ctx, func(err error) {
		if err != nil {
			span.SetStatus(codes.Error, "") // an error can have text from a sandbox
		}
		span.End()
	}
}

// Past is a run or a step that has ended.
type Past struct {
	ID         uuid.UUID
	Name       string
	Start, End time.Time
	Failed     bool
	Attributes []attribute.KeyValue
}

// Finish adds the spans to which the others belong: the run and its steps. Their
// ids are fixed, so calling it again does not add others.
func Finish(ctx context.Context, run Past, steps []Past) {
	root := trace.ContextWithSpanContext(ctx, trace.SpanContext{})
	record(context.WithValue(root, key{}, spanContext(run.ID, run.ID)), run)
	for _, step := range steps {
		below := trace.ContextWithRemoteSpanContext(ctx, spanContext(run.ID, run.ID))
		record(context.WithValue(below, key{}, spanContext(run.ID, step.ID)), step)
	}
}

func record(ctx context.Context, p Past) {
	_, span := tracer().Start(ctx, p.Name, trace.WithTimestamp(p.Start), trace.WithAttributes(p.Attributes...))
	if p.Failed {
		span.SetStatus(codes.Error, "")
	}
	span.End(trace.WithTimestamp(p.End))
}

func tracer() trace.Tracer { return otel.Tracer("tada") }

func spanContext(run, parent uuid.UUID) trace.SpanContext {
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID(run), SpanID: trace.SpanID(parent[8:]), TraceFlags: trace.FlagsSampled, Remote: true,
	})
}

// ids are random, unless the context has one under key.
type (
	ids struct{}
	key struct{}
)

func (g ids) NewIDs(ctx context.Context) (trace.TraceID, trace.SpanID) {
	if fixed, ok := ctx.Value(key{}).(trace.SpanContext); ok {
		return fixed.TraceID(), fixed.SpanID()
	}
	var id trace.TraceID
	_, _ = rand.Read(id[:])
	return id, g.NewSpanID(ctx, id)
}

func (ids) NewSpanID(ctx context.Context, _ trace.TraceID) trace.SpanID {
	if fixed, ok := ctx.Value(key{}).(trace.SpanContext); ok {
		return fixed.SpanID()
	}
	var id trace.SpanID
	_, _ = rand.Read(id[:])
	return id
}
