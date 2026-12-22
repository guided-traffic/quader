package jobs

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_022_ARunGoesOnPastAFailedEntry: a failed entry lets the run go on and fails it at its end, with the first failures and the
// count of the rest; an ended context and a database that does not answer stop the run at once.
func TestR_STOR_022_ARunGoesOnPastAFailedEntry(t *testing.T) {
	var f Failures
	if f.Err() != nil {
		t.Fatal("a run without a failure fails")
	}
	first := errors.New("entry 0")
	for i := range maxFailures + 3 {
		err := first
		if i > 0 {
			err = errors.New("entry " + strconv.Itoa(i))
		}
		if !f.Add(t.Context(), err) {
			t.Fatalf("entry %d stopped the run", i)
		}
	}
	err := f.Err()
	if !errors.Is(err, first) || !strings.HasSuffix(err.Error(), "entry 9\nand 3 more") {
		t.Errorf("the run fails with %q", err)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if f.Add(ended, first) || f.Add(t.Context(), errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "the database does not answer")) {
		t.Error("the run went on without a context or a database")
	}
}
