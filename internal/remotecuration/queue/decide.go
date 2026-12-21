package queue

import (
	"time"

	"github.com/guided-traffic/quader/internal/remotecuration"
)

// The waits between the attempts of a row (R-CUR-011 "Retries"): 30 s after the first failed attempt, doubled after each further one,
// at most an hour, each ±20 %; the upstream's Retry-After instead when it named one.
const (
	backoffBase = 30 * time.Second
	backoffMax  = time.Hour
	// backoffSpread is the ±20 % of a wait.
	backoffSpread = 0.2
)

// backoff is the wait before the next attempt after attempt (1 for the first) failed. retryAfter is the upstream's Retry-After (0 for
// none); jitter is a number in [0, 1) that spreads the wait.
func backoff(attempt int, retryAfter time.Duration, jitter float64) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	d := backoffBase
	for i := 1; i < attempt && d < backoffMax; i++ {
		d *= 2
	}
	d = min(d, backoffMax)
	factor := 1 - backoffSpread + 2*backoffSpread*min(max(jitter, 0), 1)
	return time.Duration(float64(d) * factor)
}

// settlement is the state a row takes at the end of an attempt.
type settlement struct {
	State     remotecuration.State
	Outcome   remotecuration.Outcome
	Failure   *remotecuration.Failure
	NotBefore time.Time
	// Limited reports an attempt that ended at an upstream's rate limit: the row waits again, the attempt is not counted, and the
	// repository's limit sets NotBefore (Q-CUR-170).
	Limited bool
}

// settle decides the end of an attempt of row (whose Attempts counts it) from what the run reported (R-CUR-011, R-CUR-034): a
// cancelled run ends cancelled; an upstream's rate limit holds the row without counting the attempt, for the time of the repository's
// limit (Q-CUR-170, the retry decision held); a failure another attempt can end otherwise (Failure.Recourse: may_pass, or progress
// for a timed-out attempt that stored something) waits for the next attempt until the row's attempts are spent (attempts_spent); any
// other failure ends the row failed (repeats); a run without a failure ends done with its outcome, keeping the last refusal of a file
// as the row's failure. The failure carries whose it is and the decision (Q-CUR-312).
func settle(row Row, res Result, now time.Time, jitter float64) settlement {
	switch {
	case res.Cancelled:
		return settlement{State: remotecuration.StateCancelled, Failure: sidedCopy(res.Failure)}
	case res.Failed:
		f := sidedCopy(res.Failure)
		if f == nil {
			f = &remotecuration.Failure{Class: remotecuration.ClassInternal, Side: remotecuration.SideQuader, Step: remotecuration.StepPlan, Code: "internal"}
		}
		if isLimit(f) {
			f.Retry = &remotecuration.Retry{Decision: remotecuration.RetryHeld, Reason: remotecuration.RetryLimitHolds}
			return settlement{State: remotecuration.StateWaiting, Failure: f, Limited: true}
		}
		reason := f.Recourse(res.Stored > 0 || res.Bytes > 0)
		if reason == remotecuration.RetryRepeats {
			f.Retry = &remotecuration.Retry{Decision: remotecuration.RetryNone, Reason: reason}
			return settlement{State: remotecuration.StateFailed, Failure: f}
		}
		if row.Attempts >= row.MaxAttempts {
			f.Retry = &remotecuration.Retry{Decision: remotecuration.RetryNone, Reason: remotecuration.RetryAttemptsSpent}
			return settlement{State: remotecuration.StateFailed, Failure: f}
		}
		at := now.Add(backoff(row.Attempts, time.Duration(f.RetryAfter)*time.Second, jitter))
		f.Retry = &remotecuration.Retry{Decision: remotecuration.RetryAgain, Reason: reason, At: &at}
		return settlement{State: remotecuration.StateWaiting, Failure: f, NotBefore: at}
	}
	out := res.Outcome
	if out == "" {
		out = remotecuration.OutcomeCompleted
	}
	return settlement{State: remotecuration.StateDone, Outcome: out, Failure: sidedCopy(res.Failure)}
}

// sidedCopy is a copy of the attempt's failure with whose it is (R-CUR-034), so that the decision written into it is the row's alone;
// nil for none.
func sidedCopy(f *remotecuration.Failure) *remotecuration.Failure {
	if f == nil {
		return nil
	}
	c := *f
	if c.Side == "" {
		c.Side = c.Class.Side()
	}
	return &c
}

// freePlaces is how many waiting rows a repository may start now: the bound of running rows less those that run.
func freePlaces(per, running int) int {
	return max(max(per, 1)-running, 0)
}
