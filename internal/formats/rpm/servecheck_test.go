package rpm

import (
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
)

// TestR_RPM_012_AWithheldRootServesNoMetadata: while a restore's replay withholds a root (Q-ARCH-1534), every file of its published
// generation answers 503 on an endpoint without and with exposure rules, its key and its package files are served, and the root beside it
// serves everything. A removal names the files that left. In-memory host, packages of a few kilobytes.
func TestR_RPM_012_AWithheldRootServesNoMetadata(t *testing.T) {
	const name = "quader-hello-1.0-1.noarch.rpm"
	seed := func(t *testing.T) *formattest.Host {
		t.Helper()
		h := newHost(t, 1)
		for _, root := range []string{"held", "free"} {
			if err := uploaded(root+"/"+name, pkg("quader-hello", "1.0", "1", "noarch"))(h); err != nil {
				t.Fatal(err)
			}
		}
		if err := publish(time.Unix(1_700_000_000, 0))(h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	expect := func(t *testing.T, h *formattest.Host, cut bool) {
		t.Helper()
		primary := func(root string) string {
			gens := twinOf(h).exposed.gens[rootKey(h.Ref().ID, root)]
			for p := range gens[0] {
				return root + "/" + p
			}
			return ""
		}
		held := []string{"held/repodata/" + RepoMD, "held/repodata/" + RepoMDSig, primary("held")}
		served := []string{"held/" + name, "held/repodata/" + RepoMDKey, "free/repodata/" + RepoMD, "free/repodata/" + RepoMDSig}
		if !cut { // a cut's files have other names than the published ones
			served = append(served, primary("free"))
		}
		twinOf(h).held = map[string]bool{"held": true}
		for _, p := range held {
			if r := mustServe(t, h, "GET", p, nil, 503, "unavailable"); r.Header().Get("Retry-After") != "5" {
				t.Errorf("%s names Retry-After %q", p, r.Header().Get("Retry-After"))
			}
		}
		for _, p := range served {
			mustServe(t, h, "GET", p, nil, 200, "")
		}
	}
	t.Run("an endpoint without rules", func(t *testing.T) { expect(t, seed(t), false) })
	t.Run("an endpoint with rules", func(t *testing.T) {
		h := seed(t)
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}, rangeRules("quader-hello", "<2.0")...)
		expect(t, h, true)
	})
	t.Run("a removal", func(t *testing.T) {
		h := seed(t)
		if err := h.Remove(t.Context(), nil, "trash", "held/"+name); err != nil {
			t.Fatal(err)
		}
		if got := twinOf(h).left; !slices.Equal(got, []string{"held/" + name}) {
			t.Errorf("the removal named %q as left, want the file", got)
		}
	})
}

// TestR_RPM_012_TheMetadataOfARootAreItsUnit: every file a build publishes below a root's repodata/ has the root as its unit, in a local
// and a virtual repository; the key, a package file and a remote's metadata have none.
func TestR_RPM_012_TheMetadataOfARootAreItsUnit(t *testing.T) {
	for _, c := range []struct {
		class formats.Class
		path  string
		unit  string
		has   bool
	}{
		{formats.Local, "el10/x86_64/repodata/" + RepoMD, "el10/x86_64", true},
		{formats.Virtual, "el10/repodata/" + RepoMDSig, "el10", true},
		{formats.Local, "repodata/" + RepoMD, "", true},
		{formats.Local, "el10/repodata/" + RepoMDKey, "", false},
		{formats.Local, "el10/quader-hello-1.0-1.noarch.rpm", "", false},
		{formats.Remote, "el10/repodata/" + RepoMD, "", false},
	} {
		want := formats.ServeKey{}
		if c.has {
			want = indexhold.Key(c.unit)
		}
		if got := New().ServeFactsKey(formats.RepoRef{ID: 1, Class: c.class}, formats.Path{Path: c.path}); got != want {
			t.Errorf("%s %s: key %+v, want %+v", c.class, c.path, got, want)
		}
	}
}

// TestR_RPM_016_AFileOfAVersionWithAnEpochIsSpelledWithoutIt: a remote's package file asks the lookup for its row, and the files of a version
// are found by its spelling in their names (R-CUR-016). Unit, microseconds.
func TestR_RPM_016_AFileOfAVersionWithAnEpochIsSpelledWithoutIt(t *testing.T) {
	kind := New().ServeFactsKey(formats.RepoRef{ID: 1, Class: formats.Remote}, formats.Path{Path: "el10/quader-hello-1.0-1.noarch.rpm"}).Kind
	if kind != formats.ServeRPMRemote {
		t.Fatalf("a remote's package file has the kind %q, want %q", kind, formats.ServeRPMRemote)
	}
	for version, want := range map[string]string{"2:1.0-1": "1.0-1", "1.0-1": "1.0-1"} {
		if got := kind.NameVersion(version); got != want {
			t.Errorf("%s is spelled %q, want %q", version, got, want)
		}
	}
}
