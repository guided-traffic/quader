package queue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// R-CUR-034, Q-CUR-312: an attempt is retried only where another can end otherwise, and its failure says the decision and why. Unit
// tier, milliseconds: the end of an attempt decided on a fixed clock, and through the memory store where the repository's limit sets
// the time.

func TestR_CUR_034_TheRetryDecision(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	row := Row{Attempts: 2, MaxAttempts: 5}
	decide := func(f remotecuration.Failure, res Result) settlement {
		res.Failed, res.Failure = true, &f
		return settle(row, res, now, 0.5)
	}

	t.Run("each class's decision and reason", func(t *testing.T) {
		retried := map[remotecuration.FailureClass]string{ // the class, and a code that is not its exception
			remotecuration.ClassUpstreamError:       errs.CodeUpstreamError,
			remotecuration.ClassNetwork:             errs.CodeUpstreamUnreachable,
			remotecuration.ClassCircuitOpen:         errs.CodeUpstreamAssumedOffline,
			remotecuration.ClassStorage:             errs.CodeObjectStoreUnavail,
			remotecuration.ClassInternal:            errs.CodeInternal,
			remotecuration.ClassUpstreamRateLimited: errs.CodeUpstreamUnexpectedStatus,
		}
		for _, c := range remotecuration.FailureClasses() {
			code, again := retried[c]
			if !again {
				code = "a_code"
			}
			s := decide(remotecuration.Failure{Class: c, Code: code}, Result{})
			r := s.Failure.Retry
			switch {
			case r == nil:
				t.Errorf("%s: no decision", c)
			case again && (s.State != remotecuration.StateWaiting || r.Decision != remotecuration.RetryAgain || r.Reason != remotecuration.RetryMayPass ||
				r.At == nil || !r.At.Equal(s.NotBefore) || !s.NotBefore.Equal(now.Add(time.Minute))):
				t.Errorf("%s: %s, %+v, next %s; want waiting, retry may_pass at the back-off's time", c, s.State, *r, s.NotBefore)
			case !again && (s.State != remotecuration.StateFailed || r.Decision != remotecuration.RetryNone || r.Reason != remotecuration.RetryRepeats || r.At != nil):
				t.Errorf("%s: %s, %+v; want failed, none repeats", c, s.State, *r)
			}
			if s.Failure.Side != c.Side() {
				t.Errorf("%s: side %q", c, s.Failure.Side)
			}
		}
	})

	t.Run("quota_exceeded is not retried: it holds until an administrator acts", func(t *testing.T) {
		s := decide(remotecuration.Failure{Class: remotecuration.ClassStorage, Code: errs.CodeQuotaExceeded}, Result{})
		if s.State != remotecuration.StateFailed || s.Failure.Retry.Reason != remotecuration.RetryRepeats {
			t.Errorf("%s, %+v", s.State, *s.Failure.Retry)
		}
	})

	t.Run("download_timeout is retried while each attempt stores a file or stages a part, from what it left", func(t *testing.T) {
		timeout := remotecuration.Failure{Class: remotecuration.ClassBound, Code: remotecuration.CodeDownloadTimeout}
		for _, res := range []Result{{Stored: 3, Bytes: 3 << 20}, {Bytes: 512}, {Kept: 16 << 20}} {
			s := decide(timeout, res)
			if s.State != remotecuration.StateWaiting || s.Failure.Retry.Decision != remotecuration.RetryAgain || s.Failure.Retry.Reason != remotecuration.RetryProgress {
				t.Errorf("progress %+v: %s, %+v", res, s.State, *s.Failure.Retry)
			}
		}
		if s := decide(timeout, Result{}); s.State != remotecuration.StateFailed || s.Failure.Retry.Reason != remotecuration.RetryRepeats {
			t.Errorf("no progress: %s, %+v", s.State, *s.Failure.Retry)
		}
	})

	t.Run("the end at max_attempts says attempts_spent", func(t *testing.T) {
		s := settle(Row{Attempts: 5, MaxAttempts: 5}, Result{Failed: true, Failure: &remotecuration.Failure{Class: remotecuration.ClassUpstreamError}}, now, 0.5)
		if s.State != remotecuration.StateFailed || s.Failure.Retry.Decision != remotecuration.RetryNone || s.Failure.Retry.Reason != remotecuration.RetryAttemptsSpent {
			t.Errorf("%s, %+v", s.State, *s.Failure.Retry)
		}
	})

	t.Run("the decision is the row's: the attempt's failure is not changed", func(t *testing.T) {
		f := &remotecuration.Failure{Class: remotecuration.ClassUpstreamAuth}
		if s := settle(row, Result{Failed: true, Failure: f}, now, 0.5); s.Failure == f || f.Retry != nil || f.Side != "" {
			t.Errorf("the run's failure was written: %+v", *f)
		}
	})

	t.Run("a bulk's step goes on where another may pass and ends failed where it repeats", func(t *testing.T) {
		for class, want := range map[remotecuration.FailureClass]BulkState{
			remotecuration.ClassUpstreamError: BulkExpanding, remotecuration.ClassBound: BulkFailed, remotecuration.ClassUpstreamInvalid: BulkFailed,
		} {
			fx := newFixture(t, Settings{PerRepository: 2, MaxWaiting: 100, MaxAttempts: 5})
			fx.svc.o.Planner = failingPlanner{}
			b, err := fx.svc.StartBulk(context.Background(), nil, BulkSpec{RepoID: 1, Level: LevelPackage, Subject: "a", MaxVersions: 9, MaxBytes: 1 << 20})
			if err != nil {
				t.Fatal(err)
			}
			d := &fixedDescriber{f: remotecuration.Failure{Class: class, Code: "a_code"}}
			if _, err := fx.svc.Dispatch(context.Background(), d); err != nil {
				t.Fatal(err)
			}
			got, _, _, _ := fx.store.GetBulk(context.Background(), b.ID, 1)
			if got.State != want || !d.attempt {
				t.Errorf("%s: bulk %s, a record of the step %v; want %s and a record", class, got.State, d.attempt, want)
			}
			if want == BulkFailed && (got.Failure == nil || got.Failure.Retry == nil || got.Failure.Retry.Reason != remotecuration.RetryRepeats ||
				got.Failure.Side != class.Side()) {
				t.Errorf("%s: the bulk's failure %+v", class, got.Failure)
			}
		}
	})

	t.Run("the upstream's limit holds the row until its time, without counting the attempt", func(t *testing.T) {
		fx := newFixture(t, Settings{PerRepository: 4, MaxWaiting: 100, MaxAttempts: 3})
		r := fx.add("a", remotecuration.OriginPerson)
		s := fx.finish(r, Result{Failed: true, Failure: &remotecuration.Failure{
			Class: remotecuration.ClassUpstreamRateLimited, Code: errs.CodeUpstreamRateLimited, RetryAfter: 120,
		}})
		got := s.Failure.Retry
		if !s.Limited || got == nil || got.Decision != remotecuration.RetryHeld || got.Reason != remotecuration.RetryLimitHolds || got.At == nil ||
			!got.At.Equal(s.NotBefore) || !s.NotBefore.Equal(fx.now.Add(2*time.Minute)) {
			t.Errorf("limited %v, retry %+v, next %s", s.Limited, got, s.NotBefore)
		}
		if stored := fx.store.byID(r.ID); stored.Failure == nil || stored.Failure.Retry == nil || stored.Failure.Retry.Decision != remotecuration.RetryHeld {
			t.Errorf("the row keeps %+v", stored.Failure)
		}
	})
}

// failingPlanner cannot list what a bulk names.
type failingPlanner struct{}

func (failingPlanner) Versions(context.Context, int64, string, Selection) ([]PlannedVersion, bool, error) {
	return nil, false, errors.New("the upstream's list could not be read")
}

func (failingPlanner) Packages(context.Context, int64, string, string) ([]string, string, bool, error) {
	return nil, "", false, errors.New("the upstream's list could not be read")
}

// fixedDescriber describes every error of a bulk's step as f and notes that the step got its record of exchanges.
type fixedDescriber struct {
	f       remotecuration.Failure
	attempt bool
}

type attemptKey struct{}

func (d *fixedDescriber) Attempt(ctx context.Context) context.Context {
	return context.WithValue(ctx, attemptKey{}, true)
}

func (d *fixedDescriber) Describe(ctx context.Context, _ error) remotecuration.Failure {
	d.attempt = ctx.Value(attemptKey{}) == true
	return d.f
}
