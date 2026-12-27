package rpm

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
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
		if err != nil || p.Found || !p.Indexed || p.IndexesRead || len(p.UnreadIndexes) == 0 || !slices.Equal(p.UnreadIndexes[0], want) || reads() != 0 {
			t.Errorf("Package(htop) of %s = %+v, %v after %d reads; want not found, indexed, no index read, %v the first unread, no read",
				base, p, err, reads(), want)
		}
	}
}

// TestR_CUR_007_AReadOfAnRPMIndexNamesOneRoot: the level of a read of the index is a root of the tree, its directories as the level's
// parts or as one part with slashes, as the tab lists a root (Q-UI-2394), or "." alone for the top; the subject is the root's path and
// reads back to it; a level outside the grammar of a root's path (a repodata/ folder, a dot directory, an empty part, nothing) is no level
// (Q-CUR-297). Unit, microseconds, no data.
func TestR_CUR_007_AReadOfAnRPMIndexNamesOneRoot(t *testing.T) {
	for _, c := range []struct {
		path    []string
		subject string
		root    string
	}{
		{[]string{"."}, ".", ""},
		{[]string{"10", "BaseOS", "x86_64", "os"}, "10/BaseOS/x86_64/os", "10/BaseOS/x86_64/os"},
		{[]string{"10/AppStream/x86_64/os"}, "10/AppStream/x86_64/os", "10/AppStream/x86_64/os"},
		{[]string{"tumbleweed", "repo", "oss"}, "tumbleweed/repo/oss", "tumbleweed/repo/oss"},
	} {
		s, ok := (remoteAdapter{}).IndexLevel(c.path)
		if root, back := rootOfSubject(s); !ok || s != c.subject || !back || root != c.root {
			t.Errorf("IndexLevel(%q) = %q, %v and the root %q, %v; want %q of the root %q", c.path, s, ok, root, back, c.subject, c.root)
		}
	}
	for _, path := range [][]string{nil, {"9", "repodata"}, {"..", "os"}, {".hidden"}, {"9//BaseOS"}, {"", "os"}, {".", "os"}} {
		if s, ok := (remoteAdapter{}).IndexLevel(path); ok {
			t.Errorf("IndexLevel(%q) = %q; want no level", path, s)
		}
	}
}

// rockyRoots are the roots a remote of the preset rocky names, in the order a lookup reads them (Q-CUR-301).
var rockyRoots = []string{"10/BaseOS/x86_64/os", "10/AppStream/x86_64/os", "10/CRB/x86_64/os", "10/extras/x86_64/os"}

// parsedRoot gives the twin a root of repository 1 whose primary is parsed, with a row of each name.
func parsedRoot(tw *twin, root string, names ...string) {
	digest := [32]byte{byte(len(root)), 1}
	tw.mu.Lock()
	defer tw.mu.Unlock()
	if tw.remote.roots == nil {
		tw.remote.roots = map[string]rows.RemoteRoot{}
	}
	tw.remote.roots[rootKey(1, root)] = rows.RemoteRoot{Root: root, RepoMDSHA256: digest, ParsedSHA256: digest}
	for _, n := range names {
		tw.remote.pkgs = append(tw.remote.pkgs, rows.RemotePackage{
			Root: root, Path: root + "/Packages/" + n + "-1.0-1.el10.x86_64.rpm", Name: n, EVR: "1.0-1.el10", Arch: "x86_64", Size: 1024,
		})
	}
}

