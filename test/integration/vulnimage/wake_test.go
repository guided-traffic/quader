//go:build integration

package vulnimage

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The end of a run that found nothing due (Q-VULN-268, Q-VULN-367) against PostgreSQL, without a replica: the test writes the manifests
// and the scan rows, asks the job's statements Due and NextNew in the order the run does, and moves a row's not_before to stand for the
// time that passed between them. Rows of bytes.

// wake is a stack without a replica and the store of the job's statements.
type wake struct {
	t      *testing.T
	st     *testenv.Stack
	images *store.Images
}

func newWake(t *testing.T) *wake {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "vulnwake"})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "vulnwake", "worker", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return &wake{t: t, st: st, images: store.NewImages(db, store.SourceTrivy)}
}

// manifest stores an image manifest of the name in the repository, as the format records one at its commit, and returns its digest.
func (w *wake) manifest(repo, name string) [32]byte {
	w.t.Helper()
	d := sha256.Sum256([]byte(repo + "/" + name))
	w.st.Exec(`INSERT INTO oci_manifests (repo_id, name, digest, media_type, size, image) SELECT id, $2, $3, $4, 2, true FROM repositories WHERE key = $1`,
		repo, name, d[:], manifestType)
	return d
}

// row writes the scan row of a manifest as a discovery left it: pending, due after the offset from now (negative: its delay has ended).
func (w *wake) row(repo, name string, after time.Duration) {
	w.t.Helper()
	d := w.manifest(repo, name)
	w.st.Exec(`INSERT INTO vuln_image_scan (repo_id, name, digest, tool, not_before)
		SELECT id, $2, $3, 'trivy', now() + make_interval(secs => $4) FROM repositories WHERE key = $1`, repo, name, d[:], after.Seconds())
}

// due is what the run's look at the due rows returns.
func (w *wake) due() []store.ImageDue {
	w.t.Helper()
	rows, err := w.images.Due(w.t.Context(), dbDigest(1), store.Retry{MaxAttempts: 5}, 10)
	if err != nil {
		w.t.Fatal(err)
	}
	return rows
}

// next is what the run asks once nothing is due: how long until a discovered row is due, and whether one waits.
func (w *wake) next() (time.Duration, bool) {
	w.t.Helper()
	wait, ok, err := w.images.NextNew(w.t.Context())
	if err != nil {
		w.t.Fatal(err)
	}
	return wait, ok
}

// R-VULN-034, Q-VULN-367: a pushed image whose scan delay ends after the run's look at the due rows and before its look at what still waits
// (VulnImageDue, then VulnImageNextNew) is due at once in the second look, so the run wakes the next run at once instead of leaving the
// image to the task's schedule; and that run finds it due. Integration, a fifth of a second, rows of bytes.
func TestR_VULN_034_AnImageWhoseScanDelayEndsAfterTheRunsLastLookWakesTheNextRunAtOnce(t *testing.T) {
	w := newWake(t)
	w.st.Repository("docker", "local", "oci", "")
	w.manifest("docker", "app")
	if _, err := w.images.Discover(t.Context(), time.Hour, 100); err != nil {
		t.Fatal(err)
	}
	if due := w.due(); len(due) != 0 {
		t.Fatalf("%d rows due during the scan delay", len(due))
	}
	if wait, ok := w.next(); !ok || wait < 59*time.Minute {
		t.Fatalf("NextNew = %s, %t during the scan delay of an hour", wait, ok)
	}
	// The run looked at the due rows, found none, and the delay ends before it asks what still waits.
	w.st.Exec(`UPDATE vuln_image_scan SET not_before = now() - interval '1 millisecond'`)
	if wait, ok := w.next(); !ok || wait != 0 {
		t.Fatalf("NextNew = %s, %t once the delay ended after the run's look at the due rows, want 0, true: the image waits for the schedule", wait, ok)
	}
	if due := w.due(); len(due) != 1 || due[0].Name != "app" {
		t.Fatalf("the run woken at once finds %+v due, want the image app", due)
	}
}

// R-VULN-034, R-VULN-042, Q-VULN-367: the rows of a repository that is disabled or being deleted are never due, so they wake no run: neither
// one whose delay has ended, which would wake a run at once that finds nothing due and wakes the next at once again, nor one that still
// waits, which would wake a run for nothing at its time. Integration, a fifth of a second, rows of bytes.
func TestR_VULN_034_AnImageOfARepositoryThatIsDisabledOrBeingDeletedWakesNoRun(t *testing.T) {
	w := newWake(t)
	w.st.Repository("docker-off", "local", "oci", `{"disabled":true}`)
	w.st.Repository("docker-gone", "local", "oci", "")
	w.st.Exec(`UPDATE repositories SET lifecycle = 'deleting' WHERE key = 'docker-gone'`)
	for _, repo := range []string{"docker-off", "docker-gone"} {
		w.row(repo, "ended", -time.Second)
		w.row(repo, "waits", time.Hour)
	}
	if due := w.due(); len(due) != 0 {
		t.Fatalf("%+v due in repositories that are disabled or being deleted", due)
	}
	if wait, ok := w.next(); ok {
		t.Fatalf("NextNew = %s, true: the rows of repositories that are disabled or being deleted wake a run that finds nothing due", wait)
	}
}
