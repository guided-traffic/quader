package proxy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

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

// TestR_REPO_025_ABackgroundRefetchAndTheBackoffSayWhy: a background fetch of a mirror's pass or the download queue that should restore
// a stored copy Quader could not read names that cause in its failure, as a client's does, and the backoff's answer ends with the
// request ID as every other answer of a lost item; a request that reads the backoff a flight's leader built answers its own ID
// (repositories-and-proxy.md Q-REPO-702).
func TestR_REPO_025_ABackgroundRefetchAndTheBackoffSayWhy(t *testing.T) {
	ctx := tracedContext()
	const ref = "(request ID 4bf92f3577b34da6a3ce929d0e0e4736)"
	up := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered with an error; a later attempt may succeed.")

	t.Run("R-REPO-086 a pass's failed refetch of a damaged file begins with the damage; one of a file never stored does not", func(t *testing.T) {
		f := Describe(ctx, fmt.Errorf("mirror: %w", refetching("corrupt", up)))
		if !strings.HasPrefix(f.Detail, "Quader fetched this file again because every stored copy of it is damaged. ") || f.Code != errs.CodeUpstreamError {
			t.Fatalf("%+v", f)
		}
		if f := Describe(ctx, refetching("missing", up)); !strings.HasPrefix(f.Detail, "Quader fetched this file again because no stored copy of it was there. ") {
			t.Fatalf("missing: %q", f.Detail)
		}
		if f := Describe(ctx, refetching("", up)); strings.Contains(f.Detail, "fetched this file again") {
			t.Fatalf("an ordinary miss: %q", f.Detail)
		}
		if !errors.Is(refetching("corrupt", up), up) {
			t.Fatal("the cause is not the failure's")
		}
	})

	t.Run("R-REPO-025 the backoff's answer names the request ID; a flight's backoff is answered with the reader's own", func(t *testing.T) {
		e := unrepairedError(ctx, 42*time.Second)
		if e.Status() != 503 || e.RetryAfter != 42*time.Second || !strings.HasSuffix(e.Detail, "it is fetched again later "+ref+".") {
			t.Fatalf("%d %s %q", e.Status(), e.RetryAfter, e.Detail)
		}
		leader := unrepairedError(context.Background(), 42*time.Second)
		own, _ := errs.As(ownUnrepaired(ctx, leader))
		if own == nil || !strings.HasSuffix(own.Detail, ref+".") || own.RetryAfter != 42*time.Second || !errors.Is(own, errUnrepaired) {
			t.Fatalf("%v", own)
		}
		if got := ownUnrepaired(ctx, up); !errors.Is(got, up) {
			t.Fatalf("another failure became %v", got)
		}
	})
}
