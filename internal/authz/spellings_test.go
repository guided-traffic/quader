package authz

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// spellingRegistry is testRegistry with an OCI-like format whose names have two spellings on one upstream, as OCI's on Docker Hub without
// a namespace prefix (formats/oci.md Q-OCI-279): below hub.test a one-component name n is library/n.
func spellingRegistry() *catalog.Registry {
	r := testRegistry()
	r.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "img", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "img", PatternSubject: catalog.SubjectName, PackageNames: true,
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

// spelledVirtuals holds the virtual repositories of an official image: all has a local member and the remote whose names have two
// spellings, outer reaches both through all, and one has only the remote whose names have one.
func spelledVirtuals() *fixture {
	f := newFixture().
		repo("own", "local", "img", "").
		repo("hub", "remote", "img", `{"remote":{"url":"https://hub.test"}}`).
		repo("ghcr", "remote", "img", `{"remote":{"url":"https://ghcr.test"}}`).
		repo("all", "virtual", "img", `{"virtual": {"members": ["own", "hub"]}}`).
		repo("outer", "virtual", "img", `{"virtual": {"members": ["all"]}}`).
		repo("one", "virtual", "img", `{"virtual": {"members": ["own", "ghcr"]}}`)
	f.policy(policyDef{name: "bot", selectors: []string{"@any"}, entries: map[string][]string{idBot: {"read"}}})
	f.policy(policyDef{name: "around", selectors: []string{"hub", "ghcr", "all", "outer", "one"}, entries: map[string][]string{idAlice: {"read"}, idBob: {"read"}}})
	f.policy(policyDef{name: "full name", selectors: []string{"own"}, pkgInc: []string{"library/busybox"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "both names", selectors: []string{"own"}, pkgInc: []string{"busybox", "library/busybox"}, entries: map[string][]string{idBob: {"read"}}})
	for _, v := range []string{"all", "outer", "one"} {
		f.exposure(ruleDef{endpoint: "customers", name: "short-" + v, repo: v, dims: ruleDims{Packages: PatternLists{Include: []string{"busybox"}}}})
	}
	return f
}

func spelledEngine(t *testing.T) *Engine {
	t.Helper()
	reg := spellingRegistry()
	return newTestEngine(t, spelledVirtuals(), func(o *Options) {
		o.Formats = reg
		o.Ceiling = NewExposureCeiling(map[string]string{"default": ExposureModeAll, "customers": ExposureModeRules}, reg)
	})
}

// TestR_AUTHZ_005_ARuleOfAVirtualRepositoryDecidesAnOfficialImageInEitherSpelling (Q-OCI-279): a token scope and an exposure rule that
// name a virtual repository with a Docker Hub member decide an official image in both spellings, on the virtual repository and on the
// member that serves it, also through a nested one; a virtual repository without such a member keeps one spelling. Fakes, no data,
// milliseconds.
func TestR_AUTHZ_005_ARuleOfAVirtualRepositoryDecidesAnOfficialImageInEitherSpelling(t *testing.T) {
	e := spelledEngine(t)
	through := func(repo, via, name string) Coordinate {
		c := read(repo, name, name+"/_tags/1.36")
		c.Addressed = qr(via)
		return c
	}
	scoped := func(via string, p scope.Patterns) Subject {
		return tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/" + via}, Packages: p, Actions: []string{"read"}}}})
	}
	short, not := scope.Patterns{Include: []string{"busybox"}}, scope.Patterns{Exclude: []string{"busybox"}}
	n := 0
	cases := []authzCase{
		{"a virtual repository without the member keeps one spelling", onEP(botSub, "customers"), through("ghcr", "one", "library/busybox"), DenyHidden, ReasonExposure, Read},
	}
	for _, via := range []string{"all", "outer"} {
		cases = append(cases,
			authzCase{via + ": the rule exposes the canonical name", onEP(botSub, "customers"), through(via, via, "library/busybox"), Allow, ReasonAllowGrant, ""},
			authzCase{via + ": the rule exposes the image in the member", onEP(botSub, "customers"), through("hub", via, "library/busybox"), Allow, ReasonAllowGrant, ""},
			authzCase{via + ": the rule exposes no other image", onEP(botSub, "customers"), through("hub", via, "library/alpine"), DenyHidden, ReasonExposure, Read},
			authzCase{via + ": the scope admits the image in the member", scoped(via, short), through("hub", via, "library/busybox"), Allow, ReasonAllowGrant, ""},
			authzCase{via + ": the scope admits no other image", scoped(via, short), through("hub", via, "library/alpine"), DenyHidden, ReasonScope, Read},
			authzCase{via + ": the scope's exclude refuses the image in the member", scoped(via, not), through("hub", via, "library/busybox"), DenyHidden, ReasonScope, Read},
		)
	}
	runAuthzCases(t, e, cases, &n)
	if n != 13 {
		t.Fatalf("%d cases", n)
	}
}

// TestR_API_029_TheCompiledRowsThroughAVirtualRepositoryDecideBothSpellings: the compiled rows of every member of a virtual repository
// whose names have two spellings agree with the decision point, the local member's too, whose own names have one. Fakes, no data.
func TestR_API_029_TheCompiledRowsThroughAVirtualRepositoryDecideBothSpellings(t *testing.T) {
	scoped := func(p scope.Patterns) Subject {
		return tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/all"}, Packages: p, Actions: []string{"read"}}}})
	}
	e := spelledEngine(t)
	subjects := map[string]Subject{
		"bot": botSub, "alice": aliceSub, "bob": bobSub,
		"scoped": scoped(scope.Patterns{Include: []string{"busybox"}}), "not": scoped(scope.Patterns{Exclude: []string{"library/busybox"}}),
	}
	pkgs := []string{"busybox", "library/busybox", "library/alpine", "acme/tool"}
	keys := []string{"own", "hub", "ghcr"}
	for name, base := range subjects {
		for _, ep := range []string{"default", "customers"} {
			for _, via := range []string{"", "all", "outer", "one"} {
				sub := onEP(base, ep)
				idx, err := e.Begin(t.Context(), sub, qrs(keys)...)
				if err != nil {
					t.Fatal(err)
				}
				rs, err := e.ReadScopeOn(t.Context(), idx, sub, qr(via), qrs(keys))
				if err != nil {
					t.Fatal(err)
				}
				for _, k := range keys {
					filter, ok := rs.(RowCompiler).CompileRows(qr(k))
					if !ok {
						t.Fatalf("%s on %s through %q: the rows of %s are not compiled", name, ep, via, k)
					}
					eval := filter.Evaluator()
					for _, p := range pkgs {
						if got, want := eval.Allows(p, ""), rs.MayRead(qr(k), p, ""); got != want {
							t.Errorf("%s on %s through %q: the row %s of %s is %v compiled and %v decided", name, ep, via, p, k, got, want)
						}
					}
				}
			}
		}
	}
}

// TestR_BAS_080_APackageWithTwoSpellingsIsFullOnBoth (R-BAS-081): a response through a virtual repository with a Docker Hub member names
// an official image `library/busybox` whichever name was typed, so the package is full only for a caller who reads what every member
// holds under either name: a local member holds them as two images. Fakes, no data.
func TestR_BAS_080_APackageWithTwoSpellingsIsFullOnBoth(t *testing.T) {
	e := spelledEngine(t)
	for _, c := range []struct {
		name string
		sub  Subject
		via  string
		want Reach
	}{
		{"one of the two names in the local member", aliceSub, "all", ReachPartial},
		{"one of the two names, nested", aliceSub, "outer", ReachPartial},
		{"both names in the local member", bobSub, "all", ReachFull},
		{"both names, nested", bobSub, "outer", ReachFull},
		{"a virtual repository whose names have one spelling", aliceSub, "one", ReachFull},
	} {
		idx, err := e.Begin(t.Context(), c.sub, qr(c.via))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{"library/busybox", "busybox"} {
			if p == "busybox" && c.via == "one" {
				continue // another image there, which the caller does not read in the local member
			}
			got, err := e.PackageReachOn(t.Context(), idx, c.sub, qr(c.via), []string{p})
			if err != nil {
				t.Fatal(err)
			}
			if got[p] != c.want {
				t.Errorf("%s: %s is %s, want %s", c.name, p, got[p], c.want)
			}
		}
		want := map[string]string{"one": "busybox"}[c.via]
		if want == "" {
			want = "library/busybox"
		}
		if got := idx.PackageName(qr(c.via), "busybox"); got != want {
			t.Errorf("%s: the package of busybox is %s, want %s", c.name, got, want)
		}
	}
	var none *Index
	if got := none.PackageName(qr("all"), "busybox"); got != "busybox" {
		t.Errorf("without an index the package is %s", got)
	}
}

// TestR_EP_016_ACheckOfAVirtualRepositoryJudgesAnOfficialImageInEitherSpelling (Q-OCI-279): the dry run of an endpoint's rules on a
// virtual repository answers what the ceiling decides, for both spellings of an official image where a member has two, and for the typed
// one where none has. Fakes, no data, milliseconds.
func TestR_EP_016_ACheckOfAVirtualRepositoryJudgesAnOfficialImageInEitherSpelling(t *testing.T) {
	e := spelledEngine(t)
	reg, x := spellingRegistry(), e.Index()
	cl := NewExposureCeiling(map[string]string{"customers": ExposureModeRules}, reg)
	es := NewExposureService(ExposureServiceOptions{Ceiling: cl})
	rule, err := compileRule("r1", "short", 1, true, ruleDims{Packages: PatternLists{Include: []string{"busybox"}}}, ruleFormatIn(reg, "img"))
	if err != nil {
		t.Fatal(err)
	}
	rules := []*compiledRule{rule}
	for _, c := range []struct {
		repo, pkg string
		want      bool
	}{
		{"all", "busybox", true},
		{"all", "library/busybox", true},
		{"all", "library/alpine", false},
		{"outer", "library/busybox", true},
		{"one", "busybox", true},
		{"one", "library/busybox", false},
	} {
		repo := q.EndpointsRepositoryByNameRow{ID: 1, ProjectKey: "it", Key: c.repo, Format: "img", Class: "virtual", Config: []byte(`{}`)}
		res := ExposureCheckResult{}
		es.judged("customers", repo, cl.exposure("img"), cl.names("img"), rules, rules, ExposureCheckInput{Repository: "it/" + c.repo, Package: c.pkg, Index: x}, &res)
		if res.Exposed != c.want {
			t.Errorf("%s %s: exposed %v (%s), want %v", c.repo, c.pkg, res.Exposed, res.Reason, c.want)
		}
	}
}
