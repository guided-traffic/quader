package rpm

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_AnRPMLookupReadsDnfYumAndZypper: what a distribution's documentation shows to copy reads as the package it installs, in
// its case; a text of no rpm name is the shape error.
func TestR_CUR_029_AnRPMLookupReadsDnfYumAndZypper(t *testing.T) {
	for in, want := range map[string]string{
		"NetworkManager":                                     "NetworkManager",
		"dnf install bash":                                   "bash",
		"sudo dnf install -y python3-libs":                   "python3-libs",
		"dnf --enablerepo=crb install ninja-build":           "ninja-build",
		"yum install --enablerepo epel htop":                 "htop",
		"zypper install curl":                                "curl",
		"zypper -n in vim":                                   "vim",
		"https://packages.fedoraproject.org/pkgs/htop/htop/": "htop",
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, in)
		if err != nil || got != (discover.Typed{Name: want}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s", in, got, err, want)
		}
	}
	for _, in := range []string{"dnf install", "-dash", "python3 libs"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a package; want the shape error", in)
		}
	}
}

// TestR_CUR_007_AnRPMLookupBeforeAnyIndexIsReadSaysSo: a repository looks no name up, so before a client read a primary through the
// remote the lookup answers from no index, and says so instead of calling the package absent from the upstream.
func TestR_CUR_007_AnRPMLookupBeforeAnyIndexIsReadSaysSo(t *testing.T) {
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: newTwin()}), nil, nil)
	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: remoteUpstream + "/"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.Remote().(formats.Catalogue).Package(context.Background(), u, "htop", discover.VersionsRequest{})
	if err != nil || p.Found || !p.Indexed || p.IndexesRead || reads() != 0 {
		t.Fatalf("Package(htop) = %+v, %v after %d reads; want not found, indexed, no index read, no read", p, err, reads())
	}
}
