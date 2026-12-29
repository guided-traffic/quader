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
// spellings, outer reaches both through all, one has a local member and a remote whose names have one, and pure has only the remote with
// two. Every endpoint of memberRules has its rule on each of them.
func spelledVirtuals() *fixture {
	f := newFixture().
		repo("own", "local", "img", "").
		repo("hub", "remote", "img", `{"remote":{"url":"https://hub.test"}}`).
		repo("ghcr", "remote", "img", `{"remote":{"url":"https://ghcr.test"}}`).
		repo("all", "virtual", "img", `{"virtual": {"members": ["own", "hub"]}}`).
		repo("outer", "virtual", "img", `{"virtual": {"members": ["all"]}}`).
		repo("one", "virtual", "img", `{"virtual": {"members": ["own", "ghcr"]}}`).
		repo("pure", "virtual", "img", `{"virtual": {"members": ["hub"]}}`)
	virtuals := []string{"all", "outer", "one", "pure"}
	f.policy(policyDef{name: "bot", selectors: []string{"@any"}, entries: map[string][]string{idBot: {"read"}}})
	f.policy(policyDef{name: "around", selectors: append([]string{"hub", "ghcr"}, virtuals...), entries: map[string][]string{idAlice: {"read"}, idBob: {"read"}}})
	f.policy(policyDef{name: "full name", selectors: []string{"own"}, pkgInc: []string{"library/busybox"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "both names", selectors: []string{"own"}, pkgInc: []string{"busybox", "library/busybox"}, entries: map[string][]string{idBob: {"read"}}})
	for _, r := range memberRules {
		for _, v := range virtuals {
			f.exposure(ruleDef{endpoint: r.name(), name: v, repo: v, dims: ruleDims{Packages: r.list}})
		}
	}
	return f
}

// memberRule is one rule of a virtual repository and what it decides of the names of ruleNames, one digit each: for a member whose names
// have one spelling and for the Docker Hub member.
type memberRule struct {
	list       PatternLists
	plain, hub string
}

func (r memberRule) name() string {
	return "include " + strings.Join(r.list.Include, ",") + " exclude " + strings.Join(r.list.Exclude, ",")
}

var ruleNames = []string{"busybox", "library/busybox", "billing"}

var memberRules = []memberRule{
	{PatternLists{Include: []string{"busybox"}}, "100", "110"},
	{PatternLists{Include: []string{"library/busybox"}}, "010", "110"},
	{PatternLists{Include: []string{"library/*"}}, "010", "111"},
	{PatternLists{Exclude: []string{"busybox"}}, "011", "001"},
	{PatternLists{Exclude: []string{"library/busybox"}}, "101", "001"},
	{PatternLists{Exclude: []string{"library/*"}}, "101", "000"},
}

// either is what one of two members admits.
func either(a, b string) string {
	out := []byte(a)
	for i := range out {
		out[i] = max(a[i], b[i])
	}
	return string(out)
}

func spelledEngine(t *testing.T) *Engine {
	t.Helper()
	reg := spellingRegistry()
	return newTestEngine(t, spelledVirtuals(), func(o *Options) {
		o.Formats = reg
		o.Ceiling = NewExposureCeiling(map[string]string{"default": ExposureModeAll}, reg)
	})
}

// decidedNames is what the engine decides of ruleNames in the repository as a read through the virtual one, one digit each.
func decidedNames(t *testing.T, e *Engine, sub Subject, repo, via string) string {
	t.Helper()
	out := ""
	for _, name := range ruleNames {
		c := read(repo, name, name+"/_tags/1.36")
		c.Addressed = qr(via)
		if e.Decide(t.Context(), sub, c).Outcome == Allow {
			out += "1"
		} else {
			out += "0"
		}
	}
	return out
}

// scopedTo is the bot with a token whose scope reads the names of the virtual repository.
func scopedTo(via string, p PatternLists) Subject {
	return tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{{
		Repositories: []string{"it/" + via}, Packages: scope.Patterns{Include: p.Include, Exclude: p.Exclude}, Actions: []string{"read"},
	}}})
}

