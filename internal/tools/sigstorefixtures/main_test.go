package main

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore"
)

// TestR_SIG_080_TheFixturesOfOneRunVerifyUnderItsRoot: the three forms the generator writes are valid under the root it wrote beside them,
// held to the GitHub statement of their job, at their fixed time; a wrong -make is refused before anything is written. Unit, a few
// kilobytes in a temporary directory, about 0.1 s.
func TestR_SIG_080_TheFixturesOfOneRunVerifyUnderItsRoot(t *testing.T) {
	dir := t.TempDir()
	join := filepath.Join
	wheel, tarball := []byte("PK\x03\x04 a wheel of acme-tools"), []byte("a tarball of acme-tools")
	for name, data := range map[string][]byte{"acme_tools-1.0-py3-none-any.whl": wheel, "acme-tools-1.0.0.tgz": tarball} {
		if err := os.WriteFile(join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	job := ",repo=acme/tools,workflow=release.yml"
	err := run(join(dir, "trusted_root.json"), "2026-12-01T12:00:00Z", []string{
		"out=" + join(dir, "a.attestation") + ",form=attestation,file=" + join(dir, "acme_tools-1.0-py3-none-any.whl") + job,
		"out=" + join(dir, "a.provenance") + ",form=provenance,file=" + join(dir, "acme_tools-1.0-py3-none-any.whl") + job,
		"out=" + join(dir, "a.sigstore") + ",form=bundle,file=" + join(dir, "acme-tools-1.0.0.tgz") + ",name=pkg:npm/acme-tools@1.0.0" + job,
	})
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	roots := []scheme.SigstoreRoot{{AnchorID: 1, TrustedRoot: read("trusted_root.json")}}
	github := []byte(`{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":null}`)
	sum, sum512 := sha256.Sum256(wheel), sha512.Sum512(tarball)
	for name, in := range map[string]scheme.Input{
		"a.attestation": {Scheme: signatures.SchemePEP740, Role: signatures.RolePublisher, Subject: sum, SubjectName: "acme_tools-1.0-py3-none-any.whl", Publisher: github},
		"a.provenance": {
			Scheme: signatures.SchemePEP740, Role: signatures.RolePublisher, Subject: sum, SubjectName: "acme_tools-1.0-py3-none-any.whl", Publisher: github,
			Locator: "#/attestation_bundles/0/attestations/0",
		},
		"a.sigstore": {
			Scheme: signatures.SchemeSigstoreBundle, Role: signatures.RoleProvenance, Subject: sha256.Sum256(tarball), SubjectSHA512: sum512[:],
			Publisher: []byte(`{"kind":"npm","repository":"https://github.com/acme/tools"}`),
		},
	} {
		in.Raw = read(name)
		in.ObjectSize, in.Roots, in.Now = int64(len(in.Raw)), roots, time.Now()
		out, err := sigstore.Check(context.Background(), in)
		if err != nil || out.Result.State != signatures.StateValid {
			t.Fatalf("%s: %s (%s), %v", name, out.Result.State, out.Result.Reason, err)
		}
		if want := time.Date(2026, 12, 1, 12, 1, 0, 0, time.UTC); !out.Result.ProvenAt.Equal(want) {
			t.Fatalf("%s proven at %v, want %v", name, out.Result.ProvenAt, want)
		}
	}
	t.Run("a wrong -make is refused before anything is written", func(t *testing.T) {
		root := join(t.TempDir(), "trusted_root.json")
		for _, m := range []string{"out=x,form=attestation,file=y,repo=acme/tools", "out=x,form=bundle,file=y,repo=a,workflow=b,colour=red", "out"} {
			if run(root, "2026-12-01T12:00:00Z", []string{m}) == nil {
				t.Fatalf("%q was taken", m)
			}
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatalf("the root was written: %v", err)
		}
	})
}
