package maven

import (
	"context"
	"crypto/sha1" //nolint:gosec // Maven's checksum file of a document, compared as a client compares it
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_MVN_024_ARulesRangeIsMavensSyntaxInMavensOrder: a rule's range is one range of Maven's syntax or a union of them, each bound a
// Maven version, at most 256 bytes; a plain version, an open bracket and a bound above the other are refused; a version lies in a range
// by Maven's order; a snapshot version and a qualifier below the release are pre-releases to the catalog's versioning; a rule's package
// globs match `groupId:artifactId` as the spec's table says (R-MVN-024, Q-MVN-41). Strings; microseconds.
func TestR_MVN_024_ARulesRangeIsMavensSyntaxInMavensOrder(t *testing.T) {
	x := exposure{}
	for expr, ok := range map[string]bool{
		"[2.0,4.0)": true, "(,1.5]": true, "[1.2]": true, "[1.0,2.0),[3.0,)": true, "[1.2.*]": true, "[1.0, 2.0 )": true,
		"1.2": false, "": false, "[1.0": false, "[2.0,1.0]": false, ">=1.0": false, "[1.0 2.0]": false, "[1.0,2.0)x": false,
		"[${v},)": false, "[1.0,2.0,3.0]": false,
	} {
		if err := x.ValidateRange(expr); (err == nil) != ok {
			t.Errorf("ValidateRange(%q) = %v, want ok %v", expr, err, ok)
		}
	}
	// A union of 42 ranges: 256 bytes; the same with one digit more in its first bound is refused.
	at256, at257 := "[1.00,2.0)"+strings.Repeat(",[3.0]", 41), "[1.000,2.0)"+strings.Repeat(",[3.0]", 41)
	if len(at256) != 256 || x.ValidateRange(at256) != nil || len(at257) != 257 || x.ValidateRange(at257) == nil {
		t.Errorf("the bound of 256 bytes: %d bytes, %v", len(at256), x.ValidateRange(at256))
	}
	for v, in := range map[string]bool{
		"2.0": true, "2.0.0": true, "3.9.9": true, "4.0-rc1": true, "4.0-SNAPSHOT": true, "4.0": false, "2.0-rc1": false, "1.9": false, "x y": false,
	} {
		if got := x.InRange(v, "[2.0,4.0)"); got != in {
			t.Errorf("InRange(%q, [2.0,4.0)) = %v, want %v", v, got, in)
		}
	}
	if x.InRange("2.0", "2.0") || !x.InRange("10.0", "[1.0],[3.0,)") || x.InRange("2.0", "[1.0],[3.0,)") {
		t.Error("a plain version admits its version, or a union is not the union of its ranges")
	}
	if d := x.Dimensions(); !d.Packages || !d.Versions || d.Tags {
		t.Errorf("dimensions = %+v, want packages and versions, no tags", d)
	}
	v := formats.CatalogEntry(New()).Exposure.Versioning
	for s, want := range map[string]bool{"2.1-rc1": true, "3.0-SNAPSHOT": true, "1.0-beta-2": true, "2.0": false, "1.0-sp1": false} {
		if pre, ok := v.Prerelease(s); pre != want || !ok {
			t.Errorf("Prerelease(%q) = %v, %v, want %v", s, pre, ok, want)
		}
	}
	if _, ok := v.Prerelease("not a version"); ok {
		t.Error("Prerelease accepted a text that is no version")
	}
	for pattern, names := range map[string]map[string]bool{
		"org.acme:*":   {"org.acme:lib": true, "org.acme.tools:lib": false},
		"org.acme.*:*": {"org.acme.tools:lib": true, "org.acme:lib": false},
		"*:lib":        {"org.acme:lib": true, "org.acme:lib-core": false},
	} {
		p, err := repository.CompilePattern(repository.SubjectName, pattern)
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range names {
			if p.Match(name) != want {
				t.Errorf("%s matches %s: %v, want %v", pattern, name, !want, want)
			}
		}
	}
}

// customers is the endpoint with exposure rules of the exposure tests.
var customers = formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}

// packagesInRange is one rule of the endpoint: the packages by name, the versions in a range of Maven's syntax, no pre-releases.
func packagesInRange(rng string, packages ...string) authz.ExposureRuleInput {
	r := authz.ExposureRuleInput{Name: "customers", Enabled: true, Packages: authz.PatternLists{Include: packages}}
	if rng != "" {
		r.Versions.Range = &rng
	}
	return r
}

