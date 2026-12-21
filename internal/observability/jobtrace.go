package observability

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// A job's run is a span of its own in the trace of its enqueue (R-OPS-018, Q-OPS-500): the enqueue stores the traceparent of the
// request or the run that enqueued it ([Traceparent]), and the worker runs the job inside [Tracer.RunJob], whose span continues that
// trace, or starts a new one where the job holds none. The run's context carries the span, so its log lines, the upstream log's records
// of its requests and a failure it describes carry one trace_id.
//
//	request / run ──▶ enqueue: jobs.traceparent ──▶ worker: RunJob ──▶ span "job <kind>" (parent: the traceparent) ──▶ handler(ctx)
//	                                                                                                          └──▶ every log line: trace_id

// Traceparent is the W3C traceparent of the span in ctx, "" for none: what a job's row keeps of the request or the run that enqueued
// it. It holds trace context only, never a credential.
func Traceparent(ctx context.Context) string {
	c := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, c)
	return c.Get("traceparent")
}

// RunJob runs a job's handler in a span of its own (R-OPS-018, Q-OPS-500): in the trace the job's stored traceparent names, else in a
// new trace. The span is named after the job's kind and carries quader.job.kind and quader.job.id; a run that returns an error ends it
// with the status error. The logger ctx carries is replaced by one whose lines carry the span's trace_id and span_id ([TracedLogger]),
// so that also a line written without the run's context names its trace. A nil tracer runs run(ctx) as it is.
func (t *Tracer) RunJob(ctx context.Context, kind, id, traceparent string, run func(context.Context) error) error {
	if t == nil {
		return run(ctx)
	}
	opts := []trace.SpanStartOption{
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("quader.job.kind", kind), attribute.String("quader.job.id", id)),
	}
	parent := trace.SpanContextFromContext(t.prop.Extract(context.Background(), propagation.MapCarrier{"traceparent": traceparent}))
	if parent.IsValid() {
		ctx = trace.ContextWithRemoteSpanContext(ctx, parent)
	} else {
		opts = append(opts, trace.WithNewRoot())
	}
	ctx, span := t.tracer.Start(ctx, "job "+kind, opts...)
	defer span.End()
	ctx = ContextWithLogger(ctx, TracedLogger(ctx, LoggerFrom(ctx)))
	err := run(ctx)
	if err != nil {
		span.SetStatus(codes.Error, "job failed")
	}
	return err
}

// TracedLogger returns l writing each line with the trace of ctx where the line's own context carries none: a line written without a
// context (Info, Warn) names the run's trace as one written with it (InfoContext) does.
func TracedLogger(ctx context.Context, l *slog.Logger) *slog.Logger {
	return slog.New(tracedHandler{inner: l.Handler(), ctx: ctx})
}

// tracedHandler hands its context to the handler it wraps for a record whose own context carries no trace.
type tracedHandler struct {
	inner slog.Handler
	ctx   context.Context //nolint:containedctx // the run's context, whose trace every line of the run names
}

func (h tracedHandler) pick(ctx context.Context) context.Context {
	if ctx == nil || RequestID(ctx) == "" {
		return h.ctx
	}
	return ctx
}

func (h tracedHandler) Enabled(ctx context.Context, lvl slog.Level) bool {
	return h.inner.Enabled(h.pick(ctx), lvl)
}

func (h tracedHandler) Handle(ctx context.Context, r slog.Record) error {
	return h.inner.Handle(h.pick(ctx), r)
}

func (h tracedHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return tracedHandler{inner: h.inner.WithAttrs(attrs), ctx: h.ctx}
}

func (h tracedHandler) WithGroup(name string) slog.Handler {
	return tracedHandler{inner: h.inner.WithGroup(name), ctx: h.ctx}
}
