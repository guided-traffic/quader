package deb

import (
	"context"
	"crypto/sha256"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// pairStore answers the record of a verified Release with a fixed decision and holds no stored release.
type pairStore struct {
	restStore
	dec      rows.ReleaseDecision
	recorded int
}

func (*pairStore) Releases(context.Context, int64, []string) ([]rows.Release, error) { return nil, nil }

func (s *pairStore) RecordVerified(context.Context, rows.ReleaseRecord) (rows.ReleaseDecision, error) {
	s.recorded++
	return s.dec, nil
}

// TestR_DEB_019_APairIsServedOnlyWhenItsRecordIsStored: a Release and its Release.gpg that verify are served only when the record of
// the Release is stored. A Release older than the directory's floor, validly signed and within its Valid-Until, is refused with 502
// deb_release_invalid, whether the engine stored it or served it without storing while the object store took no fills (Q-DEB-173,
// H-2467); a Release whose signer left the keys while it was verified is refused as unverified (Q-DEB-133), and one of an address the
// repository has left asks to retry (Q-DEB-45090). Milliseconds, a few bytes.
func TestR_DEB_019_APairIsServedOnlyWhenItsRecordIsStored(t *testing.T) {
	k := newTestKey(t)
	rel := releaseText(time.Now().Add(-time.Minute), "stable")
	sig, err := openpgp.DetachSign(rel, []*openpgp.Key{k.key}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		dec  rows.ReleaseDecision
		code string
	}{
		{"stored", rows.ReleaseDecision{Stored: true}, ""},
		{"older than the floor", rows.ReleaseDecision{RolledBack: true}, errs.CodeDebReleaseInvalid},
		{"its signer left the keys", rows.ReleaseDecision{}, errs.CodeDebUpstreamSignatureInvalid},
		{"the repository left its address", rows.ReleaseDecision{Moved: true}, errs.CodeUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := New()
			st := &pairStore{dec: tc.dec}
			h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: st, Resolver: noShadow{}, Remote: &formattest.MemRemote{}})
			rq, err := h.NewRequest(context.Background(), http.MethodGet, "dists/stable/Release", nil)
			if err != nil {
				t.Fatal(err)
			}
			err = f.verifyPair(context.Background(), rq, st, "dists/stable", docView{sum: sha256.Sum256(rel)}, rel, sig, Settings{UpstreamKeys: k.public})
			if st.recorded != 1 {
				t.Errorf("recorded %d times, want once", st.recorded)
			}
			if got := codeOf(err); got != tc.code || (tc.code == "" && err != nil) {
				t.Errorf("%v, want code %q", err, tc.code)
			}
		})
	}
}
