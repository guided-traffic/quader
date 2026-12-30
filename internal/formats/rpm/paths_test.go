package rpm

import (
	"bytes"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
)

// TestR_RPM_002_PathsAndRoots holds the layout of R-RPM-002 and Q-RPM-41: what a path is, the segments taken and refused, and the root
// of a package at a depth, deeper directories included. Microseconds.
func TestR_RPM_002_PathsAndRoots(t *testing.T) {
	const tag = "0123456789abcdef"
	kinds := map[string]pathKind{
		"hello-1.0-1.noarch.rpm":                                   kindPackage,
		"el10/x86_64/sub/hello-1.0-1.el10.x86_64.rpm":              kindPackage,
		"f43/foo-2^20240101git1-1.fc43.x86_64.rpm":                 kindPackage,
		"repodata/repomd.xml":                                      kindRepodata,
		"el10/x86_64/repodata/repomd.xml.key":                      kindRepodata,
		"signing-key.asc":                                          kindKey,
		"members/" + tag + "/el10/hello-1.0-1.noarch.rpm":          kindMember,
		"el10/x86_64/members/" + tag + "/a/hello-1.0-1.noarch.rpm": kindMember,
		// A members/ folder without a tag below it is a folder like every other.
		"members/x.rpm": kindPackage,
		"el10/members/tools/hello-1.0-1.noarch.rpm":    kindPackage,
		"el10/members/tools/repodata/repomd.xml":       kindRepodata,
		"el10/members/.treeinfo":                       kindOther,
		"el10/members/-bad/hello-1.0-1.noarch.rpm":     0,
		"el10/members/" + tag + "/.treeinfo":           0,
		"el10/repodata/members/" + tag + "/x.rpm":      0,
		"el10/repodata/members/x/hello-1-1.noarch.rpm": 0,
		"10/BaseOS/x86_64/os/.treeinfo":                kindOther,
		"10/.hidden/x":                                 0,
		"el10/repodata/.x":                             0,
		"RPM-GPG-KEY-Rocky-10":                         kindOther,
		"el10/repodata/sub/x.xml":                      0,
		"el10/x86_64/":                                 0,
		"el 10/x.rpm":                                  0,
		"el10/../x.rpm":                                0,
		"_build/x.rpm":                                 kindPackage,
		".rpm":                                         0,
		"a/.rpm":                                       0,
	}
	for p, want := range kinds {
		rp, ok := parsePath(p)
		if got := rp.kind; (want == 0) == ok || ok && got != want {
			t.Errorf("parsePath(%q) = %v %v; want %v", p, got, ok, want)
		}
	}
	// A member path names the member's own path: its root and its href below the root (Q-RPM-66).
	if rp, _ := parsePath("el10/x86_64/members/" + tag + "/a/hello-1.0-1.noarch.rpm"); rp.member != tag || rp.root != "el10/x86_64" ||
		rp.rest != "el10/x86_64/a/hello-1.0-1.noarch.rpm" {
		t.Errorf("a member path reads %+v", rp)
	}
	if rp, _ := parsePath("members/a/members/" + tag + "/b/hello-1.0-1.noarch.rpm"); rp.member != tag || rp.root != "members/a" ||
		rp.rest != "members/a/b/hello-1.0-1.noarch.rpm" {
		t.Errorf("a member path of a root below a members/ folder reads %+v", rp)
	}
	if rp, _ := parsePath("members/" + tag + "/hello-1.0-1.noarch.rpm"); rp.root != "" || rp.rest != "hello-1.0-1.noarch.rpm" {
		t.Errorf("a member path of the top reads %+v", rp)
	}
	rp, _ := parsePath("el10/x86_64/sub/dir/world-1-1.noarch.rpm")
	for depth, want := range []struct{ root, href string }{
		{"", "el10/x86_64/sub/dir/world-1-1.noarch.rpm"},
		{"el10", "x86_64/sub/dir/world-1-1.noarch.rpm"},
		{"el10/x86_64", "sub/dir/world-1-1.noarch.rpm"},
		{"el10/x86_64/sub", "dir/world-1-1.noarch.rpm"},
		{"el10/x86_64/sub/dir", "world-1-1.noarch.rpm"},
	} {
		root, href, ok := rootOf(rp, depth)
		if !ok || root != want.root || href != want.href {
			t.Errorf("rootOf(depth %d) = %q %q %v; want %+v", depth, root, href, ok, want)
		}
	}
	if _, _, ok := rootOf(rp, 5); ok {
		t.Error("a package above the depth has a root")
	}
}

// TestR_RPM_009_TheFileNameNamesThePackage: the file name rpm gives a package splits back into its name, version, release and arch
// (Q-RPM-42), a name with hyphens and a source package included; a name of another form names no package. Microseconds.
func TestR_RPM_009_TheFileNameNamesThePackage(t *testing.T) {
	for _, c := range [][4]string{
		{"hello", "1.0", "1.el10", "x86_64"},
		{"python3.12-libs", "3.12.5", "2.el10", "aarch64"},
		{"foo-bar", "2^git1", "0.1~rc1", "noarch"},
		{"hello", "1.0", "1.el10", "src"},
	} {
		n, v, r, a, ok := fileForm(fileName(c[0], c[1], c[2], c[3]))
		if !ok || [4]string{n, v, r, a} != c {
			t.Errorf("fileForm(fileName(%v)) = %q %q %q %q %v", c, n, v, r, a, ok)
		}
	}
	for _, f := range []string{"google-chrome-stable_current_x86_64.rpm", "hello.rpm", "hello-1.0.rpm", "-1-1.noarch.rpm", "a--1.noarch.rpm", "a-1-1.rpm"} {
		if _, _, _, _, ok := fileForm(f); ok {
			t.Errorf("fileForm(%q) names a package", f)
		}
	}
}

// TestR_RPM_004_TheSortKeyOrdersAsRpm: bytes.Compare of the stored keys has the sign of rpm's order for every pair of a table of
// versions with tildes, carets, letters, epochs and leading zeros (R-API-029). Microseconds.
func TestR_RPM_004_TheSortKeyOrdersAsRpm(t *testing.T) {
	vs := []string{
		"1.0-1", "1.0-2", "1.0.1-1", "1.0~rc1-1", "1.0~~-1", "1.0^git1-1", "1.0^-1", "1.0a-1", "1.0.a-1", "1.01-1", "1.001-1",
		"2:0.1-1", "1:9.9-1", "0:1.0-1", "1.0-1.el10", "1.0-1.el10_1", "1.0-1.fc43", "10-1", "9-1", "1.0_1-1", "1.0-~1", "a-1", "A-1",
	}
	view := viewAdapter{}
	for _, a := range vs {
		for _, b := range vs {
			want := view.Compare(a, b)
			got := bytes.Compare(sortKey(a), sortKey(b))
			if want != 0 && sign(got) != sign(want) {
				t.Errorf("%s vs %s: the keys compare %d, rpm %d", a, b, got, want)
			}
		}
	}
	if rpmver.CompareEVR(rpmver.ParseEVR("2:0.1-1"), rpmver.ParseEVR("1:9.9-1")) <= 0 {
		t.Error("the epoch does not lead")
	}
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
