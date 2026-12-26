package advisorykey

import "testing"

// TestR_APK_023_TheKeyOfEveryPathShape is R-APK-023's table of keys: the first directory of the form v<major>.<minor> of the upstream's
// path and the package's directory names the branch, the origin (else the name) the source package; a path without a branch has no key.
func TestR_APK_023_TheKeyOfEveryPathShape(t *testing.T) {
	for _, c := range []struct {
		upstream, dir, name, origin string
		want                        string
	}{
		{"", "v3.25/main/x86_64", "proftpd", "proftpd", "v3.25/proftpd"},
		{"", "v3.25/main/x86_64", "libcrypto3", "openssl", "v3.25/openssl"},
		{"", "v3.22/community/aarch64", "foo", "", "v3.22/foo"},
		{"", "alpine/v3.24/main/x86_64", "foo", "foo", "v3.24/foo"},
		{"https://dl-cdn.alpinelinux.org/alpine/", "v3.25/main/x86_64", "foo", "foo", "v3.25/foo"},
		{"https://dl-cdn.alpinelinux.org/alpine/v3.23/main/", "x86_64", "foo", "foo", "v3.23/foo"},
		{"https://cdn.alpinelinux.org/", "edge/main/x86_64", "foo", "foo", ""},
		{"https://cdn.alpinelinux.org/", "latest-stable/main/x86_64", "foo", "foo", ""},
		{"https://downloads.openwrt.org/", "releases/25.12.6/packages/x86_64/base", "adb", "adb", ""},
		{"", "x86_64", "foo", "foo", ""},
		{"", "v3/main/x86_64", "foo", "foo", ""},
		{"", "v3.25a/main/x86_64", "foo", "foo", ""},
		{"", "3.25/main/x86_64", "foo", "foo", ""},
	} {
		got, ok := KeyOf(c.upstream, c.dir, c.name, c.origin)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("KeyOf(%q, %q, %q, %q) = %q, %v; want %q", c.upstream, c.dir, c.name, c.origin, got, ok, c.want)
		}
	}
}

// TestR_APK_023_AVersionIsReleasedInABranchTheDataCovers (Q-APK-11840): one directory of a branch the data has is enough; a directory that
// names no branch, or one the data does not have (an old branch, a publisher's own version number), is none.
func TestR_APK_023_AVersionIsReleasedInABranchTheDataCovers(t *testing.T) {
	data := func(branch string) bool { return branch == "v3.24" || branch == "v3.25" }
	shape := func(string) bool { return true }
	for _, c := range []struct {
		name, upstream string
		dirs           []string
		has            func(string) bool
		want           bool
	}{
		{"a branch the data has", "", []string{"v3.25/main/x86_64"}, data, true},
		{"beside edge", "", []string{"edge/main/x86_64", "v3.25/main/x86_64"}, data, true},
		{"beside a branch the data does not have", "", []string{"v3.0/main/x86_64", "v3.24/main/x86_64"}, data, true},
		{"the branch of the upstream's URL", "https://cdn.alpinelinux.org/v3.25/main/", []string{"x86_64"}, data, true},
		{"a branch older than the data", "", []string{"v3.0/main/x86_64"}, data, false},
		{"such a branch of the upstream's URL", "https://cdn.alpinelinux.org/v3.0/main/", []string{"x86_64"}, data, false},
		{"a product's own version", "", []string{"myapp/v1.4/x86_64"}, data, false},
		{"its shape alone while the data is not complete", "", []string{"myapp/v1.4/x86_64"}, shape, true},
		{"edge while the data is not complete", "", []string{"edge/main/x86_64"}, shape, false},
		{"no directory", "", nil, shape, false},
	} {
		if got := Released(c.upstream, c.dirs, c.has); got != c.want {
			t.Errorf("%s: Released = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestR_APK_023_AnEntrysReleaseAndAKey: an entry's qualifier names a branch, "edge" and the plain ecosystem none; a key splits back.
func TestR_APK_023_AnEntrysReleaseAndAKey(t *testing.T) {
	if b, ok := ReleaseOf("v3.25"); !ok || b != "v3.25" {
		t.Errorf("ReleaseOf(v3.25) = %q, %v", b, ok)
	}
	for _, q := range []string{"edge", "", "v3", "3.25", "v3.25.1", "v12345.1"} {
		if _, ok := ReleaseOf(q); ok {
			t.Errorf("ReleaseOf(%q) names a branch", q)
		}
	}
	if b, o, ok := SplitKey("v3.25/proftpd"); !ok || b != "v3.25" || o != "proftpd" {
		t.Errorf("SplitKey = %q, %q, %v", b, o, ok)
	}
	for _, k := range []string{"proftpd", "edge/proftpd", "v3.25/"} {
		if _, _, ok := SplitKey(k); ok {
			t.Errorf("SplitKey(%q) is a key", k)
		}
	}
}

// TestR_APK_023_OpenWrtsRemotesAreMatchedInNoEcosystem (Q-APK-65, H-4022): a remote of OpenWrt's hosts is in no ecosystem, every other in
// Alpine.
func TestR_APK_023_OpenWrtsRemotesAreMatchedInNoEcosystem(t *testing.T) {
	for u, want := range map[string]string{
		"https://downloads.openwrt.org/":               "",
		"https://archive.openwrt.org/releases/":        "",
		"https://cdn.alpinelinux.org/":                 Ecosystem,
		"https://dl-cdn.alpinelinux.org/alpine/v3.25/": Ecosystem,
		"https://mirror.corp.example/alpine/":          Ecosystem,
		"https://notopenwrt.org.example/":              Ecosystem,
	} {
		if got := EcosystemOfUpstream(u); got != want {
			t.Errorf("EcosystemOfUpstream(%q) = %q, want %q", u, got, want)
		}
	}
}