// TestR_AUTHZ_005_ARuleOfAVirtualRepositoryIsReadInTheMembersNames (Q-OCI-279): an exposure rule and a token scope that name a virtual
// repository decide the Docker Hub member's image in either spelling and every other member's under the name as written, also through a
// nested virtual repository. Fakes, no data, milliseconds.
func TestR_AUTHZ_005_ARuleOfAVirtualRepositoryIsReadInTheMembersNames(t *testing.T) {
	e := spelledEngine(t)
	for _, r := range memberRules {
		for _, c := range []struct{ member, via, want string }{
			{"own", "all", r.plain},
			{"own", "outer", r.plain},
			{"own", "one", r.plain},
			{"ghcr", "one", r.plain},
			{"hub", "all", r.hub},
			{"hub", "outer", r.hub},
			{"hub", "pure", r.hub},
		} {
			if got := decidedNames(t, e, onEP(botSub, r.name()), c.member, c.via); got != c.want {
				t.Errorf("the exposure rule %s of %s decides %v in %s as %s, want %s", r.name(), c.via, ruleNames, c.member, got, c.want)
			}
			if got := decidedNames(t, e, scopedTo(c.via, r.list), c.member, c.via); got != c.want {
				t.Errorf("the scope %s on %s decides %v in %s as %s, want %s", r.name(), c.via, ruleNames, c.member, got, c.want)
			}
		}
	}
}

// TestR_EP_013_AVirtualRepositoryAdmitsWhatAMemberCouldAdmit: before a member is chosen a virtual repository admits a name one of its
// members could admit, so no member's decision is cut short, and one without a Docker Hub member decides the name as written. Fakes, no
// data, milliseconds.
func TestR_EP_013_AVirtualRepositoryAdmitsWhatAMemberCouldAdmit(t *testing.T) {
	e := spelledEngine(t)
	for _, r := range memberRules {
		for _, c := range []struct{ repo, via, want string }{
			{"all", "all", either(r.plain, r.hub)},
			{"outer", "outer", either(r.plain, r.hub)},
			{"all", "outer", either(r.plain, r.hub)},
			{"one", "one", r.plain},
			{"pure", "pure", r.hub},
		} {
			if got := decidedNames(t, e, onEP(botSub, r.name()), c.repo, c.via); got != c.want {
				t.Errorf("the rule %s of %s decides %v at %s as %s, want %s", r.name(), c.via, ruleNames, c.repo, got, c.want)
			}
		}
	}
}

// TestR_API_029_TheCompiledRowsThroughAVirtualRepositoryAreSpelledByTheMember: a compiled set of a rule or a scope of a virtual repository
// is spelled for the Docker Hub member's rows and for no other member's, and the rows agree with the decision point; a virtual repository
// itself holds no rows and is never compiled. Fakes, no data, milliseconds.
func TestR_API_029_TheCompiledRowsThroughAVirtualRepositoryAreSpelledByTheMember(t *testing.T) {
	e := spelledEngine(t)
	keys := []string{"own", "hub", "ghcr"}
	stored := map[string][]string{
		"own": {"busybox", "library/busybox", "billing", "acme/tool"}, "ghcr": {"busybox", "library/busybox", "acme/tool"},
		"hub": {"library/busybox", "library/billing", "acme/tool"},
	}
	sets := 0
	for _, via := range []string{"", "all", "outer", "one", "pure"} {
		subjects := []Subject{botSub, aliceSub, bobSub}
		for _, r := range memberRules {
			subjects = append(subjects, onEP(botSub, r.name()), onEP(aliceSub, r.name()))
			if via != "" {
				subjects = append(subjects, scopedTo(via, r.list))
			}
		}
		for i, sub := range subjects {
			idx, err := e.Begin(t.Context(), sub, qrs(keys)...)
			if err != nil {
				t.Fatal(err)
			}
			rs, err := e.ReadScopeOn(t.Context(), idx, sub, qr(via), qrs(append(keys, "all")))
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := rs.(RowCompiler).CompileRows(qr("all")); ok && (via == "" || via == "all" || via == "outer") {
				t.Errorf("subject %d through %q: a virtual repository's rows are compiled", i, via)
			}
			for _, k := range keys {
				filter, ok := rs.(RowCompiler).CompileRows(qr(k))
				if !ok {
					t.Fatalf("subject %d through %q: the rows of %s are not compiled", i, via, k)
				}
				for _, a := range filter.Alts {
					for _, f := range a {
						for _, s := range f {
							sets++
							if s.Spelled != (k == "hub") {
								t.Errorf("subject %d through %q: a set of %s has Spelled %v", i, via, k, s.Spelled)
							}
						}
					}
				}
				eval := filter.Evaluator()
				for _, p := range stored[k] {
					if got, want := eval.Allows(p, ""), rs.MayRead(qr(k), p, ""); got != want {
						t.Errorf("subject %d through %q: the row %s of %s is %v compiled and %v decided", i, via, p, k, got, want)
					}
				}
			}
		}
	}
	if sets < 100 {
		t.Fatalf("%d sets were compiled: the table holds too little", sets)
	}
}

