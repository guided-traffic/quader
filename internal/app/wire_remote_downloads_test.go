package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// R-CUR-011, R-CUR-034: a run whose time was over says the job's bound, and the turn it waited for where it did. Unit tier, no data.
func TestR_CUR_011_ARunWhoseTimeIsOverSaysTheTurnItWaitedFor(t *testing.T) {
	row := queue.Row{Attempts: 2}
	r := downloadTimeout(t.Context(), row, "job-1", queue.Result{})
	if f := r.Failure; !r.Failed || !r.TimedOut || f.Code != remotecuration.CodeDownloadTimeout || f.Attempt != 2 || f.AwaitsTurn() {
		t.Errorf("a run that waited for nothing: %+v", r)
	}
	turn := &remotecuration.Failure{Class: remotecuration.ClassBound, Code: errs.CodeUpstreamPaced, RetryAfter: 20}
	r = downloadTimeout(t.Context(), row, "job-1", queue.Result{AwaitedTurn: turn, Stored: 1})
	if !r.Failed || !r.TimedOut || r.Failure != turn || r.Stored != 1 {
		t.Errorf("a run that waited for its turn: %+v", r)
	}
}
