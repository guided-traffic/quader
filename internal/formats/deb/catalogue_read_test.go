package deb

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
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
