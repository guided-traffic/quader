package mirror

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// attemptKey marks the context of a package's attempt, as proxy.Attempts gives it its record of exchanges.
type attemptKey struct{}

// answeringDescriber says an error as the remote engine's describer says the upstream's answer it recorded (R-CUR-034): a 503 is
// upstream_error at status with the address and the status, a bound is Quader's. described counts the errors it was asked about
// inside an attempt's context and outside counts those it was asked about without one.
type answeringDescriber struct{ described, outside atomic.Int32 }

func (d *answeringDescriber) Attempt(ctx context.Context) context.Context {
	return context.WithValue(ctx, attemptKey{}, true)
}

func (d *answeringDescriber) Describe(ctx context.Context, err error) remotecuration.Failure {
	if ctx.Value(attemptKey{}) == nil {
		d.outside.Add(1)
	}
	d.described.Add(1)
	if ee, ok := errs.As(err); ok && ee.Code == errs.CodeUpstreamItemTooLarge {
		return remotecuration.Failure{
			Class: remotecuration.ClassBound, Side: remotecuration.SideQuader, Step: remotecuration.StepBody,
			Code: ee.Code, Bound: &remotecuration.FailureBound{Key: "upstream_document_bytes", Limit: 100, Value: 200, RaisedBy: errs.RaisedByNobody}, Detail: "Quader does not take it.",
		}
	}
	return remotecuration.Failure{
		Class: remotecuration.ClassUpstreamError, Side: remotecuration.SideUpstream, Step: remotecuration.StepStatus, Code: errs.CodeUpstreamError,
		Address: "https://registry.example.org/a/-/1.0.0.tgz", Status: 503, Excerpt: "Service Unavailable",
		Exchanges: []remotecuration.FailureExchange{{
			Role: remotecuration.ExchangeFile, Method: "GET",
			Address: "https://registry.example.org/a/-/1.0.0.tgz", Status: 503, Received: 19, Ms: 3,
		}},
		Detail: "The upstream answered 503; another attempt may pass.",
	}
}

