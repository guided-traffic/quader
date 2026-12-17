package apk

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_APK_002_TheRoutesMatchBothLayouts holds Match to R-APK-002: Alpine's and OpenWrt's trees reach their routes, a path outside the
// layout is 404 apk_not_found, and `-/keys/` reaches only the key routes. Milliseconds, no data.
func TestR_APK_002_TheRoutesMatchBothLayouts(t *testing.T) {
	f := New()
	for _, c := range []struct{ method, path, route, name string }{
		{http.MethodGet, "v3.25/main/x86_64/APKINDEX.tar.gz", routeIndexGet, ""},
		{http.MethodGet, "v3.25/main/x86_64/Packages.adb", routeIndexGet, ""},
		{http.MethodGet, "releases/25.12.6/packages/x86_64/base/packages.adb", routeIndexGet, ""},
		{http.MethodGet, "releases/25.12.6/targets/x86/64/packages/packages.adb.asc", routeIndexGet, ""},
		{http.MethodGet, "v3.25/main/x86_64/libjpeg-9f-r0.apk", routePackageGet, "libjpeg"},
		{http.MethodHead, "v3.25/main/x86_64/libjpeg-9f-r0.apk", routePackageGet, "libjpeg"},
		{http.MethodGet, "releases/25.12.6/packages/aarch64_generic/base/464xlat-13.apk", routePackageGet, "464xlat"},
		{http.MethodGet, "releases/25.12.6/packages/x86_64/base/adb-5.0.2~6fe92d1a-r5.apk", routePackageGet, "adb"},
		{http.MethodGet, "releases/25.12.6/targets/x86/64/kmods/6.12.112-1-b4125196ecec75391093e1e2edeba490/packages.adb", routeIndexGet, ""},
		{http.MethodGet, "x86_64/py3-foo-2-1.0_rc1-r3.apk", routePackageGet, "py3-foo-2"},
		{http.MethodPut, "edge/testing/riscv64/hello-1.0-r0.apk", routePackagePut, "hello"},
		{http.MethodGet, "a/b/c/d/e/f/x86_64/hello-1.0-r0.apk", routePackageGet, "hello"},
		{http.MethodGet, "-/keys/", routeKeysList, ""},
		{http.MethodGet, "-/keys/quader-0123abcd.rsa.pub", routeKeysGet, ""},
		{http.MethodHead, "-/keys/quader-0123abcd.rsa.pub", routeKeysGet, ""},
	} {
		r, ps, err := f.Match(c.method, c.path)
		if err != nil || r.Name != c.route || ps[paramName] != c.name {
			t.Errorf("Match(%s %s) = %v %v %v; want %s with the name %q", c.method, c.path, r, ps, err, c.route, c.name)
		}
	}
	// `..` and an empty segment are the platform's 400 invalid_path, before the format's own refusal.
	for _, p := range []string{"x86_64/../hello-1.0-r0.apk", "v3.25//x86_64/hello-1.0-r0.apk", "-/keys/../x.rsa.pub", "x86_64/%2e%2e/hello-1.0-r0.apk"} {
		_, _, err := f.Match(http.MethodGet, p)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeInvalidPath {
			t.Errorf("Match(GET %s) = %v; want 400 invalid_path", p, err)
		}
	}
	for _, p := range []string{
		strings.Repeat("a", 65) + "/x86_64/hello-1.0-r0.apk", "-/x86_64/hello-1.0-r0.apk", "v3.25/-/x86_64/hello-1.0-r0.apk",
		"a/b/c/d/e/f/g/x86_64/hello-1.0-r0.apk", "hello-1.0-r0.apk", "x86_64/hello-1.0-r0.deb", "-/keys/x/y.rsa.pub", "-/keys", "-/other/",
		"v3.25/main/x86_64/", ".x/x86_64/APKINDEX.tar.gz", "x86_64/a%2Fb.apk",
	} {
		_, _, err := f.Match(http.MethodGet, p)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeAPKNotFound {
			t.Errorf("Match(GET %s) = %v; want 404 apk_not_found", p, err)
		}
	}
	if _, _, err := f.Match(http.MethodPut, "-/keys/quader-0123abcd.rsa.pub"); errs.KindOf(err) != errs.MethodNotAllowed {
		t.Errorf("PUT of a key = %v; want 405", err)
	}
	if _, _, err := f.Match(http.MethodPut, "v3.25/main/x86_64/APKINDEX.tar.gz"); errs.KindOf(err) != errs.MethodNotAllowed {
		t.Errorf("PUT of an index = %v; want 405", err)
	}
}

// TestR_APK_005_AFileNameSplitsOnce holds the cut of `<name>-<version>.apk` to apk's grammar: a name may end in a dash and digits, the
// version holds one dash before its release. Microseconds.
func TestR_APK_005_AFileNameSplitsOnce(t *testing.T) {
	for file, want := range map[string][2]string{
		"libjpeg-9f-r0.apk": {"libjpeg", "9f-r0"}, "py3-foo-2-1.0_rc1-r3.apk": {"py3-foo-2", "1.0_rc1-r3"}, "464xlat-13.apk": {"464xlat", "13"},
		"a-1-1.apk": {"a-1", "1"}, "a-1-r0-2.apk": {"a-1-r0", "2"}, "g++-14.2.0-r6.apk": {"g++", "14.2.0-r6"},
		"adb-5.0.2~6fe92d1a-r5.apk": {"adb", "5.0.2~6fe92d1a-r5"}, "base-files-1718~981c978eff.apk": {"base-files", "1718~981c978eff"},
	} {
		name, v, ok := splitFile(file)
		if !ok || name != want[0] || v != want[1] {
			t.Errorf("splitFile(%s) = %q %q %v; want %q %q", file, name, v, ok, want[0], want[1])
		}
		if FileName(name, v) != file {
			t.Errorf("FileName(%q, %q) = %q; want %q", name, v, FileName(name, v), file)
		}
	}
	for _, file := range []string{"hello.apk", "hello-x.apk", "-1.0.apk", "hello-1.0-r.apk", "hello-1.0"} {
		if name, v, ok := splitFile(file); ok {
			t.Errorf("splitFile(%s) = %q %q; want none", file, name, v)
		}
	}
}
