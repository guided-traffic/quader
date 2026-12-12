package npm

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/npmtest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// TestR_SIG_084_TheRepositoryIsNormalizedAsNpmWritesIt: the spellings package.json allows for a GitHub repository all name
// https://github.com/acme/tools, the Source Repository URI its provenance's certificate carries; GitLab's and an scp-like address keep their
// host; a member that names no repository so read gives "", which no certificate names. Unit, milliseconds, strings.
func TestR_SIG_084_TheRepositoryIsNormalizedAsNpmWritesIt(t *testing.T) {
	const want = "https://github.com/acme/tools"
	for _, raw := range []string{
		`"git+https://github.com/acme/tools.git"`,
		`"git://github.com/acme/tools.git"`,
		`"github:acme/tools"`,
		`"acme/tools"`,
		`{"type":"git","url":"git+https://github.com/acme/tools.git"}`,
		`"https://github.com/acme/tools.git"`,
		`"git+ssh://git@github.com/acme/tools.git"`,
		`"git@github.com:acme/tools.git"`,
		`"https://GitHub.com/acme/tools/"`,
		`"https://github.com/acme/tools#main"`,
		` "  https://github.com/acme/tools  " `,
	} {
		if got := repositoryURL([]byte(raw)); got != want {
			t.Errorf("repositoryURL(%s) = %q, want %q", raw, got, want)
		}
	}
	for raw, want := range map[string]string{
		`"gitlab:acme/group/tools"`:                 "https://gitlab.com/acme/group/tools",
		`"git+https://gitlab.example:8443/a/b.git"`: "https://gitlab.example:8443/a/b",
		`"git@gitlab.com:acme/tools.git"`:           "https://gitlab.com/acme/tools",
		`"https://github.com/Acme/Tools"`:           "https://github.com/Acme/Tools",
	} {
		if got := repositoryURL([]byte(raw)); got != want {
			t.Errorf("repositoryURL(%s) = %q, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{
		``, `null`, `42`, `{}`, `{"url":7}`, `["acme/tools"]`, `""`,
		`"file:../tools"`, `"bitbucket:acme/tools"`, `"gist:11081aaa281"`, `"ftp://github.com/acme/tools"`,
		`"https://user:secret@github.com/acme/tools"`, `"https://github.com/"`, `"https://github.com/acme/tools?x=1"`,
		`"ssh://root@github.com/acme/tools"`, `"tools"`,
	} {
		if got := repositoryURL([]byte(raw)); got != "" {
			t.Errorf("repositoryURL(%s) = %q, want none", raw, got)
		}
	}
}

// TestR_SIG_084_ALocalProvenanceIsHeldToItsVersionsRepository: the detector's provenance candidate of a local publish gets the statement
// of the version's stored repository, a version without one the statement of the empty URL; a remote's attestations and a registry
// signature are held to nothing, and a version the rows do not know keeps no statement. Unit, milliseconds, the in-memory data port.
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

	remote := []formats.SignatureCandidate{provenance("1.0.0")}
	if err := f.Publishers(ctx, nil, st, formats.SignatureEvent{Repo: formats.RepoRef{ID: 7, Class: formats.Remote}}, remote); err != nil {
		t.Fatal(err)
	}
	if remote[0].Publisher != nil {
		t.Errorf("a remote's provenance is held to %s", remote[0].Publisher)
	}
	unbound := []formats.SignatureCandidate{provenance("1.0.0")}
	if err := f.Publishers(ctx, nil, nil, local, unbound); err != nil || unbound[0].Publisher != nil {
		t.Errorf("without a data port: %v, statement %s", err, unbound[0].Publisher)
	}
}