// R-REPO-086: a package whose fill fails keeps the failure in the download queue's form, as the remote engine's describer said it
// inside the package's attempt, with the attempt, the time, the job, the file and the retry decision; a success of it removes the
// failure with the row; a failure every attempt repeats is not retried in the pass (Q-REPO-697). Unit tier, the memory store,
// milliseconds, one item of 100 bytes.
func TestR_REPO_086_AFailedPackageKeepsItsFailure(t *testing.T) {
	t.Run("R-REPO-086 a 503 keeps its class, address, status and exchange; the attempts spent say so", func(t *testing.T) {
		g := newRig(t, nil, "")
		d := &answeringDescriber{}
		g.eng.o.Describer = d
		g.names("a")
		g.plan("a", "1.0.0")
		var fails atomic.Bool
		fails.Store(true)
		g.host.fill = func(discover.Item, int) (FillResult, error) {
			if fails.Load() {
				return FillResult{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 503.")
			}
			return FillResult{Bytes: 100}, nil
		}
		if _, err := g.run(); err != nil {
			t.Fatal(err)
		}
		f := g.store.failureOf(rigRepoID, "a")
		if f == nil {
			t.Fatal("the failed package keeps no failure")
		}
		mustEqual(t, "class", f.Class, remotecuration.ClassUpstreamError)
		mustEqual(t, "side", f.Side, remotecuration.SideUpstream)
		mustEqual(t, "address", f.Address, "https://registry.example.org/a/-/1.0.0.tgz")
		mustEqual(t, "status", f.Status, 503)
		mustEqual(t, "file", f.File, "a/-/1.0.0.tgz")
		mustEqual(t, "attempt", f.Attempt, MaxPackageAttempts)
		mustEqual(t, "exchanges", len(f.Exchanges), 1)
		if f.Job == "" || f.At.IsZero() || len(f.Earlier) != 0 {
			t.Errorf("job %q, at %v, earlier %v: want the pass's job, the failure's time and no earlier attempts", f.Job, f.At, f.Earlier)
		}
		if f.Retry == nil || f.Retry.Decision != remotecuration.RetryNone || f.Retry.Reason != remotecuration.RetryAttemptsSpent {
			t.Errorf("retry = %+v, want none, attempts_spent", f.Retry)
		}
		if d.outside.Load() != 0 || d.described.Load() != int32(MaxPackageAttempts) {
			t.Errorf("described %d, %d outside an attempt; want %d, each inside the package's attempt", d.described.Load(), d.outside.Load(), MaxPackageAttempts)
		}

		fails.Store(false)
		if _, err := g.run(); err != nil {
			t.Fatal(err)
		}
		g.store.mu.Lock()
		_, pending := g.store.pending[rigRepoID]["a"]
		g.store.mu.Unlock()
		if pending || g.store.failureOf(rigRepoID, "a") != nil {
			t.Errorf("the package filled in the next pass still keeps its failure")
		}
	})
	t.Run("R-REPO-086 a failure every attempt repeats is not retried, and says so", func(t *testing.T) {
		g := newRig(t, nil, "")
		g.eng.o.Describer = &answeringDescriber{}
		g.names("a")
		g.plan("a", "1.0.0")
		g.host.fill = func(discover.Item, int) (FillResult, error) {
			return FillResult{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The artifact is larger than the bound.")
		}
		if _, err := g.run(); err != nil {
			t.Fatal(err)
		}
		mustEqual(t, "failed items, one attempt", g.item(ResultFailed), 1)
		mustEqual(t, "packagesFailed", g.lastPass()["packagesFailed"].(float64), 1)
		f := g.store.failureOf(rigRepoID, "a")
		if f == nil || f.Class != remotecuration.ClassBound || f.Bound == nil || f.Attempt != 1 {
			t.Fatalf("failure = %+v, want the bound at attempt 1", f)
		}
		if f.Retry == nil || f.Retry.Decision != remotecuration.RetryNone || f.Retry.Reason != remotecuration.RetryRepeats {
			t.Errorf("retry = %+v, want none, repeats", f.Retry)
		}
	})
	t.Run("R-REPO-086 a failed attempt that may pass names the next attempt's time", func(t *testing.T) {
		now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
		for attempt := 1; attempt < MaxPackageAttempts; attempt++ {
			r := retryOf(attempt, false, now)
			want := now.Add(time.Duration(attempt) * PackageRetryStep)
			if r.Decision != remotecuration.RetryAgain || r.Reason != remotecuration.RetryMayPass || r.At == nil || !r.At.Equal(want) {
				t.Errorf("attempt %d: retry = %+v, want retry, may_pass at %s", attempt, r, want)
			}
		}
	})
}

// R-REPO-056, Q-REPO-166: what a failed pass stores for the readers of the mirror's status, and what its job says, is the code and the
// detail of the error that ended it, never its cause, which can hold the state of the database's pool. Unit tier, the memory store,
// milliseconds, no data.
func TestR_REPO_056_AFailedPassStoresTheCodeAndTheDetailOfItsError(t *testing.T) {
	const cause = "context deadline exceeded: pool request: 5 of 5 connections in use, 0 idle, 0 being opened; held by x for 3s"
	g := newRig(t, nil, "")
	g.names("a")
	g.lister.namesErr = func(int) error {
		return fmt.Errorf("the held names: %w", errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "the database is not available", errs.WithCause(errors.New(cause))))
	}
	_, err := g.run()
	if err == nil {
		t.Fatal("the pass did not fail")
	}
	const shown = "the held names: database_unavailable: the database is not available"
	mustEqual(t, "stored message", g.store.lastError, shown)
	if !strings.HasSuffix(err.Error(), shown) || strings.Contains(err.Error(), "held by") {
		t.Errorf("the job's error = %q, want it to end with %q", err, shown)
	}
}
