package formats

import (
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_ARCH_019_ADocumentReadBeforeTheTransaction: what was read from a stored document counts only while the repository stores the same
// one; a replaced one asks for another try before a failed read is told.
func TestR_ARCH_019_ADocumentReadBeforeTheTransaction(t *testing.T) {
	a, b, none := [32]byte{1}, [32]byte{2}, [32]byte{}
	unread, row := errors.New("the store failed"), errors.New("the database failed")
	for name, c := range map[string]struct {
		read    DocumentRead[string]
		stored  [32]byte
		err     error
		want    string
		changed bool
		fails   error
	}{
		"the same document":               {read: DocumentRead[string]{Value: "v", SHA256: a}, stored: a, want: "v"},
		"none, and none now":              {read: DocumentRead[string]{Value: "v"}, want: "v"},
		"another document":                {read: DocumentRead[string]{Value: "v", SHA256: a}, stored: b, changed: true},
		"stored since":                    {read: DocumentRead[string]{}, stored: a, changed: true},
		"removed since":                   {read: DocumentRead[string]{Value: "v", SHA256: a}, stored: none, changed: true},
		"it could not be read":            {read: DocumentRead[string]{SHA256: a, Err: unread}, stored: a, fails: unread},
		"not read, and replaced by now":   {read: DocumentRead[string]{SHA256: a, Err: unread}, stored: b, changed: true},
		"the row's digest is not at hand": {read: DocumentRead[string]{Value: "v", SHA256: a}, stored: a, err: row, fails: row},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := c.read.Of(c.stored, c.err)
			if got != c.want || errs.IsDocumentChanged(err) != c.changed || c.fails != nil && !errors.Is(err, c.fails) || err != nil != (c.changed || c.fails != nil) {
				t.Errorf("Of answers %q, %v", got, err)
			}
		})
	}
	if e := errs.DocumentChanged(); e.Status() != 503 || e.RetryAfter == 0 {
		t.Errorf("the answer of the last try is %d with Retry-After %v, want a retryable 503", e.Status(), e.RetryAfter)
	}
}
