package authz

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// spellingRegistry is testRegistry with an OCI-like format whose names have two spellings on one upstream, as OCI's on Docker Hub without
// a namespace prefix (formats/oci.md Q-OCI-279): below hub.test a one-component name n is library/n.
func spellingRegistry() *catalog.Registry {
	r := testRegistry()
	r.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "img", Classes: []catalog.Class{catalog.Local, catalog.Remote}, Layout: "img", PatternSubject: catalog.SubjectName, PackageNames: true,
		},
		Names:           exactNames{},
		DocumentPath:    func(name string) (string, bool) { return name + "/_taglist", name != "" },
		DocumentRewrite: []catalog.Rewrite{{Pattern: `(?s)^(.+)$`, Replacement: `\1/_taglist`}},
		SpellingRewrite: func(upstreamURL string) []catalog.Rewrite {
			if upstreamURL != "https://hub.test" {
				return []catalog.Rewrite{}
			}
			return []catalog.Rewrite{{Pattern: `(?s)^([^/]+)$`, Replacement: `library/\1`}, {Pattern: `(?s)^library/([^/]+)$`, Replacement: `\1`}}
		},
		Exposure: catalog.Exposure{Exposable: true, Packages: true},
		Spellings: func(upstreamURL, name string) (string, string) {
			if upstreamURL != "https://hub.test" {
				return name, ""
			}
			if rest, ok := strings.CutPrefix(name, "library/"); ok && !strings.Contains(rest, "/") {
				return name, rest
			}
			if !strings.Contains(name, "/") {
				return "library/" + name, name
			}
			return name, ""
		},
	})
	return r
}

// TestR_AUTHZ_005_APatternOfEitherSpellingOfAnOfficialImageMatchesIt: on a remote whose upstream gives an image two spellings, the
// decision on the image's canonical name `library/busybox` is matched by a pattern written for either spelling, in a grant, in a token
// scope and in an exposure rule; an exclude of either refuses it; a remote of another upstream keeps one spelling (Q-OCI-279).
func TestR_AUTHZ_005_APatternOfEitherSpellingOfAnOfficialImageMatchesIt(t *testing.T) {
	f := newFixture().
		repo("hub", "remote", "img", `{"remote":{"url":"https://hub.test"}}`).
		repo("ghcr", "remote", "img", `{"remote":{"url":"https://ghcr.test"}}`)
	f.policy(policyDef{name: "short", selectors: []string{"hub", "ghcr"}, pkgInc: []string{"busybox"}, entries: map[string][]string{idBob: {"read"}}})
	f.policy(policyDef{name: "except", selectors: []string{"hub"}, pkgInc: []string{"*", "*/*"}, pkgExc: []string{"busybox"}, entries: map[string][]string{idCarol: {"read"}}})
	f.policy(policyDef{name: "all", selectors: []string{"hub"}, entries: map[string][]string{idAlice: {"read"}, idBot: {"read"}}})
	f.policy(policyDef{name: "library", selectors: []string{"hub"}, pkgInc: []string{"library/*"}, entries: map[string][]string{idAudit: {"read"}}})
	f.exposure(ruleDef{endpoint: "customers", name: "short", repo: "hub", dims: ruleDims{Packages: PatternLists{Include: []string{"busybox"}}}})
	reg := spellingRegistry()
	e := newTestEngine(t, f, func(o *Options) {
		o.Formats = reg
		o.Ceiling = NewExposureCeiling(map[string]string{"default": ExposureModeAll, "customers": ExposureModeRules}, reg)
	})
	canonical := func(repo, name string) Coordinate { return read(repo, name, name+"/_tags/1.36") }
	auditor := userSub(idAudit, "auditor")
	narrow := scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/hub"}, Packages: scope.Patterns{Include: []string{"busybox"}}, Actions: []string{"read"}}}}
	n := 0
	runAuthzCases(t, e, []authzCase{
		{"a grant of the short spelling reads the canonical name", bobSub, canonical("hub", "library/busybox"), Allow, ReasonAllowGrant, ""},
		{"a grant of the short spelling reads the short name", bobSub, canonical("hub", "busybox"), Allow, ReasonAllowGrant, ""},
		{"a grant of the short spelling reads no other image", bobSub, canonical("hub", "library/alpine"), DenyHidden, ReasonNoGrant, Read},
		{"a grant of the canonical spelling reads the short name", auditor, canonical("hub", "busybox"), Allow, ReasonAllowGrant, ""},
		{"an exclude of the short spelling refuses the short name", carolSub, canonical("hub", "busybox"), DenyHidden, ReasonNoGrant, Read},
		{"an exclude of the short spelling refuses the canonical name", carolSub, canonical("hub", "library/busybox"), DenyHidden, ReasonNoGrant, Read},
		{"the include of every other image still reads one", carolSub, canonical("hub", "library/alpine"), Allow, ReasonAllowGrant, ""},
		{"another upstream keeps one spelling", bobSub, canonical("ghcr", "library/busybox"), DenyHidden, ReasonNoGrant, Read},
		{"a token scope of the short spelling admits the canonical name", tokenScop(aliceSub, narrow), canonical("hub", "library/busybox"), Allow, ReasonAllowGrant, ""},
		{"a token scope of the short spelling admits no other image", tokenScop(aliceSub, narrow), canonical("hub", "library/alpine"), DenyHidden, ReasonScope, Read},
		{"an exposure rule of the short spelling exposes the canonical name", onEP(botSub, "customers"), canonical("hub", "library/busybox"), Allow, ReasonAllowGrant, ""},
		{"an exposure rule of the short spelling exposes no other image", onEP(botSub, "customers"), canonical("hub", "library/alpine"), DenyHidden, ReasonExposure, Read},
	}, &n)
	if n != 12 {
		t.Fatalf("%d cases", n)
	}
}
