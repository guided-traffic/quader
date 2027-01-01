package postgres

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_ARCH_019_OnlyALockWaitThatRanOutIsBusy: a lock wait that the database ended, by lock_timeout or by the statement's bound, is a 503
// in the words of the lock, on a request and in a job, which carries no bound of its own, and reads as no timeout of the database any
// more, also to an outer Take; every other error and one of a request that ended itself are returned as they are. The waits themselves are
// TestR_REPO_011_AChangeThatCannotTakeItsRepositoryInTimeSaysSo and TestR_ARCH_019_AWaitForAnotherChangeSaysWhatItWaitedFor of
// test/integration/repository. No database, under 0.01 s.
func TestR_ARCH_019_OnlyALockWaitThatRanOutIsBusy(t *testing.T) {
	request := meta.WithStatementTimeout(context.Background(), 5*time.Second)
	pg := func(code string) error {
		return fmt.Errorf("locking: %w", &pgconn.PgError{Code: code, Message: "canceling statement"})
	}
	waits := map[string]struct {
		wait              LockWait
		code, waitedFor   string
		beginsItsSentence string
	}{
		"a repository": {RepositoryWait("The repository web/npm-local is being written to"), errs.CodeRepositoryBusy, "", "The repository web/npm-local is being written to, "},
		"a project":    {ProjectWait("web"), errs.CodeChangeInProgress, "project", "The project web is being changed or deleted, "},
	}
	job := context.Background()
	for name, w := range waits {
		for how, c := range map[string]struct {
			ctx    context.Context
			ranOut error
		}{
			"lock_timeout": {request, pg("55P03")}, "the statement's bound": {request, pg("57014")},
			"lock_timeout in a job": {job, pg("55P03")}, "the session's statement_timeout in a job": {job, pg("57014")},
		} {
			err := w.wait.Take(c.ctx, func() error { return c.ranOut })
			e, ok := errs.As(err)
			if !ok || e.Code != w.code || e.Status() != 503 || e.RetryAfter != time.Second {
				t.Fatalf("%s, %s: %v: want 503 %s, Retry-After 1", name, how, err, w.code)
			}
			if got, _ := e.Extensions["waitedFor"].(string); got != w.waitedFor {
				t.Errorf("%s, %s: waitedFor %q: want %q", name, how, got, w.waitedFor)
			}
			if want := w.beginsItsSentence + "and that did not end within 0.0 s. Nothing was stored; try again in a moment."; e.Detail != want {
				t.Errorf("%s, %s: the sentence is\n%s\nwant\n%s", name, how, e.Detail, want)
			}
			if IsStatementTimeout(err) || !strings.Contains(err.Error(), "canceling statement") {
				t.Errorf("%s, %s: %v: want the database's words for the log and no timeout of the database in the chain", name, how, err)
			}
			outer := RepositoryWait("Something else").Take(c.ctx, func() error { return err })
			if outer != err { //nolint:errorlint // the very error is what is asserted
				t.Errorf("%s, %s: worded a second time: %v", name, how, outer)
			}
		}
	}

	ended, cancel := context.WithCancel(request)
	cancel()
	for name, c := range map[string]struct {
		ctx context.Context
		err error
	}{
		"no error":                    {request, nil},
		"a deadlock":                  {request, pg("40P01")},
		"a deadlock in a job":         {job, pg("40P01")},
		"a refusal":                   {request, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "gone")},
		"a request that ended itself": {ended, pg("57014")},
	} {
		if got := ProjectWait("web").Take(c.ctx, func() error { return c.err }); got != c.err { //nolint:errorlint // as above
			t.Errorf("%s: %v became %v", name, c.err, got)
		}
	}

	rows, err := TakeRows(request, ProjectWait("web"), func() ([]int, error) { return []int{7}, nil })
	if err != nil || len(rows) != 1 || rows[0] != 7 {
		t.Errorf("TakeRows returned %v, %v: want the rows of the lock", rows, err)
	}
	if row, err := TakeRows(request, PolicyWait(), func() (string, error) { return "the one row", nil }); err != nil || row != "the one row" {
		t.Errorf("TakeRows returned %q, %v: want the one row of the lock", row, err)
	}
}
