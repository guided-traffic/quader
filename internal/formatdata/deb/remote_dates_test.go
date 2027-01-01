package deb

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// verifiedRows are the verified releases of a remote in memory, each with the digest it was recorded with.
type verifiedRows map[[2]string][32]byte

func (v verifiedRows) Verified(context.Context, int64) (out []rows.Release, err error) {
	for k, sum := range v {
		out = append(out, rows.Release{Dir: k[0], Document: k[1], SHA256: sum})
	}
	return out, nil
}

func (v verifiedRows) Unverify(_ context.Context, _ int64, dir, document string, sum [32]byte) error {
	if v[[2]string{dir, document}] == sum {
		delete(v, [2]string{dir, document})
	}
	return nil
}

// replacing is an upstream whose document at path is replaced, and recorded with its new digest, while the pass reads it.
type replacing struct {
	*documents
	path    string
	replace func()
}

func (r replacing) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	if path == r.path {
		r.replace()
	}
	return r.documents.Document(ctx, path, variant)
}

// Once deb.acceptExpiredReleases is off, the remote's job leaves the mark to the stored releases whose date it reads and finds within it or
// absent (R-DEB-019). One whose Valid-Until has passed loses it, and so does one whose date cannot be read: the cache holds the document no
// more or holds other bytes than the recorded ones, its text is no release, or the repository is disabled and the engine refuses the read.
// A document that was replaced while it was read keeps the mark of its new record. The InRelease and the Release of a pair are judged alike.
// Unit tier, releases of 200 bytes.
func TestR_DEB_019_OnlyReleasesWithinTheirDateKeepTheirMark(t *testing.T) {
	key := openpgptest.SignerOf(t, "upstream", "upstream@example.com", time.Now().Add(-72*time.Hour), 0)
	past, ahead := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	up := &documents{bodies: map[string][]byte{}}
	have := verifiedRows{}
	add := func(dir, document string, until time.Time) {
		body := releaseText("stable", until)
		if document == rows.DocInRelease {
			body = key.Clear(t, body, time.Now())
		}
		up.bodies[join(dir, document)] = body
		have[[2]string{dir, document}] = sha256.Sum256(body)
	}
	for _, document := range []string{rows.DocInRelease, rows.DocRelease} {
		add("dists/past-"+document, document, past)
		add("dists/ahead-"+document, document, ahead)
		add("dists/undated-"+document, document, time.Time{})
	}
	add("", rows.DocInRelease, past) // a flat repository's
	have[[2]string{"dists/evicted", rows.DocInRelease}] = [32]byte{2}
	add("dists/other-bytes", rows.DocInRelease, ahead)
	have[[2]string{"dists/other-bytes", rows.DocInRelease}] = [32]byte{3}
	for _, document := range []string{rows.DocInRelease, rows.DocRelease} {
		up.bodies[join("dists/unreadable", document)] = []byte("no release\n")
		have[[2]string{"dists/unreadable", document}] = sha256.Sum256([]byte("no release\n"))
	}
	add("dists/disabled", rows.DocInRelease, ahead)
	up.errs = map[string]error{
		"dists/disabled/InRelease": fmt.Errorf("the run: %w", errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The repository is disabled.")),
	}
	add("dists/replaced", rows.DocInRelease, past)
	reads := replacing{documents: up, path: "dists/replaced/InRelease", replace: func() { add("dists/replaced", rows.DocInRelease, ahead) }}

	// A virtual repository over the remote names the passed date, where the remote asks it (R-DEB-025).
	for _, c := range []struct {
		dir, document string
		accept        bool
		want          string
	}{
		{"dists/past-InRelease", rows.DocInRelease, false, ReasonMemberExpired},
		{"dists/past-Release", rows.DocRelease, false, ReasonMemberExpired},
		{"dists/past-InRelease", rows.DocInRelease, true, ReasonMemberUnverified},
		{"dists/ahead-InRelease", rows.DocInRelease, false, ReasonMemberUnverified},
		{"dists/evicted", rows.DocInRelease, false, ReasonMemberUnverified},
	} {
		info, rel := repoInfo{AcceptExpiredReleases: c.accept}, rows.Release{Dir: c.dir, Document: c.document}
		if got := (&RemoteJobs{}).unusedReason(context.Background(), up, info, rel); got != c.want {
			t.Errorf("%s, the setting %v: %s, want %s", c.dir, c.accept, got, c.want)
		}
	}

	if err := (&RemoteJobs{}).withdrawExpired(context.Background(), reads, have, 7); err != nil {
		t.Fatal(err)
	}
	var left []string
	for k := range have {
		left = append(left, k[0])
	}
	slices.Sort(left)
	want := []string{"dists/ahead-InRelease", "dists/ahead-Release", "dists/replaced", "dists/undated-InRelease", "dists/undated-Release"}
	if !slices.Equal(left, want) {
		t.Errorf("verified after the pass: %v, want %v", left, want)
	}
}

// A read that fails for the store or the database says nothing about the release: the pass fails, for its next attempt, and the release
// keeps its mark until then (R-DEB-019). Unit tier, one release of 200 bytes.
func TestR_DEB_019_AnOutageTakesNoMark(t *testing.T) {
	body := releaseText("stable", time.Now().Add(-time.Hour))
	outage := errors.New("the store does not answer")
	up := &documents{bodies: map[string][]byte{"dists/stable/Release": body}, errs: map[string]error{"dists/stable/Release": outage}}
	have := verifiedRows{{"dists/stable", rows.DocRelease}: sha256.Sum256(body)}
	if err := (&RemoteJobs{}).withdrawExpired(context.Background(), up, have, 7); !errors.Is(err, outage) || len(have) != 1 {
		t.Errorf("the pass over a store that does not answer: %v, %d releases verified", err, len(have))
	}
	up.errs = nil
	if err := (&RemoteJobs{}).withdrawExpired(context.Background(), up, have, 7); err != nil || len(have) != 0 {
		t.Errorf("the next attempt: %v, %d releases verified", err, len(have))
	}
}
