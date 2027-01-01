package deb

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_ADebianLookupReadsAptAndThePackagesPage: what packages.debian.org, packages.ubuntu.com and a README show to copy reads as
// the package and the version name=version pins; a text of no package's name is the shape error.
func TestR_CUR_029_ADebianLookupReadsAptAndThePackagesPage(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"Curl", "curl", ""},
		{"curl=8.5.0-2ubuntu10.6", "curl", "8.5.0-2ubuntu10.6"},
		{"curl/bookworm-backports", "curl", ""},
		{"libssl3:amd64", "libssl3", ""},
		{"sudo apt-get install -y --no-install-recommends curl ca-certificates", "curl", ""},
		{"apt install -t bookworm-backports curl", "curl", ""},
		{"apt-cache policy openssl", "openssl", ""},
		{"https://packages.debian.org/bookworm/curl", "curl", ""},
		{"https://packages.debian.org/bookworm/amd64/curl/download", "curl", ""},
		{"https://packages.ubuntu.com/noble/openssl", "openssl", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"apt install", "./local.deb", "lib ssl"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a package; want the shape error", in)
		}
	}
}

// TestR_CUR_007_ADebianLookupOfANameNoIndexListsSaysItAnswersFromTheIndexes: the archive looks no name up; a name the parsed indexes do
// not list is answered as not listed by the indexes read, with whether there are any, not as one the upstream does not have.
func TestR_CUR_007_ADebianLookupOfANameNoIndexListsSaysItAnswersFromTheIndexes(t *testing.T) {
	twin, err := newCatalogueTwin()
	if err != nil {
		t.Fatal(err)
	}
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: twin, Resolver: noShadow{}}), nil, nil)
	u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: "https://download.docker.com/linux/debian/"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := (remoteAdapter{f: f}).Package(context.Background(), u, "absent-package", discover.VersionsRequest{})
	if err != nil || p.Found || !p.Indexed || !p.IndexesRead {
		t.Fatalf("Package(absent-package) = %+v, %v; want not found, indexed, indexes read", p, err)
	}
}

// unreadTwin is the catalogue's twin of an archive no index of which is read.
type unreadTwin struct{ *catalogueTwin }

func (unreadTwin) CatalogueSuites(context.Context, int64) ([]rows.CatalogueSuite, error) {
	return nil, nil
}

func (unreadTwin) CatalogueRows(context.Context, int64, string) ([]rows.Entry, error) {
	return nil, nil
}

// TestR_CUR_007_ADebianLookupBeforeAnyIndexIsReadNamesTheSuiteAFirstReadTakes: a lookup on an archive no index of which is read names
// the suite a first read of the index takes (Q-CUR-297, Q-CUR-298): the first of deb.mirror.suites, else the preset's (Debian's stable,
// its security archive's stable-security, Ubuntu's LTS release on the archive, its security archive and the ports), and none for an
// archive of no preset, whose suites the protocol does not list; each suite named is a level the read takes. Unit, milliseconds, no
// document, no request.
func TestR_CUR_007_ADebianLookupBeforeAnyIndexIsReadNamesTheSuiteAFirstReadTakes(t *testing.T) {
	twin, err := newCatalogueTwin()
	if err != nil {
		t.Fatal(err)
	}
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: unreadTwin{twin}, Resolver: noShadow{}}), nil, nil)
	for _, c := range []struct {
		base, settings string
		want           []string
	}{
		{"https://deb.debian.org/debian/", "", []string{"stable"}},
		{"https://deb.debian.org/debian-security/", "", []string{"stable-security"}},
		{"https://archive.ubuntu.com/ubuntu/", "", []string{"noble"}},
		{"https://security.ubuntu.com/ubuntu/", "", []string{"noble-security"}},
		{"https://ports.ubuntu.com/ubuntu-ports/", "", []string{"noble"}},
		{"https://archive.debian.org/debian/", "", []string{"buster"}},
		{"https://old-releases.ubuntu.com/ubuntu/", "", []string{"eoan"}},
		{"https://deb.debian.org/debian/", `{"mirror":{"suites":["bookworm","trixie"]}}`, []string{"bookworm"}},
		{"https://download.docker.com/linux/debian/", `{"mirror":{"suites":["trixie"]}}`, []string{"trixie"}},
		{"https://download.docker.com/linux/debian/", "", nil},
	} {
		var settings json.RawMessage
		if c.settings != "" {
			settings = json.RawMessage(c.settings)
		}
		u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: c.base, Settings: settings})
		if err != nil {
			t.Fatal(err)
		}
		p, err := (remoteAdapter{f: f}).Package(context.Background(), u, "curl", discover.VersionsRequest{})
		if err != nil || p.Found || !p.Indexed || p.IndexesRead || !slices.EqualFunc(p.UnreadIndexes, suites(c.want), slices.Equal) || reads() != 0 {
			t.Errorf("Package(curl) of %s %s = %+v, %v after %d reads; want the first index %v and no read", c.base, c.settings, p, err,
				reads(), c.want)
		}
		if c.want != nil {
			if s, ok := (remoteAdapter{}).IndexLevel(c.want); !ok || s != c.want[0] {
				t.Errorf("IndexLevel(%v) = %q, %v; want the suite", c.want, s, ok)
			}
		}
	}
}

// suites is a suite as the levels a miss names: one, or none for nil.
func suites(suite []string) [][]string {
	if suite == nil {
		return nil
	}
	return [][]string{suite}
}
