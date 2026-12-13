//go:build integration

package signatures

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/signatures"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_011_ACheckInFlightNeverUndoesTheArrivalItWaitedFor: the job reads a due row, runs its check outside a transaction and writes
// what the check ended with. A blob the row waits for that commits between that read and that write is not undone by the write: a
// check that found its object's blob missing (an OCI chart's provenance layer) spends no attempt and waits no back-off, and one that
// found its subject not stored does not leave the row waiting for a subject that is there; both rows stay due at once. A deferral with no
// arrival since its read is written as before. The interleaving is the test's: the check's read (DueChecks), the arrival's commit
// (BlobArrived), the check's write (Defer), against the real statements. Integration in process, no replica, under a second, rows of
// bytes.
func TestR_SIG_011_ACheckInFlightNeverUndoesTheArrivalItWaitedFor(t *testing.T) {
	ctx := context.Background()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigarrival"})
	st.Repository("web/files-internal", "local", "generic", `{}`)
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "sigarrival", meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	s := sigstore.New(sigstore.Options{Runner: db})
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'files-internal'`)

	// record stores one candidate as a fill does, due at once, and answers its object's digest.
	record := func(c signatures.Candidate) [32]byte {
		t.Helper()
		c.Source, c.Location = "sibling", "charts/"+c.Location
		if err := db.InTx(ctx, func(tx meta.Tx) error {
			return s.Record(ctx, tx, signatures.Batch{RepoID: repo, Priority: signatures.PriorityFill, Candidates: []signatures.Candidate{c}})
		}); err != nil {
			t.Fatal(err)
		}
		return c.Object.SHA256
	}
	// read is the check's read of its row: the due row of the object, as the job takes it.
	read := func(object [32]byte) sigstore.Check {
		t.Helper()
		due, err := s.DueChecks(ctx, 10, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range due {
			if c.Object.SHA256 == object {
				return c
			}
		}
		t.Fatalf("the row of %x is not due", object[:4])
		return sigstore.Check{}
	}
	in := func(fn func(tx meta.Tx) error) {
		t.Helper()
		if err := db.InTx(ctx, fn); err != nil {
			t.Fatal(err)
		}
	}
	// arrive is the commit of a blob, as the commit hook makes it known.
	arrive := func(blob [32]byte) {
		t.Helper()
		in(func(tx meta.Tx) error { _, err := s.BlobArrived(ctx, tx, blob, nil); return err })
	}
	// write is the check's write of a deferral, with the arrivals its read found; it answers whether the store wrote it.
	write := func(c sigstore.Check, d sigstore.Deferral) bool {
		t.Helper()
		d.ID, d.Arrivals = c.Signature.ID, c.Arrivals
		var written bool
		in(func(tx meta.Tx) (err error) { written, err = s.Defer(ctx, tx, d); return err })
		return written
	}
	backoff := sigstore.Deferral{Spend: 1, NotBefore: time.Now().Add(time.Minute), Due: true, State: signatures.StatePending}
	// row is what the job and a reader see of a signature: state, reason, attempts, due, and whether its time has come.
	row := func(id int64) string {
		return st.Text(`SELECT state || ':' || coalesce(reason, '') || ':' || attempts || ':' || due || ':' || (not_before <= now())
			FROM signatures WHERE id = $1`, id)
	}

	t.Run("the layer that arrives while its check finds it missing", func(t *testing.T) {
		layer := []byte("a provenance layer")
		object := record(signatures.Candidate{
			Object: signatures.Object{
				SHA256: sha256.Sum256(layer), Scheme: signatures.SchemeOpenPGP, ItemBlob: sha256.Sum256(layer), Size: int64(len(layer)),
			},
			Subject: sha256.Sum256([]byte("a chart's manifest")), Role: signatures.RolePublisher, Location: "app/_blobs/provenance",
		})
		c := read(object)
		arrive(object)
		if write(c, backoff) {
			t.Error("the check's deferral was written over the layer's arrival")
		}
		if got := row(c.Signature.ID); got != "pending::0:true:true" {
			t.Fatalf("after the layer's arrival during the check: %s, want pending::0:true:true (due at once, no attempt spent)", got)
		}
		if !write(read(object), backoff) {
			t.Error("a deferral with no arrival since its read was not written")
		}
		if got := row(c.Signature.ID); got != "pending::1:true:false" {
			t.Fatalf("a deferral with no arrival since its read: %s, want pending::1:true:false (an attempt spent, the back-off)", got)
		}
	})

	t.Run("the subject that arrives while its check finds it not stored", func(t *testing.T) {
		envelope := []byte(`{"payload":"","signatures":[]}`)
		subject := sha256.Sum256([]byte("an image's manifest"))
		object := record(signatures.Candidate{
			Object:  signatures.Object{SHA256: sha256.Sum256(envelope), Scheme: signatures.SchemeNotationJWS, Raw: envelope, Size: int64(len(envelope))},
			Subject: subject, Role: signatures.RolePublisher, Location: "app/_manifests/notation",
		})
		c := read(object)
		if c.SubjectStored {
			t.Fatal("the subject is stored before it arrived")
		}
		arrive(subject)
		if write(c, sigstore.Deferral{State: signatures.StatePending, Reason: signatures.ReasonSubjectMissing}) {
			t.Error("the check's deferral was written over the subject's arrival")
		}
		if got := row(c.Signature.ID); got != "pending::0:true:true" {
			t.Fatalf("after the subject's arrival during the check: %s, want pending::0:true:true (due at once, not waiting for it)", got)
		}
	})
}
