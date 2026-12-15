package requests

import (
	"errors"
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// TestR_CUR_015_ARefusedExaminationIsStoredAsACode: an examination that does not start stores why as a code, which the decider's
// screen words in its language (Q-CUR-284): each refusal of the asker's limits, a 403 of the charge and a full queue have their code;
// any other error is no refusal and fails the ask. The code of a name the search guard withholds (guarded) is set where AskTx meets
// it and asserted by the integration test of R-CUR-015 (area npm). In process; microseconds, no data.
func TestR_CUR_015_ARefusedExaminationIsStoredAsACode(t *testing.T) {
	limit := func(code string) error { return errs.E(errs.RateLimited, code, "a limit's sentence") }
	cases := []struct {
		name string
		err  error
		want ExaminationRefusal
		ok   bool
	}{
		{"budget: the download limit of the asker", limit(limits.CodeDownloadLimitReached), RefusalBudget, true},
		{"budget: the request limit of the asker", limit(errs.CodeRateLimited), RefusalBudget, true},
		{"budget: the parallel transfers of the asker", limit(limits.CodeTooManyParallelTransfers), RefusalBudget, true},
		{"budget: a 403 of the charge", errs.E(errs.Forbidden, errs.CodeForbidden, "no"), RefusalBudget, true},
		{"upstreamLimit: the remote's ceiling of the class", limit(limits.CodeUpstreamLimitReached), RefusalUpstreamLimit, true},
		{"blocked: too many refused requests", limit(limits.CodeCallerBlocked), RefusalBlocked, true},
		{"queueFull: the queue's bound of waiting rows", fmt.Errorf("add: %w", &queue.FullError{Waiting: 500}), RefusalQueueFull, true},
		{"no refusal: the database failed", errors.New("connection reset"), "", false},
		{"no refusal: an internal error", errs.E(errs.Internal, errs.CodeInternal, "boom"), "", false},
	}
	for _, c := range cases {
		t.Run("R-CUR-015 "+c.name, func(t *testing.T) {
			if got, ok := refusalOf(c.err); got != c.want || ok != c.ok {
				t.Errorf("refusalOf = %q, %v; want %q, %v", got, ok, c.want, c.ok)
			}
		})
	}
}
