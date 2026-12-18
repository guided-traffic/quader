package apk

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_APK_025_TheRangeOfARuleIsApksOrder holds the range syntax of an exposure rule to apk's order (R-APK-025, R-APK-005), ready for
// the versions the indexes filter (Q-APK-29): a range admits what lies inside it, refuses what lies outside, and a text that is no range
// admits nothing. Microseconds, no data.
func TestR_APK_025_TheRangeOfARuleIsApksOrder(t *testing.T) {
	x := exposure{}
	if d := x.Dimensions(); !d.Packages || d.Versions {
		t.Errorf("the dimensions are %+v; want packages alone until the indexes filter versions", d)
	}
	for _, c := range []struct {
		expr    string
		in, out []string
	}{
		{">=1.0-r0 <2", []string{"1.0-r0", "1.0-r1", "1.0_p1", "1.9.9", "1.0a"}, []string{"2", "0.9", "1.0_rc1", "1.0", "2.0_alpha1"}},
		{"=1.0-r0", []string{"1.0-r0"}, []string{"1.0-r1", "1.0"}},
		{">9f-r0", []string{"9g-r0", "10"}, []string{"9f-r0", "9e"}},
	} {
		if err := x.ValidateRange(c.expr); err != nil {
			t.Fatalf("ValidateRange(%q) = %v", c.expr, err)
		}
		for _, v := range c.in {
			if !x.InRange(v, c.expr) {
				t.Errorf("InRange(%q, %q) is false", v, c.expr)
			}
		}
		for _, v := range c.out {
			if x.InRange(v, c.expr) {
				t.Errorf("InRange(%q, %q) is true", v, c.expr)
			}
		}
	}
	for _, bad := range []string{"", ">=v1.0", ">=1.0  <2", "~1.0", ">= 1.0", ">=1.0-rx", ">=1.0 " + strings.Repeat("<9.9.9 ", 40)} {
		if x.ValidateRange(bad) == nil || x.InRange("1.0", bad) {
			t.Errorf("the range %q is taken", bad)
		}
	}
}

// libfooRule is the rule an administrator writes to expose the package libfoo on an endpoint: by name, the only dimension apk offers
// (Q-APK-29).
var libfooRule = authz.ExposureRuleInput{Name: "libfoo", Enabled: true, Packages: authz.PatternLists{Include: []string{"libfoo"}}}

// TestR_APK_025_AnEndpointWithRulesServesThePackagesItsRulesName: on an endpoint with exposure rules a rule that names libfoo, by name
// alone as apk offers (Q-APK-29), exposes the file of every version of it, of a local and of a remote repository, since a rule of a format
// without the versions dimension refuses no version (endpoints.md Q-EP-117); libbar, which no rule names, answers the 404 of a missing
// resource (R-EP-013). The keys and the index are paths without a package of a format that cuts no document of its own and stay hidden
// (formats/alpine.md H-4185). Each answers 200 on the default endpoint first. Milliseconds; five packages of about 575 bytes and one
// signed index of two entries.
func TestR_APK_025_AnEndpointWithRulesServesThePackagesItsRulesName(t *testing.T) {
	expect := func(t *testing.T, h *formattest.Host, on string, want map[string]int) {
		t.Helper()
		for p, code := range want {
			if got := must(get(h, p)).Code; got != code {
				t.Errorf("%s answers %s with %d, want %d", on, p, got, code)
			}
		}
	}
	file := func(dir, name, v string) string { return dir + "/" + FileName(name, v) }
	const ok, hidden = http.StatusOK, http.StatusNotFound
	t.Run("local", func(t *testing.T) {
		h := newHost(t)
		for _, p := range [][2]string{{"libfoo", "1.0-r0"}, {"libfoo", "2.0_rc1-r0"}, {"libbar", "1.0-r0"}} {
			if err := uploaded(testDir, p[0], p[1], "x86_64")(h); err != nil {
				t.Fatal(err)
			}
		}
		foo1, foo2, bar := file(testDir, "libfoo", "1.0-r0"), file(testDir, "libfoo", "2.0_rc1-r0"), file(testDir, "libbar", "1.0-r0")
		keys := []string{"-/keys/", "-/keys/" + testKeyName}
		expect(t, h, "the default endpoint", map[string]int{foo1: ok, foo2: ok, bar: ok, keys[0]: ok, keys[1]: ok})
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, libfooRule)
		expect(t, h, "the endpoint with a rule for libfoo", map[string]int{foo1: ok, foo2: ok, bar: hidden, keys[0]: hidden, keys[1]: hidden})
	})
	t.Run("remote", func(t *testing.T) {
		foo, bar := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libbar", "1.0-r0", "x86_64")
		index, fooFile, barFile := remoteDir+"/"+IndexV2, file(remoteDir, "libfoo", "1.0-r0"), file(remoteDir, "libbar", "1.0-r0")
		doc := indexV2("x86_64", upstreamKey(), foo, bar)
		o := remoteHost()
		o.Class, o.RemoteURL = formats.Remote, "https://apk.upstream.test/"
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{index: doc}, Artifacts: map[string][]byte{fooFile: foo.body, barFile: bar.body}}
		h := formattest.NewHost(New(), o)
		if err := listed(h, remoteDir, foo, bar); err != nil {
			t.Fatal(err)
		}
		expect(t, h, "the default endpoint", map[string]int{index: ok, fooFile: ok, barFile: ok})
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, libfooRule)
		expect(t, h, "the endpoint with a rule for libfoo", map[string]int{index: hidden, fooFile: ok, barFile: hidden})
	})
}
