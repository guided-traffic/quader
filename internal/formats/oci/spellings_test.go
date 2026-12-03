package oci

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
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

// TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage: a delivery rule written for `busybox` or for `library/busybox`, a package
// rule or a section, admits or refuses the official image in both spellings (Q-OCI-279, H-752): a block of the short name refuses a pull
// of the canonical one, and an allow-list that names the short name delivers a pull of either.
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
			fx, _, _ := officialImage(t, c.rules)
			for _, typed := range []string{"busybox", "library/busybox"} {
				if resp := fx.get(typed + "/manifests/1.36"); resp.Code != c.status {
					t.Errorf("%s: %d %s, want %d", typed, resp.Code, resp.Body, c.status)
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
