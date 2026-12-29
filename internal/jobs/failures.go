package jobs

import (
	"context"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
)

// maxFailures is how many errors of a run [Failures] keeps; the rest is a count.
const maxFailures = 10

// RetentionChanged is the reason a run that removes by a repository's retention names a repository it left with: a removal found, under the
// lock of the repository's settings, another retention than the run chose it by (architecture.md Q-ARCH-114060).
const RetentionChanged = "The repository's retention changed during the run, so the run removed nothing more there; a later run goes by the new one."

// Failures are the entries of a run that failed while the run went on with the others. A handler that walks the entries of many
// repositories adds each and returns Err at its end, so that one entry never keeps the rest of the installation from being worked
// (storage.md R-STOR-022, Q-STOR-859).
type Failures struct {
	first []error
	n     int
}

// Add takes the failure of one entry and reports whether the run goes on: not when its context ended or the database does not answer,
// since every other entry would fail the same way.
func (f *Failures) Add(ctx context.Context, err error) bool {
	if e, ok := errs.As(err); ctx.Err() != nil || (ok && e.Code == errs.CodeDatabaseUnavailable) {
		return false
	}
	f.n++
	if len(f.first) < maxFailures {
		f.first = append(f.first, err)
	}
	return true
}

// Err is what the run fails with at its end: the first failures and how many more there are; nil for none.
func (f *Failures) Err() error {
	if f.n == 0 {
		return nil
	}
	if more := f.n - len(f.first); more > 0 {
		return errors.Join(append(f.first[:len(f.first):len(f.first)], fmt.Errorf("and %d more", more))...)
	}
	return errors.Join(f.first...)
}
