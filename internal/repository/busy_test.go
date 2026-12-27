package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// TestR_REPO_011_OnlyALockWaitThatRanOutIsRepositoryBusy: a lock wait of a request that the database ended, by lock_timeout or by the
// statement's bound, is 503 repository_busy and no longer reads as a lock timeout; any other error, a request that ended itself and
// every error of a job are returned as they are. The wait itself is TestR_REPO_011_AChangeThatCannotTakeItsRepositoryInTimeSaysSo of
// test/integration/repository. No database, under 0.01 s.
func TestR_REPO_011_OnlyALockWaitThatRanOutIsRepositoryBusy(t *testing.T) {
	request := meta.WithStatementTimeout(context.Background(), 5*time.Second)
	take := func(ctx context.Context, err error) error {
		return takeRepository(ctx, "The repository web/npm-local", func() error { return err })
	}
	pg := func(code string) error {
		return fmt.Errorf("locking: %w", &pgconn.PgError{Code: code, Message: "canceling statement"})
	}

	for name, ranOut := range map[string]error{"lock_timeout": pg("55P03"), "the statement's bound": pg("57014")} {
		err := take(request, ranOut)
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeRepositoryBusy || e.Status() != 503 || e.RetryAfter != time.Second {
			t.Fatalf("%s: a lock wait that ran out is %v: want 503 repository_busy, Retry-After 1", name, err)
		}
		if postgres.IsStatementTimeout(err) || !strings.Contains(err.Error(), "canceling statement") {
			t.Errorf("%s: %v: want the database's words for the log and no timeout of the database in the chain", name, err)
		}
	}
	e, _ := errs.As(repositoryBusy(pg("57014"), "The repository web/npm-local", 5004*time.Millisecond))
	if want := "The repository web/npm-local is being written to, so the change could not be made within 5.0 s. Nothing was stored; try again in a moment."; e.Detail != want {
		t.Errorf("the detail is %q, want %q", e.Detail, want)
	}

	ended, cancel := context.WithCancel(request)
	cancel()
	for name, c := range map[string]struct {
		ctx context.Context
		err error
	}{
		"no error":                      {request, nil},
		"a deadlock":                    {request, pg("40P01")},
		"a refusal":                     {request, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "gone")},
		"a request that ended itself":   {ended, pg("57014")},
		"a job, which carries no bound": {context.Background(), pg("55P03")},
	} {
		if got := take(c.ctx, c.err); got != c.err { //nolint:errorlint // the very error is what is asserted
			t.Errorf("%s: %v became %v", name, c.err, got)
		}
	}
}