// TestR_CUR_007_AnRPMMissNamesTheNextRootNotRead: a lookup that finds nothing names the next root the remote names whose primary is not
// parsed, in the preset's order, so that the screen reads it and asks again (Q-CUR-301): on Rocky, after BaseOS, AppStream, which lists
// nginx; a root a client read that the preset does not name counts as read and is never named; once every named root is read, the
// miss names none and says the indexes read do not list the name. Unit, milliseconds, a twin of a few rows, no request.
func TestR_CUR_007_AnRPMMissNamesTheNextRootNotRead(t *testing.T) {
	tw := newTwin()
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
	cat := f.Remote().(formats.Catalogue)
	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: "https://dl.rockylinux.org/pub/rocky/"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	lookup := func(name string) discover.PackageInfo {
		t.Helper()
		p, err := cat.Package(ctx, u, name, discover.VersionsRequest{})
		if err != nil {
			t.Fatalf("Package(%s): %v", name, err)
		}
		return p
	}
	parsedRoot(tw, rockyRoots[0], "bash")
	parsedRoot(tw, "9/BaseOS/x86_64/os", "bash")
	if p := lookup("nginx"); p.Found || !p.IndexesRead || !slices.Equal(unreadRoots(p), rockyRoots[1:]) {
		t.Errorf("Package(nginx) after BaseOS = %+v; want not found, an index read and every root after BaseOS unread, in order", p)
	}
	parsedRoot(tw, rockyRoots[1], "nginx")
	if p := lookup("nginx"); !p.Found {
		t.Errorf("Package(nginx) after AppStream = %+v; want found", p)
	}
	if p := lookup("htop"); p.Found || !slices.Equal(unreadRoots(p), rockyRoots[2:]) {
		t.Errorf("Package(htop) after AppStream = %+v; want CRB and extras unread", p)
	}
	parsedRoot(tw, rockyRoots[2])
	parsedRoot(tw, rockyRoots[3])
	if p := lookup("htop"); p.Found || !p.IndexesRead || p.UnreadIndexes != nil {
		t.Errorf("Package(htop) after every root = %+v; want not found, indexes read and none unread", p)
	}
	if reads() != 0 {
		t.Errorf("the lookups read the upstream %d times; want none", reads())
	}
}

// TestR_CUR_007_AnRPMRemoteListsItsRootsAndWhichAreRead: the top of the catalogue lists the roots the preset names, in its order, then a
// root a client read, by name, each named root whose primary is not parsed as unread, so that the tab offers Read the index beside it
// (Q-UI-2394); a root, opened by the name the top lists, lists the names of its rows, and a search within it finds only those. Unit,
// milliseconds, a twin of a few rows, no request.
func TestR_CUR_007_AnRPMRemoteListsItsRootsAndWhichAreRead(t *testing.T) {
	tw := newTwin()
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
	cat := f.Remote().(formats.Catalogue)
	u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: "https://dl.rockylinux.org/pub/rocky/"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	parsedRoot(tw, rockyRoots[0], "bash", "curl")
	parsedRoot(tw, rockyRoots[1], "nginx", "nginx-core")
	parsedRoot(tw, "9/BaseOS/x86_64/os", "bash")
	top, err := cat.Children(ctx, u, discover.LevelRequest{})
	if want := append(slices.Clone(rockyRoots), "9/BaseOS/x86_64/os"); err != nil || !slices.Equal(top.Levels, want) || !top.Done ||
		!slices.Equal(top.Unread, rockyRoots[2:]) {
		t.Errorf("Children(top) = %+v, %v; want the levels %v with CRB and extras unread", top, err, want)
	}
	p, err := cat.Children(ctx, u, discover.LevelRequest{Level: discover.LevelRef{Path: []string{rockyRoots[1]}}})
	if err != nil || len(p.Packages) != 2 || p.Packages[0].Name != "nginx" || p.Packages[1].Name != "nginx-core" || p.Packages[0].Latest != "1.0-1.el10" {
		t.Errorf("Children(AppStream) = %+v, %v; want nginx and nginx-core", p, err)
	}
	s, err := cat.Search(ctx, u, discover.SearchQuery{Text: "n", Level: discover.LevelRef{Path: []string{rockyRoots[0]}}})
	if err != nil || len(s.Hits) != 0 {
		t.Errorf("Search(n) in BaseOS = %+v, %v; want nothing: nginx is AppStream's", s, err)
	}
	if _, err := cat.Children(ctx, u, discover.LevelRequest{Level: discover.LevelRef{Path: []string{"10", "repodata"}}}); err == nil {
		t.Error("Children of a level that is no root answers; want the validation error")
	}
}

// unreadRoots are the levels a miss names, as the levels API spells them.
func unreadRoots(p discover.PackageInfo) []string {
	out := make([]string, len(p.UnreadIndexes))
	for i, l := range p.UnreadIndexes {
		out[i] = strings.Join(l, "/")
	}
	return out
}
