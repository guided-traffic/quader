package deb

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// noDatabase is a runner whose every transaction fails: the claim of the security event is refused, and the count stands alone.
type noDatabase struct{}

func (noDatabase) InTx(context.Context, func(meta.Tx) error) error {
	return errors.New("no database in a unit test")
}

// documents is an upstream of a background run that answers each path from a map: a body, an error, or not found.
type documents struct {
	bodies map[string][]byte
	errs   map[string]error
	asked  []string
}

func (d *documents) Base() *url.URL            { return &url.URL{Scheme: "https", Host: "deb.example"} }
func (d *documents) Settings() json.RawMessage { return nil }
func (d *documents) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("not used")
}
func (d *documents) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}
func (d *documents) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	d.asked = append(d.asked, path)
	if err := d.errs[path]; err != nil {
		return nil, false, err
	}
	b, ok := d.bodies[path]
	return b, ok, nil
}

type counted struct{ repo, reason string }

// A job that meets a release no key of deb.upstreamKeys verifies counts it in quader_deb_upstream_signature_failures_total, as a
// client's request does (H-738 closed, Q-DEB-146): the fill's refusal of an InRelease that the parse's or the shadowing check's fetch
// receives, and the pair Release and Release.gpg the job verifies itself. Another error of a fill counts nothing.
func TestR_DEB_020_AFailedVerificationAJobMeetsIsCounted(t *testing.T) {
	st, err := New(Options{DB: noDatabase{}, Recorder: audit.Nop{}})
	if err != nil {
		t.Fatal(err)
	}
	var got []counted
	st.BindSignatureCounter(func(repo, reason string) { got = append(got, counted{repo, reason}) })
	keys, _ := publicKey(t)
	info := repoInfo{ID: 7, Class: "remote", Format: "deb", Project: "p", Key: "debian", Keys: keys}
	j := &RemoteJobs{Store: st}
	ctx := context.Background()

	refused := errs.E(errs.UpstreamFailed, errs.CodeDebUpstreamSignatureInvalid, "refused",
		errs.WithFields(errs.FieldError{Pointer: release.SignatureReasonPointer, Code: openpgp.ReasonUnknownKey}))
	up := &documents{errs: map[string]error{"dists/stable/InRelease": refused}}
	if err := j.fetchRelease(ctx, up, info, info.ID, "dists/stable"); !errors.Is(err, refused) {
		t.Fatalf("the fetch of a refused InRelease = %v, want the fill's error", err)
	}
	if want := []counted{{"p/debian", openpgp.ReasonUnknownKey}}; !slices.Equal(got, want) {
		t.Fatalf("counted %v, want %v", got, want)
	}

	// No InRelease; a Release whose Release.gpg is no signature: the job's own verification fails and counts once.
	got = nil
	up = &documents{bodies: map[string][]byte{
		"dists/stable/Release":     []byte("Suite: stable\nDate: Mon, 09 Nov 2026 10:00:00 UTC\n"),
		"dists/stable/Release.gpg": []byte("not a signature"),
	}}
	if err := j.fetchRelease(ctx, up, info, info.ID, "dists/stable"); err != nil {
		t.Fatalf("the pair: %v", err)
	}
	if len(got) != 1 || got[0].repo != "p/debian" || got[0].reason == "" {
		t.Fatalf("counted %v, want one failure of p/debian", got)
	}

	// A fill that failed for another reason is no signature failure.
	got = nil
	up = &documents{errs: map[string]error{"dists/stable/InRelease": errs.E(errs.UpstreamFailed, errs.CodeDebReleaseInvalid, "garbage")}}
	if err := j.fetchRelease(ctx, up, info, info.ID, "dists/stable"); err == nil || len(got) != 0 {
		t.Fatalf("another failure: %v, counted %v", err, got)
	}
}

// A replica asks the database for the claim of the security event at most once a minute per repository and directory: the claim
// decides the once an hour for the cluster, this bounds the statements a broken upstream causes (Q-DEB-146).
func TestR_DEB_020_AReplicaAsksForTheClaimOnceAMinutePerDirectory(t *testing.T) {
	var c signatureClaims
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	if !c.due("7|dists/stable", t0) || c.due("7|dists/stable", t0.Add(59*time.Second)) {
		t.Fatal("a second claim within the minute was asked for")
	}
	if !c.due("7|dists/testing", t0.Add(time.Second)) {
		t.Fatal("another directory waited for the first")
	}
	if !c.due("7|dists/stable", t0.Add(time.Minute)) {
		t.Fatal("the claim was not asked for after the minute")
	}
	if !c.due("7|dists/unstable", t0.Add(2*time.Minute)) || len(c.last) != 1 {
		t.Errorf("%d entries remembered, want the one asked in the last minute", len(c.last))
	}
}
