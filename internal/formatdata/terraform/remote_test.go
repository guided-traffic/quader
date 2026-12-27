package terraform

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_TF_016_ALostDocumentIsKnownFromAStoreThatDoesNotAnswer: the read of a stored document says of a missing and of a damaged object
// that its content is lost, which covers no zip (Q-TF-15420), and leaves every other error as it is. Unit; microseconds, no data.
func TestR_TF_016_ALostDocumentIsKnownFromAStoreThatDoesNotAnswer(t *testing.T) {
	other := errors.New("the object store does not answer")
	for _, c := range []struct {
		err  error
		lost bool
	}{
		{fmt.Errorf("open: %w", object.ErrNotFound), true},
		{fmt.Errorf("read: %w", blob.ErrCorrupt), true},
		{other, false},
	} {
		got := lostContent(context.Background(), c.err)
		if errs.ContentLost(got) != c.lost || !errors.Is(got, c.err) {
			t.Errorf("%v: %v, lost %v, want %v with its cause", c.err, got, errs.ContentLost(got), c.lost)
		}
	}
}
