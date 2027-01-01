package deb

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// keysStore is the part of the data port a release fill touches: the address and the keys its transaction reads and the records it writes. The other
// methods of Store are not called by OnFill for a release and stay nil.
type keysStore struct {
	Store
	url        string
	keys       rows.UpstreamKeys
	passed     bool // deb.acceptExpiredReleases
	rolledBack bool
	recorded   []rows.ReleaseRecord
}

func (s *keysStore) UpstreamNow(context.Context, formats.Tx, int64) (rows.Upstream, error) {
	return rows.Upstream{URL: s.url, Keys: s.keys, AcceptExpiredReleases: s.passed}, nil
}

func (s *keysStore) RecordRelease(_ context.Context, _ formats.Tx, in rows.ReleaseRecord) (rows.ReleaseDecision, error) {
	s.recorded = append(s.recorded, in)
	return rows.ReleaseDecision{Stored: !s.rolledBack, RolledBack: s.rolledBack}, nil
}

// testKey is a signing key of the tests with its armored public certificate and fingerprint.
type testKey struct {
	key         *openpgp.Key
	public, fpr string
}

func newTestKey(t *testing.T) testKey {
	t.Helper()
	now := time.Now()
	secret, public, _, err := openpgp.Generate("test", now.Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, now, openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	certs, err := openpgp.ParseStoredCertificates(public, openpgp.Limits{})
	if err != nil || len(certs) != 1 {
		t.Fatalf("the public certificate: %v", err)
	}
	return testKey{key: key, public: string(public), fpr: certs[0].Fingerprint}
}

// R-DEB-020, Q-DEB-133: a release whose fetch began under one set of upstream keys is recorded under the set its fill's transaction reads.
// A key change that committed while the upstream answered is not undone by the fill: a release that only a removed key signed is
// refused and nothing is recorded, a release a key of the new set also signs is recorded with that key, and a remote whose keys were
// all removed records it unverified.
func TestR_DEB_020_AFillIsRecordedUnderTheKeysItsTransactionReads(t *testing.T) {
	a, b := newTestKey(t), newTestKey(t)
	now := time.Now()
	doc := releaseText(now.Add(-time.Minute), "stable")
	signed := func(keys ...*openpgp.Key) []byte {
		out, err := openpgp.ClearSign(doc, keys, now.Add(-time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	byA, byAB := signed(a.key), signed(a.key, b.key)
	fill := func(prepared []byte, keysAtFetch, keysAtCommit string) (*keysStore, error) {
		t.Helper()
		p, err := prepare(t, keysAtFetch, "dists/stable/InRelease", prepared)
		if err != nil {
			t.Fatalf("prepare: %v", err)
		}
		st := &keysStore{keys: rows.UpstreamKeys{Armored: keysAtCommit}}
		_, err = New().Remote().OnFill(context.Background(), nil, formats.FillEvent{
			Repo: formats.RepoRef{ID: 7}, Path: formats.Path{Path: "dists/stable/InRelease"}, Prepared: p, FetchedAt: now, Data: st,
		})
		return st, err
	}

	// The keys did not change: the signer of the fetch is recorded.
	st, err := fill(byA, "pub   vendor\n"+a.public, a.public) // a key file as it is published, with text before the block (Q-RPM-1870)
	if err != nil || len(st.recorded) != 1 || st.recorded[0].VerifiedBy != a.fpr {
		t.Fatalf("unchanged keys: %v, %+v", err, st.recorded)
	}
	// a was replaced by b while the upstream answered: the release only a signed is refused as a signature failure, nothing recorded.
	st, err = fill(byA, a.public, b.public)
	if codeOf(err) != errs.CodeDebUpstreamSignatureInvalid || len(st.recorded) != 0 {
		t.Errorf("a key removed during the fetch: %v, %d records", err, len(st.recorded))
	}
	// The release a and b sign is recorded with b, the key that is still in the set.
	st, err = fill(byAB, a.public, b.public)
	if err != nil || len(st.recorded) != 1 || st.recorded[0].VerifiedBy != b.fpr {
		t.Errorf("co-signed release: %v, %+v", err, st.recorded)
	}
	// Every key was removed: the release is recorded without a signer and without keys.
	st, err = fill(byA, a.public, "")
	if err != nil || len(st.recorded) != 1 || st.recorded[0].VerifiedBy != "" || st.recorded[0].KeysSet {
		t.Errorf("keys removed: %v, %+v", err, st.recorded)
	}
	// Keys were set while a remote without keys fetched: the release is verified now, and one the new key does not sign is refused.
	st, err = fill(byA, "", a.public)
	if err != nil || len(st.recorded) != 1 || st.recorded[0].VerifiedBy != a.fpr {
		t.Errorf("keys set during the fetch: %v, %+v", err, st.recorded)
	}
	if _, err = fill(byA, "", b.public); codeOf(err) != errs.CodeDebUpstreamSignatureInvalid {
		t.Errorf("a foreign key set during the fetch: %v", err)
	}
}

// TestR_DEB_020_AnExpiredKeyVerifiesTheReleaseOfAnArchive: with deb.acceptExpiredKeys a remote stores the InRelease a key that has expired
// since signed while it was valid, and refuses one dated after the key's end; without the setting it stores neither, with the answer it
// always gave. A setting switched off while the upstream answered holds for the fill, which records nothing (Q-DEB-7390). Milliseconds, a
// key of 1 KB made by the test and releases of 200 bytes.
func TestR_DEB_020_AnExpiredKeyVerifiesTheReleaseOfAnArchive(t *testing.T) {
	now := time.Now()
	created := now.Add(-1000 * 24 * time.Hour)
	vendor := openpgptest.SignerOf(t, "Vendor 2022", "keys@example.com", created, 365*24*time.Hour)
	signedAt := func(at time.Time) []byte { return vendor.Clear(t, releaseText(at, "stable"), at) }
	inTime, late := signedAt(created.Add(30*24*time.Hour)), signedAt(created.Add(400*24*time.Hour))

	path := formats.Path{Path: "dists/stable/InRelease"}
	fetch := func(doc []byte, accept bool) (formats.Prepared, error) {
		rc := remoteContext(t, "https://deb.example/debian/", vendor.Public)
		if accept {
			rc.Settings = []byte(`{"acceptExpiredKeys":true,` + string(rc.Settings[1:]))
		}
		return New().Remote().PrepareFill(context.Background(), rc, path, "", bytes.NewReader(doc), int64(len(doc)))
	}
	for name, c := range map[string]struct {
		doc    []byte
		accept bool
		says   string
	}{
		"signed in time, without the setting": {inTime, false, "that was valid then and now (key_invalid)"},
		"signed late, without the setting":    {late, false, "that was valid then and now (key_invalid)"},
		"signed late, with the setting":       {late, true, "that was valid when it signed (key_invalid)"},
	} {
		if _, err := fetch(c.doc, c.accept); codeOf(err) != errs.CodeDebUpstreamSignatureInvalid || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want the refusal %q", name, err, c.says)
		}
	}
	p, err := fetch(inTime, true)
	if err != nil {
		t.Fatalf("signed in time, with the setting: %v", err)
	}
	for _, accept := range []bool{true, false} {
		st := &keysStore{keys: rows.UpstreamKeys{Armored: strings.TrimSpace(vendor.Public), AcceptExpired: accept}}
		_, err := New().Remote().OnFill(context.Background(), nil, formats.FillEvent{
			Repo: formats.RepoRef{ID: 7}, Path: path, Prepared: p, FetchedAt: now, Data: st,
		})
		switch {
		case accept && (err != nil || len(st.recorded) != 1 || st.recorded[0].VerifiedBy == "" || !st.recorded[0].AcceptExpired):
			t.Errorf("the setting on at the commit: %v, %+v", err, st.recorded)
		case !accept && (codeOf(err) != errs.CodeDebUpstreamSignatureInvalid || len(st.recorded) != 0):
			t.Errorf("the setting switched off during the fetch: %v, %d records", err, len(st.recorded))
		}
	}
}

// TestR_DEB_019_AReleasePastItsValidUntilIsRefusedUnlessTheRemoteTakesIt: a signed release whose Valid-Until has passed is refused with the
// date, the reason and the setting that takes it; a repository the product declares names no setting. With deb.acceptExpiredReleases it is
// prepared with its signer, while a release of another suite and one no key signs are refused as ever (Q-DEB-23060). A change of the keys
// or of the setting during the fetch judges it by what the fill's transaction reads. Milliseconds, releases of 200 bytes.
func TestR_DEB_019_AReleasePastItsValidUntilIsRefusedUnlessTheRemoteTakesIt(t *testing.T) {
	now := time.Now()
	a, b := newTestKey(t), newTestKey(t)
	passed := now.Add(-26 * time.Hour).UTC().Truncate(time.Second)
	doc := append([]byte("Valid-Until: "+passed.Format("Mon, 02 Jan 2006 15:04:05 MST")+"\n"), releaseText(now.Add(-48*time.Hour), "stable")...)
	signed, err := openpgp.ClearSign(doc, []*openpgp.Key{a.key, b.key}, now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(path, keys, project string, accept bool) (formats.Prepared, error) {
		rc := remoteContext(t, "https://deb.example/debian/", keys)
		rc.Repo = &repository.Repository{Name: qname.Repo{Project: project, Key: "archive"}}
		if accept {
			rc.Settings = []byte(`{"acceptExpiredReleases":true,` + string(rc.Settings[1:]))
		}
		return New().Remote().PrepareFill(context.Background(), rc, formats.Path{Path: path}, "", bytes.NewReader(signed), int64(len(signed)))
	}
	const inRelease = "dists/stable/InRelease"
	for _, project := range []string{"web", wellknown.ProjectKey} {
		_, err := fetch(inRelease, a.public, project, false)
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeDebReleaseInvalid || !strings.Contains(e.Detail, "elease of stable was valid until "+passed.Format(time.DateOnly)) ||
			e.Extensions["reason"] != release.ReasonValidUntilPassed || e.Extensions["validUntil"] != passed.Format(time.RFC3339) {
			t.Errorf("%s: %v %+v", project, err, e)
		}
		if names := strings.Contains(err.Error(), "deb.acceptExpiredReleases"); names != (project == "web") {
			t.Errorf("%s: the refusal names the setting: %v", project, names)
		}
	}
	if _, err := fetch("dists/testing/InRelease", a.public, "web", true); codeOf(err) != errs.CodeDebReleaseInvalid || !strings.Contains(err.Error(), "testing") {
		t.Errorf("another suite, with the setting: %v", err)
	}
	if _, err := fetch(inRelease, newTestKey(t).public, "web", true); codeOf(err) != errs.CodeDebUpstreamSignatureInvalid {
		t.Errorf("a foreign key, with the setting: %v", err)
	}
	p, err := fetch(inRelease, a.public, "web", true)
	if err != nil {
		t.Fatalf("with the setting: %v", err)
	}
	fill := func(st *keysStore) error {
		_, err := New().Remote().OnFill(context.Background(), nil, formats.FillEvent{
			Repo: formats.RepoRef{ID: 7}, Path: formats.Path{Path: inRelease}, Prepared: p, FetchedAt: now, Data: st,
		})
		return err
	}
	st := &keysStore{keys: rows.UpstreamKeys{Armored: strings.TrimSpace(b.public)}, passed: true}
	if err := fill(st); err != nil || len(st.recorded) != 1 || st.recorded[0].VerifiedBy != b.fpr {
		t.Errorf("the keys changed during the fetch: %v, %+v", err, st.recorded)
	}
	st = &keysStore{keys: rows.UpstreamKeys{Armored: strings.TrimSpace(a.public)}}
	if _, expired := release.Expired(fill(st)); !expired || len(st.recorded) != 0 {
		t.Errorf("the setting switched off during the fetch: expired %v, %+v", expired, st.recorded)
	}
}

// TestR_DEB_019_AReleaseOlderThanTheFloorIsRefusedWhereNoneIsStored: the fill of a release older than its directory's floor keeps the
// document the remote holds, gone at the upstream or not, and is refused where it holds none, as after a restore without remote caches
// (Q-DEB-37510). Milliseconds, a release of 200 bytes.
func TestR_DEB_019_AReleaseOlderThanTheFloorIsRefusedWhereNoneIsStored(t *testing.T) {
	now := time.Now()
	k := newTestKey(t)
	signed, err := openpgp.ClearSign(releaseText(now.Add(-time.Minute), "stable"), []*openpgp.Key{k.key}, now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	p, err := prepare(t, k.public, "dists/stable/InRelease", signed)
	if err != nil {
		t.Fatal(err)
	}
	fill := func(storedAt time.Time) (formats.FillDecision, error) {
		st := &keysStore{keys: rows.UpstreamKeys{Armored: strings.TrimSpace(k.public)}, rolledBack: true}
		return New().Remote().OnFill(context.Background(), nil, formats.FillEvent{
			Repo: formats.RepoRef{ID: 7}, Path: formats.Path{Path: "dists/stable/InRelease"}, Prepared: p, StoredAt: storedAt, FetchedAt: now, Data: st,
		})
	}
	if d, err := fill(now.Add(-time.Hour)); err != nil || d != formats.FillKeepStored {
		t.Errorf("with a stored release: %v, %v, want it kept", d, err)
	}
	if _, err := fill(time.Time{}); codeOf(err) != errs.CodeDebReleaseInvalid || !errors.Is(err, release.ErrRolledBack) {
		t.Errorf("without one: %v, want the refusal", err)
	}
}

// TestR_DEB_019_AReleaseOfAnAddressTheRepositoryHasLeftIsNotRecorded: a fill whose request was built from another address than the one its
// transaction reads records nothing and asks to retry, whether the remote holds a copy or not (Q-DEB-45090). Milliseconds, a release of
// 200 bytes.
func TestR_DEB_019_AReleaseOfAnAddressTheRepositoryHasLeftIsNotRecorded(t *testing.T) {
	now := time.Now()
	k := newTestKey(t)
	signed, err := openpgp.ClearSign(releaseText(now.Add(-time.Minute), "stable"), []*openpgp.Key{k.key}, now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	p, err := prepare(t, k.public, "dists/stable/InRelease", signed)
	if err != nil {
		t.Fatal(err)
	}
	const left, current = "https://old.example/debian/", "https://new.example/debian/"
	for _, storedAt := range []time.Time{{}, now.Add(-time.Hour)} {
		for from, records := range map[string]int{left: 0, current: 1} {
			st := &keysStore{url: current, keys: rows.UpstreamKeys{Armored: strings.TrimSpace(k.public)}}
			_, err := New().Remote().OnFill(context.Background(), nil, formats.FillEvent{
				Repo: formats.RepoRef{ID: 7}, Path: formats.Path{Path: "dists/stable/InRelease"}, Prepared: p, Upstream: from, StoredAt: storedAt,
				FetchedAt: now, Data: st,
			})
			if len(st.recorded) != records || (records == 1 && (err != nil || st.recorded[0].Upstream != current)) || (records == 0 && codeOf(err) != errs.CodeUnavailable) {
				t.Errorf("from %s, stored %t: %v, records %+v", from, !storedAt.IsZero(), err, st.recorded)
			}
		}
	}
}
