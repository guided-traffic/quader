//go:build integration

package vsxremote

import (
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// Integration, area vsxremote: what refuses a fill through the whole stack. A .vsix whose .sha256, whose listed signature or whose
// identity does not hold answers 502 with its code and stores nothing, and so does one no key of the remote's upstream keys signs; a .vsix whose key the upstream does not serve is stored as Key
// unavailable, and its signature, No key at first, is checked again once the remote stores the key. Each check's cases are the unit tests' (internal/formats/vsx fill_test.go); here one case each shows the engine's answer.
func TestR_VSX_014_And_R_VSX_015_AFillThatDoesNotHoldIsNotStored(t *testing.T) {
	e := newEnv(t)
	spec := func(name string) vsxtest.Spec { return vsxtest.Spec{Namespace: "acme", Name: name, Version: "1.0.0"} }
	misstated, forged, other, keyless := spec("misstated"), spec("forged"), spec("other"), spec("keyless")
	unserved, lost := spec("unserved"), e.second
	e.stub.Add("hub",
		vsxstub.Version{Spec: misstated, Key: &e.key, Published: published, WrongSHA256: true},
		vsxstub.Version{Spec: forged, Key: &e.key, Published: published, WrongSignature: true},
		vsxstub.Version{Spec: other, Key: &e.key, Published: published, Serve: vsxtest.VSIX(spec("another"))},
		vsxstub.Version{Spec: keyless, Key: &lost, Published: published},
		vsxstub.Version{Spec: unserved, Key: &lost, Published: published},
	)
	e.stub.ForgetKey("hub", lost.ID)

	for _, c := range []struct {
		name string
		spec vsxtest.Spec
		code string
	}{
		{"a .vsix that is not what its .sha256 states", misstated, "upstream_integrity_mismatch"},
		{"a .vsix its listed signature does not verify", forged, "vsx_upstream_signature_invalid"},
		{"a .vsix of another extension", other, "upstream_package_mismatch"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			e.refused(e.get(remote, c.spec.VSIXPath(), e.alice), c.spec.VSIXPath(), http.StatusBadGateway, c.code)
			if n := e.items(remote, c.spec.VSIXPath()); n != 0 {
				t.Errorf("the refused .vsix is stored %d times", n)
			}
			if n := e.st.Number(`SELECT count(*) FROM vsx_files WHERE repo_id = $1 AND folded = $2`, e.repoID(remote), "acme."+c.spec.Name); n != 0 {
				t.Errorf("the refused .vsix has %d rows", n)
			}
		})
	}

	// The remote's vsx.upstreamKeys decide (Q-VSX-9660): the registry's own signature by another key does not count, and a listed key
	// verifies where the registry serves none, in the fill and in the signature's check afterwards.
	t.Run("a remote with upstream keys stores what one of them signs, and nothing else", func(t *testing.T) {
		e := e.at(t)
		good := spec("signed")
		e.stub.Add("hub", vsxstub.Version{Spec: good, Key: &e.key, Published: published})
		e.refused(e.get(pinned, good.VSIXPath(), e.alice), good.VSIXPath(), http.StatusBadGateway, "vsx_upstream_key_untrusted")
		fetched := e.stub.Counts().Sum(func(x stubkit.Entry) bool { return strings.HasSuffix(x.Path, good.FileName(".vsix")) })
		if n := e.items(pinned, good.VSIXPath()); n != 0 || fetched != 0 {
			t.Errorf("the refused .vsix is stored %d times and was fetched %d times, want neither", n, fetched)
		}
		if a := e.get(pinned, unserved.VSIXPath(), e.alice); a.Status != http.StatusOK {
			t.Fatalf("a .vsix a listed key signs: %d %.300s", a.Status, a.Body)
		}
		if got := e.st.Text(`SELECT signature FROM vsx_files WHERE repo_id = $1 AND folded = 'acme.unserved'`, e.repoID(pinned)); got != "verified" {
			t.Errorf("the file's row %q, want verified", got)
		}
		sum := sha256.Sum256(vsxtest.VSIX(unserved))
		testenv.WaitFor(t, "the verdict by the listed key", 30*time.Second, func() bool {
			return e.st.Text(`SELECT coalesce(string_agg(s.state, ','), '') FROM signatures s WHERE s.subject_sha256 = $1`, sum[:]) == "valid"
		})
	})

	t.Run("a .vsix whose key the upstream does not serve is stored as Key unavailable", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(remote, keyless.VSIXPath(), e.alice); a.Status != http.StatusOK {
			t.Fatalf("the .vsix: %d %.300s", a.Status, a.Body)
		}
		got := e.st.Text(`SELECT signature || ' ' || key_id FROM vsx_files WHERE repo_id = $1 AND folded = 'acme.keyless'`, e.repoID(remote))
		if want := "key_unavailable " + lost.ID; got != want {
			t.Errorf("the file's row %q, want %q", got, want)
		}
	})

	// H-4580's case (Q-VSX-70): the store reads No key while the key is missing, and a key the remote stores later has the signature
	// checked again, with no other request of the .vsix.
	t.Run("a key the remote stores later has the signature that read No key checked again", func(t *testing.T) {
		e := e.at(t)
		sum := sha256.Sum256(vsxtest.VSIX(keyless))
		state := func() string {
			return e.st.Text(`SELECT coalesce(string_agg(s.state, ','), '') FROM signatures s WHERE s.subject_sha256 = $1`, sum[:])
		}
		testenv.WaitFor(t, "the verdict No key", 30*time.Second, func() bool { return state() == "no_key" })
		e.stub.Add("hub", vsxstub.Version{Spec: keyless, Key: &lost, Published: published})
		// The key's 404 is remembered for the remote's period of a missing document (R-REPO-028); an administrator's invalidation ends it.
		inv := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+remote+"/cache/invalidate", e.admin,
			[]byte(`{"scope":"negative","path":"`+lost.Path()+`"}`), "Content-Type", "application/json")
		if inv.Status >= 300 {
			t.Fatalf("the invalidation: %d %.300s", inv.Status, inv.Body)
		}
		testenv.WaitFor(t, "the key served", 10*time.Second, func() bool { return e.get(remote, lost.Path(), e.alice).Status == http.StatusOK })
		testenv.WaitFor(t, "the verdict by the stored key", 30*time.Second, func() bool { return state() == "valid" })
	})
}
