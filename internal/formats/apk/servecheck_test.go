package apk

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_APK_009_AWithheldDirectoryServesNoIndex: while a restore's replay withholds a directory (Q-ARCH-1534), its two indexes answer 503
// on an endpoint without and with exposure rules and through a virtual repository above, and its package files are served by all three;
// the directory beside it serves everything. A removal names the directories a file left. In-memory host, packages of about 575 bytes.
func TestR_APK_009_AWithheldDirectoryServesNoIndex(t *testing.T) {
	const heldDir, freeDir = "v9.0/main/x86_64", "v9.0/extra/x86_64"
	expect := func(t *testing.T, h *formattest.Host) {
		t.Helper()
		twinOf(h).held = map[string]bool{heldDir: true}
		for p, code := range map[string]int{
			heldDir + "/" + IndexV2: 503, heldDir + "/" + IndexV3: 503, heldDir + "/" + FileName("libfoo", "1.0-r0"): 200,
			freeDir + "/" + IndexV2: 200, freeDir + "/" + IndexV3: 200,
		} {
			r := must(get(h, p))
			if r.Code != code || (code == 503) != (r.Header().Get("Retry-After") == "5") {
				t.Errorf("%s answers %d with Retry-After %q, want %d: %s", p, r.Code, r.Header().Get("Retry-After"), code, r.Body.String())
			}
		}
	}
	seed := func(t *testing.T, h *formattest.Host) {
		t.Helper()
		for _, dir := range []string{heldDir, freeDir} {
			for _, step := range []func(*formattest.Host) error{uploaded(dir, "libfoo", "1.0-r0", "x86_64"), indexed(dir)} {
				if err := step(h); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	t.Run("local", func(t *testing.T) {
		h := newHost(t)
		seed(t, h)
		expect(t, h)
	})
	t.Run("an endpoint with rules", func(t *testing.T) {
		h := newHost(t)
		seed(t, h)
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{
			Name: "libfoo", Enabled: true, Packages: authz.PatternLists{Include: []string{"libfoo"}},
		})
		expect(t, h)
	})
	t.Run("a virtual repository above", func(t *testing.T) {
		o := hostOptions()
		o.Class, o.RepoKey = formats.Virtual, "apk-all"
		o.Members = []repository.Repository{{
			ID: "7", Name: localMember.Name, Class: localMember.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		}}
		o.Resolver = memberPlan{members: []formats.PlannedMember{{Member: localMember, Tier: formats.TierLocal}}}
		h := formattest.NewHost(New(), o)
		foo := newRemotePkg("libfoo", "1.0-r0", "x86_64")
		for _, dir := range []string{heldDir, freeDir} {
			h.PutItem(dir+"/"+IndexV2, "", indexV2("x86_64", upstreamKey(), foo))
			h.PutItem(dir+"/"+IndexV3, "", indexV3(upstreamKey(), foo))
			h.PutItem(dir+"/"+FileName("libfoo", "1.0-r0"), "", []byte("package"))
		}
		expect(t, h)
	})
	t.Run("a removal", func(t *testing.T) {
		h := newHost(t)
		seed(t, h)
		p := heldDir + "/" + FileName("libfoo", "1.0-r0")
		if err := h.Remove(t.Context(), nil, "trash", p); err != nil {
			t.Fatal(err)
		}
		if got := twinOf(h).left; !slices.Equal(got, []string{heldDir}) {
			t.Errorf("the removal named %q as left, want the file's directory", got)
		}
	})
}

// TestR_APK_009_TheIndexesOfALocalDirectoryAreItsUnit: only the pair a build publishes of a local repository has a unit.
func TestR_APK_009_TheIndexesOfALocalDirectoryAreItsUnit(t *testing.T) {
	const dir = "v9.0/main/x86_64"
	for _, c := range []struct {
		class formats.Class
		path  string
		unit  string
	}{
		{formats.Local, dir + "/" + IndexV2, dir},
		{formats.Local, dir + "/" + IndexV3, dir},
		{formats.Local, "x86_64/" + IndexV3, "x86_64"},
		{formats.Local, dir + "/" + FileName("libfoo", "1.0-r0"), ""},
		{formats.Remote, dir + "/" + IndexV2, ""},
		{formats.Virtual, dir + "/" + IndexV2, ""},
	} {
		want := formats.ServeKey{}
		if c.unit != "" {
			want = indexhold.Key(c.unit)
		}
		if got := New().ServeFactsKey(nil, formats.RepoRef{ID: 1, Class: c.class}, formats.Path{Path: c.path}); got != want {
			t.Errorf("%s %s: key %+v, want %+v", c.class, c.path, got, want)
		}
	}
}