// TestR_BAS_080_APackageThroughAVirtualRepositoryIsFullOnTheTypedName (R-BAS-081): a package through a virtual repository is full for a
// caller who reads the name typed in every member, whatever they read of its other spelling, and a Docker Hub member answers for both
// with a scope of either. Fakes, no data, milliseconds.
func TestR_BAS_080_APackageThroughAVirtualRepositoryIsFullOnTheTypedName(t *testing.T) {
	e := spelledEngine(t)
	fullName := PatternLists{Include: []string{"library/busybox"}}
	for _, c := range []struct {
		name        string
		sub         Subject
		via         string
		short, full Reach
	}{
		{"the full name in the local member", aliceSub, "all", ReachPartial, ReachFull},
		{"the full name in the local member, nested", aliceSub, "outer", ReachPartial, ReachFull},
		{"the full name, no member with two spellings", aliceSub, "one", ReachPartial, ReachFull},
		{"both names in the local member", bobSub, "all", ReachFull, ReachFull},
		{"both names in the local member, nested", bobSub, "outer", ReachFull, ReachFull},
		{"a scope of the full name", scopedTo("all", fullName), "all", ReachPartial, ReachFull},
		{"a scope of the full name, the Docker Hub member alone", scopedTo("pure", fullName), "pure", ReachFull, ReachFull},
	} {
		idx, err := e.Begin(t.Context(), c.sub, qr(c.via))
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.PackageReachOn(t.Context(), idx, c.sub, qr(c.via), []string{"busybox", "library/busybox"})
		if err != nil {
			t.Fatal(err)
		}
		if got["busybox"] != c.short || got["library/busybox"] != c.full {
			t.Errorf("%s: %v, want busybox %s and library/busybox %s", c.name, got, c.short, c.full)
		}
	}
}

