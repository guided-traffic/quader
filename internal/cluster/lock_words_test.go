package cluster

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// TestR_ARCH_019_EveryAdvisoryLockWordsItsWait: every registered configuration lock, in each mode it is taken in, and every lock keyed
// by a repository or a name says what a request waited for in vain, 503 change_in_progress with the name the lock diagnostics show; the
// repository locks take their words from the caller. No database, under 0.01 s.
func TestR_ARCH_019_EveryAdvisoryLockWordsItsWait(t *testing.T) {
	waits := map[string]postgres.LockWait{LockCategoryDebRemoteCoordinates: waitDebRemoteCoordinates}
	names := map[string]string{LockCategoryDebRemoteCoordinates: LockCategoryDebRemoteCoordinates}
	add := func(label, name, clause string) {
		if first := []rune(clause + " ")[0]; !unicode.IsUpper(first) || strings.HasSuffix(clause, ".") {
			t.Errorf("%s: the clause %q must begin the answer's sentence, which goes on after it", label, clause)
		}
		waits[label], names[label] = postgres.ChangeWait(name, clause), name
	}
	for number, o := range configObjects {
		if o.name == "" {
			t.Errorf("the configuration lock %d has no name", number)
		}
		add(o.name, o.name, o.busy)
		if o.busyShared != "" {
			add(o.name+", shared", o.name, o.busyShared)
		}
	}
	if configObjects[ConfigAutoClaims].busyShared == "" {
		t.Error("a first publish shares the lock of the claims and has no words for its wait")
	}
	for category, name := range map[int32]string{LockDebRemoteDirectory: LockCategoryDebRemoteDirectory, LockGoModuleFold: LockCategoryGoModuleFold} {
		waits[name], names[name] = nameLockWaits[category], name
	}

	request := meta.WithStatementTimeout(context.Background(), time.Second)
	for label, w := range waits {
		err := w.Take(request, func() error { return &pgconn.PgError{Code: "57014"} })
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeChangeInProgress || e.Extensions["waitedFor"] != names[label] {
			t.Errorf("%s: a wait that ran out is %v: want change_in_progress with waitedFor %q", label, err, names[label])
		}
	}
}