// TestR_MVN_024_TheDocumentsListOnlyWhatTheViewExposes: on an endpoint whose rule exposes org.acme:lib and the plugin
// org.acme:acme-maven-plugin in [1.0,2.0] without pre-releases, the artifact's document lists 1.0 and 2.0 and not 2.1-rc1 or
// 3.0-SNAPSHOT, its .sha1 is the digest of those bytes; the snapshot version's document, its base-version name and the document of a
// package the rule does not expose answer 404; the group's document names the exposed plugin and not the other. Without rules each
// lists everything (R-MVN-024, R-EP-018). Unit through the GET route over the twin; ten files of a few hundred bytes; milliseconds.
func TestR_MVN_024_TheDocumentsListOnlyWhatTheViewExposes(t *testing.T) {
	h := newHost()
	for _, seed := range []func(*formattest.Host) error{
		release("org.acme", "lib", "1.0"), release("org.acme", "lib", "2.0"), release("org.acme", "lib", "2.1-rc1"),
		deployed("org/acme/lib/3.0-SNAPSHOT/lib-3.0-20261213.101500-1.pom", pomOf("org.acme", "lib", "3.0-SNAPSHOT")),
		release("org.acme", "tool", "1.0"),
		plugin("org.acme", "acme-maven-plugin", "1.0", "acme"), plugin("org.acme", "other-maven-plugin", "1.0", "other"),
	} {
		if err := seed(h); err != nil {
			t.Fatal(err)
		}
	}
	h.UseEndpoint(t, customers, packagesInRange("[1.0,2.0]", "org.acme:lib", "org.acme:acme-maven-plugin"))
	on := func(p string) *formattest.Response {
		t.Helper()
		resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	lib := on("org/acme/lib/maven-metadata.xml")
	body := lib.Body.String()
	if lib.Code != http.StatusOK || !strings.Contains(body, "<version>1.0</version>") || !strings.Contains(body, "<version>2.0</version>") ||
		strings.Contains(body, "2.1-rc1") || strings.Contains(body, "3.0-SNAPSHOT") || !strings.Contains(body, "<latest>2.0</latest>") {
		t.Fatalf("the artifact's document on the endpoint: %d\n%s", lib.Code, body)
	}
	sum := sha1.Sum(lib.Body.Bytes()) //nolint:gosec // as above
	if s := on("org/acme/lib/maven-metadata.xml.sha1"); s.Code != http.StatusOK || s.Body.String() != hex.EncodeToString(sum[:]) {
		t.Fatalf("its .sha1 = %d %q, want the digest of the filtered bytes", s.Code, s.Body.String())
	}
	for _, p := range []string{
		"org/acme/lib/3.0-SNAPSHOT/maven-metadata.xml", "org/acme/lib/3.0-SNAPSHOT/lib-3.0-SNAPSHOT.pom", "org/acme/tool/maven-metadata.xml",
	} {
		if r := on(p); r.Code != http.StatusNotFound || r.Body.String() != "not_found: "+"The resource does not exist." {
			t.Errorf("%s on the endpoint = %d %q, want the one 404", p, r.Code, r.Body.String())
		}
	}
	if g := on("org/acme/maven-metadata.xml").Body.String(); !strings.Contains(g, "<prefix>acme</prefix>") || strings.Contains(g, "other") {
		t.Errorf("the group's document on the endpoint names\n%s\nwant acme alone", g)
	}

	h.UseEndpoint(t, formats.EndpointFacts{})
	all := string(read(t, h, "org/acme/lib/maven-metadata.xml"))
	g := string(read(t, h, "org/acme/maven-metadata.xml"))
	if !strings.Contains(all, "2.1-rc1") || !strings.Contains(all, "3.0-SNAPSHOT") || !strings.Contains(g, "<prefix>other</prefix>") {
		t.Errorf("without a view the documents are\n%s\n%s", all, g)
	}
}

// TestR_MVN_024_ARuleByPackageNamesServesTheGroupsDocument: the decision point refuses the folder's artifact org:acme on an endpoint
// whose rule names only the plugin org.acme:acme-maven-plugin; the group's document org/acme/maven-metadata.xml then lists the plugins of
// org.acme the rule exposes, its .sha1 the digest of those bytes, and answers the one 404 where the rule exposes none. On an endpoint
// without rules a refusal of org:acme stays the answer: there it is the grants' (R-MVN-024, Q-MVN-42, Q-MVN-53). Unit through the GET
// route over the twin; four files of a few hundred bytes; milliseconds.
func TestR_MVN_024_ARuleByPackageNamesServesTheGroupsDocument(t *testing.T) {
	grantsOfPlugin := false // the grants read the plugin alone
	o := hostOptions()
	o.Allow = func(t formats.Target) error {
		if grantsOfPlugin && slices.Contains(t.Actions, formats.ActionRead) && t.Package != "" && t.Package != "org.acme:acme-maven-plugin" {
			return authz.NotFound()
		}
		return nil
	}
	h := newHostOf(o)
	for _, seed := range []func(*formattest.Host) error{
		plugin("org.acme", "acme-maven-plugin", "1.0", "acme"), plugin("org.acme", "other-maven-plugin", "1.0", "other"),
	} {
		if err := seed(h); err != nil {
			t.Fatal(err)
		}
	}
	on := func(p string) *formattest.Response {
		t.Helper()
		resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	h.UseEndpoint(t, customers, packagesInRange("[1.0,)", "org.acme:acme-maven-plugin"))
	g := on("org/acme/maven-metadata.xml")
	if body := g.Body.String(); g.Code != http.StatusOK || !strings.Contains(body, "<prefix>acme</prefix>") || strings.Contains(body, "other") ||
		strings.Contains(body, "<versioning>") {
		t.Fatalf("the group's document on the endpoint: %d\n%s", g.Code, body)
	}
	sum := sha1.Sum(g.Body.Bytes()) //nolint:gosec // as above
	if s := on("org/acme/maven-metadata.xml.sha1"); s.Code != http.StatusOK || s.Body.String() != hex.EncodeToString(sum[:]) {
		t.Fatalf("its .sha1 = %d %q", s.Code, s.Body.String())
	}
	for _, c := range []struct {
		name string
		set  func()
	}{
		{"a rule that exposes no plugin of the group", func() { h.UseEndpoint(t, customers, packagesInRange("", "org.acme:lib")) }},
		{"no rules: the grants refuse org:acme", func() { h.UseEndpoint(t, formats.EndpointFacts{}); grantsOfPlugin = true }},
	} {
		c.set()
		if r := on("org/acme/maven-metadata.xml"); r.Code != http.StatusNotFound || r.Body.String() != "not_found: The resource does not exist." {
			t.Errorf("%s: %d %q, want the one 404", c.name, r.Code, r.Body.String())
		}
	}
}
