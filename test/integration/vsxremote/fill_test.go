//go:build integration

package vsxremote

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// Integration, area vsxremote: what refuses a fill through the whole stack. A .vsix whose .sha256, whose listed signature or whose
// identity does not hold answers 502 with its code and stores nothing; a .vsix whose key the upstream does not serve is stored as Key
// unavailable. Each check's cases are the unit tests' (internal/formats/vsx fill_test.go); here one case each shows the engine's answer.
func TestR_VSX_014_And_R_VSX_015_AFillThatDoesNotHoldIsNotStored(t *testing.T) {
	e := newEnv(t)
	spec := func(name string) vsxtest.Spec { return vsxtest.Spec{Namespace: "acme", Name: name, Version: "1.0.0"} }
	misstated, forged, other, keyless := spec("misstated"), spec("forged"), spec("other"), spec("keyless")
	lost := vsxtest.NewKey(9)
	e.stub.Add("hub",
		vsxstub.Version{Spec: misstated, Key: &e.key, Published: published, WrongSHA256: true},
		vsxstub.Version{Spec: forged, Key: &e.key, Published: published, WrongSignature: true},
		vsxstub.Version{Spec: other, Key: &e.key, Published: published, Serve: vsxtest.VSIX(spec("another"))},
		vsxstub.Version{Spec: keyless, Key: &lost, Published: published},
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
}
