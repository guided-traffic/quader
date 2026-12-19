package rpm

import (
	"context"
	"slices"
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
// remote the lookup answers from no index, and says so instead of calling the package absent from the upstream; it names the root a
// first read of the index takes (Q-CUR-297, Q-CUR-298): the root whose repomd.xml the preset's probe reads, and the top of the tree
// for a URL of no preset, which the connection test holds to be a root. Unit, milliseconds, no document, no request.
func TestR_CUR_007_AnRPMLookupBeforeAnyIndexIsReadSaysSo(t *testing.T) {
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: newTwin()}), nil, nil)
	for base, want := range map[string][]string{
		remoteUpstream + "/":                       {"."},
		"https://dl.rockylinux.org/pub/rocky/":     {"10", "BaseOS", "x86_64", "os"},
		"https://dl.fedoraproject.org/pub/epel/":   {"10", "Everything", "x86_64"},
		"https://downloadcontentcdn.opensuse.org/": {"tumbleweed", "repo", "oss"},
	} {
		u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: base})
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.Remote().(formats.Catalogue).Package(context.Background(), u, "htop", discover.VersionsRequest{})
		if err != nil || p.Found || !p.Indexed || p.IndexesRead || !slices.Equal(p.FirstIndex, want) || reads() != 0 {
			t.Errorf("Package(htop) of %s = %+v, %v after %d reads; want not found, indexed, no index read, the first index %v, no read",
				base, p, err, reads(), want)
		}
	}
}

// TestR_CUR_007_AReadOfAnRPMIndexNamesOneRoot: the level of a read of the index is a root of the tree, its directories as the level's
// parts, or "." alone for the top; the subject is the root's path and reads back to it; a level outside the grammar of a root's path
// (a repodata/ folder, a dot directory, a part with a slash, nothing) is no level (Q-CUR-297). Unit, microseconds, no data.
func TestR_CUR_007_AReadOfAnRPMIndexNamesOneRoot(t *testing.T) {
	for _, c := range []struct {
		path    []string
		subject string
		root    string
	}{
		{[]string{"."}, ".", ""},
		{[]string{"10", "BaseOS", "x86_64", "os"}, "10/BaseOS/x86_64/os", "10/BaseOS/x86_64/os"},
		{[]string{"tumbleweed", "repo", "oss"}, "tumbleweed/repo/oss", "tumbleweed/repo/oss"},
	} {
		s, ok := (remoteAdapter{}).IndexLevel(c.path)
		if root, back := rootOfSubject(s); !ok || s != c.subject || !back || root != c.root {
			t.Errorf("IndexLevel(%q) = %q, %v and the root %q, %v; want %q of the root %q", c.path, s, ok, root, back, c.subject, c.root)
		}
	}
	for _, path := range [][]string{nil, {"9", "repodata"}, {"..", "os"}, {".hidden"}, {"9/BaseOS"}, {"", "os"}, {".", "os"}} {
		if s, ok := (remoteAdapter{}).IndexLevel(path); ok {
			t.Errorf("IndexLevel(%q) = %q; want no level", path, s)
		}
	}
}
