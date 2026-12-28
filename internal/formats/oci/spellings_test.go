package oci

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

const dockerHub = "https://registry-1.docker.io"

// officialImage is a remote of Docker Hub without a namespace prefix whose upstream holds busybox:1.36 under its canonical name, a manifest
// and its layer, with the delivery rules given (nil delivers everything).
func officialImage(t *testing.T, delivery *formattest.DeliveryRules) (*fixture, string, string) {
	t.Helper()
	layer := []byte("layer")
	man := imageManifestBytes(sha([]byte("cfg")), sha(layer))
	m := &formattest.MemRemote{
		Docs: map[string][]byte{
			TaglistPath("library/busybox"):     []byte(`{"name":"library/busybox","tags":["1.36"]}`),
			TagPath("library/busybox", "1.36"): man,
		},
		Artifacts: map[string][]byte{ManifestPath("library/busybox", sha(man)): man, BlobPath("library/busybox", sha(layer)): layer},
	}
	fx := newFixture(t, formattest.HostOptions{Class: formats.Remote, RemoteURL: dockerHub, Remote: m, Delivery: delivery})
	return fx, sha(man), sha(layer)
}

// TestR_OCI_025_AnOfficialImageIsOnePackageWhicheverSpellingIsTyped: on a Docker Hub remote without a namespace prefix a read of
// `busybox` and one of `library/busybox` are decided on the one package `library/busybox` and its paths (Q-OCI-279): every rights decision
// of the request names it, so a Bastion's response carries one package (bastion.md R-BAS-081), and the read is served.
func TestR_OCI_025_AnOfficialImageIsOnePackageWhicheverSpellingIsTyped(t *testing.T) {
	fx, man, layer := officialImage(t, nil)
	for _, typed := range []string{"busybox", "library/busybox"} {
		for _, p := range []string{"/manifests/1.36", "/manifests/" + man, "/blobs/" + layer, "/tags/list"} {
			fx.wantStatus(fx.get(typed+p), http.StatusOK, "")
			ds := fx.h.Decisions()
			if len(ds) == 0 {
				t.Fatalf("%s%s: no decision", typed, p)
			}
			for _, d := range ds {
				if d.Package != "library/busybox" || !strings.HasPrefix(d.Path, "library/busybox/") {
					t.Errorf("%s%s: a decision of %q at %q, want the package library/busybox", typed, p, d.Package, d.Path)
				}
			}
		}
	}
}

// TestR_OCI_027_AVirtualRepositoryDecidesAnOfficialImageOnItsOnePackage (Q-OCI-279, bastion.md R-BAS-081): through a virtual repository
// with a Docker Hub member every decision on a pull names `library/busybox`, at the virtual repository as at the member, whichever
// spelling the client typed; an endpoint's exposure rule of the short name shows the image in both and no other. The kit's host with one
// member, bodies of bytes, milliseconds.
func TestR_OCI_027_AVirtualRepositoryDecidesAnOfficialImageOnItsOnePackage(t *testing.T) {
	layer := []byte("layer")
	man := imageManifestBytes(sha([]byte("cfg")), sha(layer))
	mem := &formattest.MemRemote{
		Docs: map[string][]byte{
			TaglistPath("library/busybox"):     []byte(`{"name":"library/busybox","tags":["1.36"]}`),
			TagPath("library/busybox", "1.36"): man,
		},
		Artifacts: map[string][]byte{ManifestPath("library/busybox", sha(man)): man, BlobPath("library/busybox", sha(layer)): layer},
	}
	cat := catalog.NewRegistry()
	cat.Register(formats.CatalogEntry(New()))
	name := qname.Repo{Project: "it", Key: "docker-hub"}
	hub, err := repository.Build(2, 1, name, repository.Remote, string(ID), []byte(`{"remote":{"url":"`+dockerHub+`"}}`), cat)
	if err != nil {
		t.Fatal(err)
	}
	hub.ID, hub.Lifecycle = "2", repository.Active
	fx := newFixture(t, formattest.HostOptions{
		Class: formats.Virtual, RepoKey: "docker-all", Remote: mem, Members: []repository.Repository{hub},
		Resolver: remoteMemberResolver{member: formats.RepoRef{ID: 2, Name: name, Class: formats.Remote, Format: ID}},
	})
	paths := []string{"/manifests/1.36", "/manifests/" + sha(man), "/blobs/" + sha(layer), "/tags/list"}
	for _, typed := range []string{"busybox", "library/busybox"} {
		for _, p := range paths {
			fx.wantStatus(fx.get(typed+p), http.StatusOK, "")
			ds := fx.h.Decisions()
			if len(ds) < 2 {
				t.Fatalf("%s%s: %d decisions, want the virtual repository's and the member's", typed, p, len(ds))
			}
			for _, d := range ds {
				if d.Package != "library/busybox" || !strings.HasPrefix(d.Path, "library/busybox/") {
					t.Errorf("%s%s: a decision of %q at %q, want the package library/busybox", typed, p, d.Package, d.Path)
				}
			}
		}
	}
	fx.h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{Enabled: true, Packages: authz.PatternLists{Include: []string{"busybox"}}})
	for _, typed := range []string{"busybox", "library/busybox"} {
		for _, p := range []string{"/manifests/1.36", "/tags/list"} {
			fx.wantStatus(fx.get(typed+p), http.StatusOK, "")
		}
	}
	fx.wantStatus(fx.get("alpine/manifests/1.36"), http.StatusNotFound, "")
}

// TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage: a delivery rule written for `busybox` or for `library/busybox`, a package
// rule or a section, admits or refuses the official image in both spellings (Q-OCI-279), its manifest, tags list and layer alike:
// a block of the short name refuses a pull of the canonical one, and an allow-list that names the short name delivers a pull of either.
func TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage(t *testing.T) {
	for _, c := range []struct {
		name   string
		rules  *formattest.DeliveryRules
		status int
	}{
		{"a block of the short name", &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "busybox", Effect: rc.Block}}}, http.StatusForbidden},
		{"a block of the canonical name", &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "library/busybox", Effect: rc.Block}}}, http.StatusForbidden},
		{"a blocking section of the short name", &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "busy*", Effect: rc.Block}}}, http.StatusForbidden},
		{"an allow-list of the short name", &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "busybox", Effect: rc.Allow}}}, http.StatusOK},
		{"an allowing section of the short name", &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "busy*", Effect: rc.Allow}}}, http.StatusOK},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx, _, layer := officialImage(t, c.rules)
			for _, typed := range []string{"busybox", "library/busybox"} {
				for _, p := range []string{"/manifests/1.36", "/tags/list", "/blobs/" + layer} {
					if resp := fx.get(typed + p); resp.Code != c.status {
						t.Errorf("%s%s: %d %s, want %d", typed, p, resp.Code, resp.Body, c.status)
					}
				}
			}
		})
	}
}

// Mechanism of R-OCI-025: the two spellings of a name and the canonical one, on Docker Hub without a namespace prefix only.
func TestNameSpellingsNameTheCanonicalSpellingFirst(t *testing.T) {
	f := New()
	for _, c := range []struct{ url, name, canonical, other string }{
		{dockerHub, "busybox", "library/busybox", "busybox"},
		{dockerHub, "library/busybox", "library/busybox", "busybox"},
		{dockerHub, "bitnami/redis", "bitnami/redis", ""},
		{dockerHub, "library/team/app", "library/team/app", ""},
		{dockerHub + "/bitnami", "redis", "redis", ""},
		{"https://ghcr.io", "busybox", "busybox", ""},
	} {
		canonical, other := f.NameSpellings(c.url, c.name)
		if canonical != c.canonical || other != c.other {
			t.Errorf("NameSpellings(%q, %q) = %q, %q; want %q, %q", c.url, c.name, canonical, other, c.canonical, c.other)
		}
	}
}

// TestR_OCI_025_TheRulesOfTheOtherSpellingGiveWhatNameSpellingsGives: the rules a listing's statement applies (NameSpellingRewrite,
// api-and-ui.md Q-API-489) give every name the other spelling NameSpellings gives it, on Docker Hub without and with a namespace prefix,
// on another upstream and on none.
func TestR_OCI_025_TheRulesOfTheOtherSpellingGiveWhatNameSpellingsGives(t *testing.T) {
	f := &Format{}
	for _, up := range []string{dockerHub, dockerHub + "/bitnami", "https://ghcr.io", ""} {
		rules := rowfilter.Repo{Spelling: f.NameSpellingRewrite(up)}
		if rules.Spelling == nil {
			t.Fatalf("%q: no rules", up)
		}
		for _, name := range []string{"busybox", "library/busybox", "library/a/b", "acme/tool", "library", "a.b-c_d"} {
			canonical, other := f.NameSpellings(up, name)
			want := other
			if other != "" && name != canonical {
				want = canonical
			}
			got, _ := rules.OtherSpelling(name)
			if got != want {
				t.Errorf("%q on %q: the rules give %q, NameSpellings %q", name, up, got, want)
			}
		}
	}
}