// TestR_EP_016_TheCheckOfAVirtualRepositorySaysWhenMembersDiffer: the dry run of a rule on a virtual repository answers what the ceiling
// decides before a member is chosen, and warns when the rule exposes the name in one kind of member only. Fakes, no data, milliseconds.
func TestR_EP_016_TheCheckOfAVirtualRepositorySaysWhenMembersDiffer(t *testing.T) {
	x := spelledEngine(t).Index()
	reg := spellingRegistry()
	cl := NewExposureCeiling(map[string]string{"customers": ExposureModeRules, "default": ExposureModeAll}, reg)
	es := NewExposureService(ExposureServiceOptions{Ceiling: cl})
	include, exclude := PatternLists{Include: []string{"library/busybox"}}, PatternLists{Exclude: []string{"library/busybox"}}
	for _, c := range []struct {
		endpoint, repo, pkg string
		list                PatternLists
		exposed             bool
		warning             string
	}{
		{"customers", "all", "busybox", include, true, WarnOfficialImageOnly},
		{"customers", "outer", "busybox", include, true, WarnOfficialImageOnly},
		{"customers", "all", "library/busybox", include, true, ""},
		{"customers", "all", "library/alpine", include, false, ""},
		{"customers", "all", "busybox", exclude, true, WarnOfficialImageHidden},
		{"customers", "all", "library/busybox", exclude, false, ""},
		{"customers", "all", "library/alpine", exclude, true, ""},
		{"customers", "all", "acme/tool", exclude, true, ""},
		{"customers", "one", "busybox", include, false, ""},
		{"customers", "one", "busybox", exclude, true, ""},
		{"customers", "pure", "busybox", include, true, ""},
		{"customers", "pure", "busybox", exclude, false, ""},
		{"default", "all", "busybox", include, true, WarnEndpointNotInRulesMode},
	} {
		rule, err := compileRule("r1", "rule", 1, true, ruleDims{Packages: c.list}, ruleFormatIn(reg, "img"))
		if err != nil {
			t.Fatal(err)
		}
		repo := q.EndpointsRepositoryByNameRow{ID: 1, ProjectKey: "it", Key: c.repo, Format: "img", Class: "virtual", Config: []byte(`{}`)}
		res := ExposureCheckResult{}
		rules := []*compiledRule{rule}
		es.judged(c.endpoint, repo, cl.exposure("img"), cl.names("img"), rules, rules, ExposureCheckInput{Repository: "it/" + c.repo, Package: c.pkg, Index: x}, &res)
		if res.Exposed != c.exposed || strings.Join(res.Warnings, " ") != c.warning {
			t.Errorf("%s of %s under %v on %s: exposed %v (%s) %v, want %v and %q", c.pkg, c.repo, c.list, c.endpoint, res.Exposed, res.Reason, res.Warnings, c.exposed, c.warning)
		}
	}
}

// TestR_EP_018_AMembersViewIsReadInItsNames: the view of a virtual repository's rules, asked for a member, decides a package, a version and
// a tag in the member's names, in the index's view and in the one the format contract's kit builds without an index alike; asked for the
// repository itself it stays as it is, for a repository it does not know it exposes nothing, and the zero view stays closed. Fakes, no data, milliseconds.
func TestR_EP_018_AMembersViewIsReadInItsNames(t *testing.T) {
	x, reg := spelledEngine(t).Index(), spellingRegistry()
	cl := NewExposureCeiling(nil, reg)
	hub := ExposedRepository{Name: qr("hub"), Class: "remote", Format: "img", UpstreamURL: "https://hub.test"}
	own := ExposedRepository{Name: qr("own"), Class: "local", Format: "img"}
	decided := func(v *ExposureView) string {
		out := ""
		for _, n := range ruleNames {
			switch p := v.Package(n); {
			case v.Version(n, "1.36") != p || v.Tag(n, "1.36", "1.36") != p:
				out += "?"
			case p:
				out += "1"
			default:
				out += "0"
			}
		}
		return out
	}
	for _, r := range memberRules {
		kit, err := NewRepositoryExposure(reg, ExposedRepository{Name: qr("all"), Class: "virtual", Format: "img", Members: []ExposedRepository{own, hub}},
			[]ExposureRuleInput{{Name: "rule", Enabled: true, Packages: r.list}})
		if err != nil {
			t.Fatal(err)
		}
		for from, v := range map[string]*ExposureView{"the index": cl.View(x, r.name(), qr("all")), "the kit": kit.View()} {
			for name, c := range map[string]struct {
				view *ExposureView
				want string
			}{
				"the virtual repository": {v, either(r.plain, r.hub)}, "the local member": {v.ForMember(qr("own")), r.plain},
				"the Docker Hub member": {v.ForMember(qr("hub")), r.hub},
				"the repository itself": {v.ForMember(qr("all")), either(r.plain, r.hub)}, "a repository it does not know": {v.ForMember(qr("gone")), "000"},
			} {
				if got := decided(c.view); got != c.want {
					t.Errorf("%s, %s: %v is %s to %s, want %s", r.name(), from, ruleNames, got, name, c.want)
				}
			}
		}
	}
	if got := decided((&ExposureView{}).ForMember(qr("hub"))); got != "000" {
		t.Errorf("the view that exposes nothing answers %s for a member", got)
	}
}
