package proxy

import (
	"context"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// tracedContext is the context of a request whose trace ID, its X-Request-Id, is 4bf92f3577b34da6a3ce929d0e0e4736.
func tracedContext() context.Context {
	tid, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	sid, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	return trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid}))
}

// recordedFailures keeps the client failures the engine records.
type recordedFailures struct{ got []remotecuration.Failure }

func (r *recordedFailures) ClientFailure(_ context.Context, _ int64, _, _, _ string, f remotecuration.Failure) {
	r.got = append(r.got, f)
}

func TestR_REPO_025_ALostItemsAnswerSaysWhyWhoseAndTheRequestID(t *testing.T) {
	ctx := tracedContext()
	const ref = "(request ID 4bf92f3577b34da6a3ce929d0e0e4736)"

	t.Run("R-REPO-025 a remote that cannot fill a damaged item says the copies are damaged, why it was not filled and the request ID", func(t *testing.T) {
		e := lostContent(ctx, "corrupt", "the caller may not fill the cache of web/npm-remote", nil)
		if e.Status() != 503 || e.Code != errs.CodeContentUnavailable ||
			!strings.HasPrefix(e.Detail, "Every stored copy of this file is damaged in Quader's storage and the caller may not fill") ||
			!strings.HasSuffix(e.Detail, ref+".") {
			t.Fatalf("%d %s %q", e.Status(), e.Code, e.Detail)
		}
		if m := lostContent(ctx, "missing", "x is offline", nil); !strings.HasPrefix(m.Detail, "No stored copy of this file is in Quader's storage") {
			t.Fatalf("missing: %q", m.Detail)
		}
		if got := lostContent(context.Background(), "corrupt", "x is offline", nil).Detail; strings.Contains(got, "request ID") {
			t.Fatalf("outside a request: %q", got)
		}
	})

	t.Run("R-REPO-025 a refetch that failed says whose failure it was and the failure's own sentence", func(t *testing.T) {
		up := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered with an error; a later attempt may succeed.")
		e := refetchFailed(ctx, "corrupt", up)
		for _, want := range []string{
			"Every stored copy of this file is damaged", "fetching it again from the upstream failed on the upstream's side",
			"(The upstream answered with an error; a later attempt may succeed)", ref,
		} {
			if !strings.Contains(e.Detail, want) {
				t.Errorf("%q lacks %q", e.Detail, want)
			}
		}
		if e.Status() != 503 || e.RetryAfter != lostRetry || !errs.ContentLost(e) {
			t.Fatalf("%d %s, lost %v", e.Status(), e.RetryAfter, errs.ContentLost(e))
		}
		conn := errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "The upstream could not be reached.")
		if got := refetchFailed(ctx, "missing", conn).Detail; !strings.Contains(got, "on the connection to the upstream (The upstream could not be reached)") {
			t.Fatalf("connection: %q", got)
		}
		if got := refetchFailed(ctx, "corrupt", errs.E(errs.Internal, errs.CodeInternal, "proxy: a secret")).Detail; strings.Contains(got, "secret") ||
			!strings.Contains(got, "failed in Quader;") {
			t.Fatalf("an internal cause: %q", got)
		}
	})

	t.Run("R-CUR-011 a client's failed refetch is recorded with the damaged copy as the cause of the fetch", func(t *testing.T) {
		rec := &recordedFailures{}
		f := &fetcher{
			e: &Engine{o: Options{ClientFailures: rec}}, rq: Request{Remote: Remote{id: 7}, Path: "a/-/a-1.0.0.tgz"},
			st: &reqState{lost: true, damage: "corrupt"},
		}
		f.clientFailure(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered with an error."))
		if len(rec.got) != 1 || !strings.HasPrefix(rec.got[0].Detail, "Quader fetched this file again because every stored copy of it is damaged. ") {
			t.Fatalf("%+v", rec.got)
		}
		f.st = &reqState{}
		f.clientFailure(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered with an error."))
		if strings.Contains(rec.got[1].Detail, "fetched this file again") {
			t.Fatalf("an ordinary miss: %q", rec.got[1].Detail)
		}
	})
}
