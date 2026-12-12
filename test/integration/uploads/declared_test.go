//go:build integration

package uploads

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_117_ADeclaredLengthHoldsOnEveryReplica: a start that declares more than the session's bound leaves no row; the length a
// start declared is kept in the session's row, so another replica refuses the byte past it and the session ends with nothing staged.
func TestR_STOR_117_ADeclaredLengthHoldsOnEveryReplica(t *testing.T) {
	w := newWorld(t)
	smallest := func(c *config.Storage) { c.Uploads.MaxSize = mib } // the least storage.uploads.max_size admits
	a, b := newReplica(t, w.e, w.p, smallest), newReplica(t, w.e, w.p, smallest)
	ctx := context.Background()

	if _, err := a.svc.Start(ctx, w.p.repo, w.sc, mib+1, 0); kind(err) != errs.TooLarge {
		t.Fatalf("a start declaring 1 MiB and a byte: %v", err)
	}
	if n := w.p.count(t, "upload_sessions"); n != 0 {
		t.Fatalf("the refused start left %d sessions", n)
	}
	sess, err := a.svc.Start(ctx, w.p.repo, w.sc, 40, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.p.scalarInt(t, "SELECT declared_size FROM quader.upload_sessions WHERE id = $1", sess.ID.String()); got != 40 {
		t.Fatalf("declared_size = %d", got)
	}
	if _, err := b.append(w.sc, sess.ID, 0, random(48)); kind(err) != errs.TooLarge {
		t.Fatalf("48 bytes on another replica after a start that declared 40: %v", err)
	}
	if got := w.p.sessionState(t, sess.ID.String()); got != "" && got != "aborted" {
		t.Fatalf("state = %q, want the session aborted", got)
	}
	w.nothingStaged(t)
}
