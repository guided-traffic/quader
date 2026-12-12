package npm

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/npmtest"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// TestR_SIG_084_ALocalProvenanceIsHeldToItsVersionsRepository: the detector's provenance candidate of a local publish gets the statement
// of the version's stored repository, a version without one the statement of the empty URL; a registry signature is held to nothing,
// and a version the rows do not know (also one of a remote whose document was never filled) keeps no statement. Unit, milliseconds, the
// in-memory data port.
func TestR_SIG_084_ALocalProvenanceIsHeldToItsVersionsRepository(t *testing.T) {
	ctx := context.Background()
	f := New()
	st := npmtest.New()
	for i, m := range []string{`{"name":"acme-tools","version":"1.0.0","repository":"github:acme/tools"}`, `{"name":"acme-tools","version":"2.0.0"}`} {
		version := []string{"1.0.0", "2.0.0"}[i]
		if err := st.Publish(ctx, nil, rows.PublishInput{
			RepoID: 7, PackageID: 1, VersionID: int64(10 + i), Name: "acme-tools", NameFold: "acme-tools", Version: version, Manifest: []byte(m),
		}); err != nil {
			t.Fatal(err)
		}
	}
	provenance := func(version string) formats.SignatureCandidate {
		return formats.SignatureCandidate{
			SubjectPath: "acme-tools/-/acme-tools-" + version + ".tgz", Role: formats.SignatureRoleProvenance,
			SchemeHint: formats.SignatureSchemeSigstoreBundle, Source: formats.SignatureSourceSibling,
		}
	}
	cands := []formats.SignatureCandidate{
		provenance("1.0.0"), provenance("2.0.0"), provenance("3.0.0"),
		{SubjectPath: "acme-tools/-/acme-tools-1.0.0.tgz", Role: formats.SignatureRoleRegistry},
	}
	local := formats.SignatureEvent{Repo: formats.RepoRef{ID: 7, Class: formats.Local}}
	if err := f.Publishers(ctx, nil, st, local, cands); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{`{"kind":"npm","repository":"https://github.com/acme/tools"}`, `{"kind":"npm","repository":""}`, "", ""} {
		if got := string(cands[i].Publisher); got != want {
			t.Errorf("candidate %d: statement %q, want %q", i, got, want)
		}
	}

	unfilled := []formats.SignatureCandidate{provenance("1.0.0")}
	if err := f.Publishers(ctx, nil, st, formats.SignatureEvent{Repo: formats.RepoRef{ID: 7, Class: formats.Remote}}, unfilled); err != nil {
		t.Fatal(err)
	}
	if unfilled[0].Publisher != nil {
		t.Errorf("a remote's provenance of a version no filled document lists is held to %s", unfilled[0].Publisher)
	}
	unbound := []formats.SignatureCandidate{provenance("1.0.0")}
	if err := f.Publishers(ctx, nil, nil, local, unbound); err != nil || unbound[0].Publisher != nil {
		t.Errorf("without a data port: %v, statement %s", err, unbound[0].Publisher)
	}
}

// TestR_SIG_084_ARemoteProvenanceIsHeldToTheRepositoryItsStoredDocumentNames: a remote's package document read by the fill's check and
// recorded by the data port gives each version's provenance the statement of its entry's repository, normalized as a local version's
// (a string and an object alike); a member that names no URL so read the statement of the empty URL; an entry without the member, or
// with null, none, so its provenance is checked as before. A later fill whose document names another repository holds the next record
// to that one. Unit, milliseconds, a document of about 700 bytes and the in-memory data port.
func TestR_SIG_084_ARemoteProvenanceIsHeldToTheRepositoryItsStoredDocumentNames(t *testing.T) {
	ctx := context.Background()
	f := New()
	st := npmtest.New()
	entry := func(version, repository string) string {
		e := `"` + version + `":{"name":"acme-tools","version":"` + version + `","dist":{"tarball":"https://registry.example/acme-tools/-/acme-tools-` +
			version + `.tgz"}`
		if repository != "" {
			e += `,"repository":` + repository
		}
		return e + `}`
	}
	fill := func(entries ...string) {
		t.Helper()
		doc, err := remote.Check(strings.NewReader(`{"name":"acme-tools","versions":{`+strings.Join(entries, ",")+`}}`), "acme-tools")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.ApplyFill(ctx, nil, rows.RemoteFill{RepoID: 9, Name: doc.Name, Versions: doc.Versions}); err != nil {
			t.Fatal(err)
		}
	}
	statements := func(versions ...string) []string {
		t.Helper()
		cands := make([]formats.SignatureCandidate, len(versions))
		for i, v := range versions {
			cands[i] = formats.SignatureCandidate{
				SubjectPath: "acme-tools/-/acme-tools-" + v + ".tgz", Role: formats.SignatureRoleProvenance,
				SchemeHint: formats.SignatureSchemeSigstoreBundle, Source: formats.SignatureSourceDocument,
			}
		}
		if err := f.Publishers(ctx, nil, st, formats.SignatureEvent{Repo: formats.RepoRef{ID: 9, Class: formats.Remote}}, cands); err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(cands))
		for i, c := range cands {
			out[i] = string(c.Publisher)
		}
		return out
	}
	const tools, none = `{"kind":"npm","repository":"https://github.com/acme/tools"}`, `{"kind":"npm","repository":""}`
	fill(entry("1.0.0", `"git+https://github.com/acme/tools.git"`), entry("1.1.0", `{"type":"git","url":"git@github.com:acme/tools.git"}`),
		entry("1.2.0", `"file:../tools"`), entry("1.3.0", ""), entry("1.4.0", "null"))
	got := statements("1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0", "9.0.0")
	for i, want := range []string{tools, tools, none, "", "", ""} {
		if got[i] != want {
			t.Errorf("version %d: statement %q, want %q", i, got[i], want)
		}
	}

	fill(entry("1.0.0", `"acme/other"`))
	if got := statements("1.0.0")[0]; got != `{"kind":"npm","repository":"https://github.com/acme/other"}` {
		t.Errorf("after a fill that names another repository: statement %q", got)
	}
}
