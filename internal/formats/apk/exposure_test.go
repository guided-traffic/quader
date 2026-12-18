package apk

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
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

// TestR_APK_025_AnEndpointWithRulesServesNothingOfARepository states what the decision point does with apk on an endpoint with exposure
// rules today (formats/alpine.md H-4185): a rule that exposes libfoo by name exposes neither its file, whose version no rule of a format
// without the versions dimension admits, nor the keys and the index, which are paths without a package of a format with package names
// (R-EP-013). Each answers the 404 of a missing resource where the default endpoint serves it. Milliseconds; one package of about 575
// bytes and one signed index of one entry.
func TestR_APK_025_AnEndpointWithRulesServesNothingOfARepository(t *testing.T) {
	serve := func(t *testing.T, h *formattest.Host, paths ...string) []int {
		t.Helper()
		var codes []int
		for _, p := range paths {
			codes = append(codes, must(get(h, p)).Code)
		}
		return codes
	}
	on := func(t *testing.T, h *formattest.Host, paths ...string) {
		t.Helper()
		for i, code := range serve(t, h, paths...) {
			if code != http.StatusOK {
				t.Fatalf("the default endpoint answers %s with %d", paths[i], code)
			}
		}
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, libfooRule)
		for i, code := range serve(t, h, paths...) {
			if code != http.StatusNotFound {
				t.Errorf("the endpoint with a rule for libfoo answers %s with %d, want 404", paths[i], code)
			}
		}
	}
	t.Run("local", func(t *testing.T) {
		h := newHost(t)
		if err := uploaded(testDir, "libfoo", "1.0-r0", "x86_64")(h); err != nil {
			t.Fatal(err)
		}
		on(t, h, testDir+"/"+FileName("libfoo", "1.0-r0"), "-/keys/", "-/keys/"+testKeyName)
	})
	t.Run("remote", func(t *testing.T) {
		doc := indexV2("x86_64", upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64"))
		path := remoteDir + "/" + IndexV2
		tw := newTwin()
		member := keyMember(upstreamKey())
		ix := rows.RemoteIndex{Path: path, Dir: remoteDir, DocSHA256: sha256Of(doc), KeysSHA256: sha256Of([]byte(SettingsOf(member).UpstreamKeys))}
		if err := tw.PutRemoteIndex(context.Background(), nil, 1, ix, nil); err != nil {
			t.Fatal(err)
		}
		o := hostOptions()
		o.Data, o.Class, o.RemoteURL = tw, formats.Remote, "https://apk.upstream.test/"
		o.Document = map[string]any{"apk": member}
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{path: doc}}
		on(t, formattest.NewHost(New(), o), path)
	})
}
