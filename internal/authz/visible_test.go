package authz

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

// idRowsAccount is the service account of npm-a in compiledRowsFixture.
const idRowsAccount = "sa-npm-a"

// readScopeFixture has two npm repositories and a virtual one over the first:
//
//	bot    reads everything
//	alice  reads npm-b only for the packages @a/*
//	bob    holds a grant on npm-a that only covers the paths x/**
//	carol  holds no grant
//	admin  holds the admin role, so content:bypass
//
// and the endpoint customers exposes npm-a for @acme/* from 2.0.0 on.
func readScopeFixture() *fixture {
	f := newFixture().
		repo("npm-a", "local", "npm", "").
		repo("npm-b", "local", "npm", "").
		repo("npm-v", "virtual", "npm", `{"virtual": {"members": ["npm-a"]}}`)
	f.policy(policyDef{name: "bot", selectors: []string{"@any"}, entries: map[string][]string{idBot: {"read"}}})
	f.policy(policyDef{name: "alice-b", selectors: []string{"npm-b"}, pkgInc: []string{"@a/*"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "bob-path", selectors: []string{"npm-a"}, pathInc: []string{"x/**"}, entries: map[string][]string{idBob: {"read"}}})
	f.bind(RoleAdmin, idOps)
	f.exposure(ruleDef{endpoint: "customers", name: "acme", repo: "npm-a", dims: ruleDims{
		Packages: PatternLists{Include: []string{"@acme/*"}}, Versions: VersionLists{Range: ptr(">=2.0.0")},
	}})
	return f
}

// TestR_API_029_ReadScopeShapes: the classification of a repository for a listing
// that aggregates versions (R-API-029, R-EP-014).
func TestR_API_029_ReadScopeShapes(t *testing.T) {
	e := newTestEngine(t, readScopeFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
	keys := []string{"npm-a", "npm-b", "npm-v", "ghost"}
	shapes := func(t *testing.T, sub Subject) map[string]ReadShape {
		t.Helper()
		idx, err := e.Begin(context.Background(), sub, qrs(keys)...)
		if err != nil {
			t.Fatal(err)
		}
		rs, err := e.ReadScopeOn(context.Background(), idx, sub, qr(""), qrs(keys))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]ReadShape{}
		for _, k := range keys {
			out[k] = rs.Shape(qr(k))
		}
		return out
	}
	adminOnly := adminSub
	cases := []struct {
		name string
		sub  Subject
		want map[string]ReadShape
	}{
		{"an unrestricted read grant on endpoint default reads every package", onEP(botSub, "default"), map[string]ReadShape{"npm-a": ReadAll, "npm-b": ReadAll, "npm-v": ReadNone, "ghost": ReadNone}},
		{"a subject without an endpoint has no ceiling", botSub, map[string]ReadShape{"npm-a": ReadAll, "npm-b": ReadAll, "npm-v": ReadNone, "ghost": ReadNone}},
		{"an endpoint with rules decides the rows of a repository it has a rule for one by one, and reads nothing of another", onEP(botSub, "customers"), map[string]ReadShape{"npm-a": ReadRows, "npm-b": ReadNone, "npm-v": ReadNone, "ghost": ReadNone}},
		{"an endpoint the configuration does not hold is treated as rules, of which it has none", onEP(botSub, "nowhere"), map[string]ReadShape{"npm-a": ReadNone, "npm-b": ReadNone, "npm-v": ReadNone, "ghost": ReadNone}},
		{"a grant narrowed by package patterns is decided row by row", onEP(aliceSub, "default"), map[string]ReadShape{"npm-a": ReadNone, "npm-b": ReadRows, "npm-v": ReadNone, "ghost": ReadNone}},
		{"a grant that only covers paths is decided row by row, and reads no package", onEP(bobSub, "default"), map[string]ReadShape{"npm-a": ReadRows, "npm-b": ReadNone, "npm-v": ReadNone, "ghost": ReadNone}},
		{"no grant reads nothing", onEP(carolSub, "default"), map[string]ReadShape{"npm-a": ReadNone, "npm-b": ReadNone, "npm-v": ReadNone, "ghost": ReadNone}},
		{"content:bypass reads every package", onEP(adminOnly, "default"), map[string]ReadShape{"npm-a": ReadAll, "npm-b": ReadAll, "npm-v": ReadNone, "ghost": ReadNone}},
		{"content:bypass is bound by the ceiling of an endpoint with rules", onEP(adminOnly, "customers"), map[string]ReadShape{"npm-a": ReadRows, "npm-b": ReadNone, "npm-v": ReadNone, "ghost": ReadNone}},
		{"a token scope that lists elements decides row by row", onEP(tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/npm-a"}, Actions: []string{"read"}}}}), "default"), map[string]ReadShape{"npm-a": ReadRows, "npm-b": ReadRows, "npm-v": ReadNone, "ghost": ReadNone}},
		{"a token scope that inherits does not narrow", onEP(tokenScop(botSub, scope.Scope{Inherit: true}), "default"), map[string]ReadShape{"npm-a": ReadAll, "npm-b": ReadAll, "npm-v": ReadNone, "ghost": ReadNone}},
		{"an anonymous subject reads nothing while the switch is off", onEP(anonSub, "default"), map[string]ReadShape{"npm-a": ReadNone, "npm-b": ReadNone, "npm-v": ReadNone, "ghost": ReadNone}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := shapes(t, tc.sub)
			for k, want := range tc.want {
				if got[k] != want {
					t.Errorf("%s: %s, want %s", k, got[k], want)
				}
			}
		})
	}
}

// TestR_API_029_ReadScopeAgreesWithTheDecisionPoint: whatever shape a repository has,
// it never promises more or less than DecideOn answers for a package read of a
// repository that holds rows: ReadAll allows every row, ReadNone allows none, and
// MayRead is the decision of DecideOn on the package's document (Q-AUTHZ-250). The
// compiled form a listing's statement applies (CompileRows, Q-API-489) answers what
// DecideOn answers for every row wherever it compiles, over every pattern form of
// R-AUTHZ-005 in grants, token scopes, exposure rules and both spellings of a name,
// and the forms it leaves to Go are the ones the comment of rows_compiled.go names.
// Two compiled forms of one repository with one fingerprint decide every row alike
// (architecture.md Q-ARCH-80570), whichever subject, scope and endpoint made them.
// The compiled filters and their answers are written to testdata/compiled_rows.json,
// which the integration test TestR_API_029_CompiledRowsAgreeInTheDatabase holds
// PostgreSQL's row_readable to; -update-compiled-rows rewrites the file.
func TestR_API_029_ReadScopeAgreesWithTheDecisionPoint(t *testing.T) {
	cases := &compiledCases{}
	t.Run("the fixture of the shapes", func(t *testing.T) {
		e := newTestEngine(t, readScopeFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
		subjects := map[string]Subject{
			"bot": botSub, "alice": aliceSub, "bob": bobSub, "carol": carolSub, "admin": adminSub,
			"scoped bot": tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/npm-a"}, Actions: []string{"read"}}}}),
		}
		agree(t, e, cases, agreement{
			keys: []string{"npm-a", "npm-b", "npm-v"}, subjects: subjects, endpoints: []string{"", "default", "customers", "nowhere"},
			addressed: []string{""}, pkgs: []string{"@a/x", "@acme/sdk", "@b/y", "plain"}, versions: []string{"", "1.0.0", "2.1.0", "3.0.0-beta"},
			goOnly: func(_, ep, via, k string) bool { return ep == "customers" && via == "" && k == "npm-a" },
		})
	})
	t.Run("every pattern form", func(t *testing.T) {
		reg := spellingRegistry()
		e := newTestEngine(t, compiledRowsFixture(), func(o *Options) {
			o.Formats = reg
			o.Ceiling = NewExposureCeiling(map[string]string{"default": ExposureModeAll, "customers": ExposureModeRules, "partners": ExposureModeRules}, reg)
		})
		meta := userSub("user-meta", "meta", "group-auditors")
		subjects := map[string]Subject{
			"bot": botSub, "alice": aliceSub, "bob": bobSub, "carol": carolSub, "admin": adminSub, "meta": meta, "anonymous": anonSub,
			"external": func() Subject { s := userSub("user-ext", "ext"); s.External = true; return s }(),
			"scoped bot": tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{
				{Repositories: []string{"it/npm-a"}, Packages: scope.Patterns{Include: []string{"@acme/*"}}, Actions: []string{"read"}},
				{Repositories: []string{"it/nu"}, Paths: scope.Patterns{Exclude: []string{"acme.secret/**"}}, Actions: []string{"read"}},
				{Repositories: []string{"it/hub"}, Packages: scope.Patterns{Include: []string{"busybox"}}, Actions: []string{"read"}},
				{Repositories: []string{"it/npm-int"}, Packages: scope.Patterns{Exclude: []string{"plain"}}, Actions: []string{"read"}},
				{Repositories: []string{"it/npm-b"}, Actions: []string{"write"}},
			}}),
			"virtual scope": tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{
				{Repositories: []string{"it/npm-v"}, Packages: scope.Patterns{Include: []string{"@acme/**"}}, Actions: []string{"read"}},
			}}),
			"scoped meta": tokenScop(meta, scope.Scope{System: []string{string(ContentMetadataRead)}, Repositories: []scope.Grant{
				{Repositories: []string{"@any-local"}, Paths: scope.Patterns{Include: []string{"@acme/**", "*/index.json"}}, Actions: []string{"read"}},
			}}),
			"scoped alice": tokenScop(aliceSub, scope.Scope{Repositories: []scope.Grant{
				{Repositories: []string{"it/npm-int", "it/nu"}, Packages: scope.Patterns{Include: []string{"pl?in", "acme.*"}}, Actions: []string{"read"}},
			}}),
		}
		maps.Copy(subjects, compiledCISubjects())
		agree(t, e, cases, agreement{
			keys:      []string{"npm-a", "npm-b", "npm-v", "npm-pub", "npm-int", "npm-unl", "nu", "hub", "ghcr", "apt", "defs"},
			subjects:  subjects,
			endpoints: []string{"", "default", "customers", "partners"},
			addressed: []string{"", "npm-v"},
			pkgs: []string{
				"@a/x", "@acme/sdk", "@acme/secret-x", "@acme/sub/deep", "@b/y", "plain", "plin", "pl/in", "a*b", "axb",
				"acme.core", "acme.internal", "acme.secret", "busybox", "library/busybox", "library/alpine", "alpine", "acme/tool", "x",
			},
			versions: []string{"", "1.0.0", "1.0.5", "1.2.0", "2.1.0", "3.0.0-beta"},
			goOnly: func(sub, ep, via, k string) bool {
				switch {
				case via != "":
					return false
				case ep == "customers" && k == "npm-a", ep == "partners" && k == "npm-int":
					// A version range and a rule without pre-releases are the format's version order's to decide.
					return true
				}
				// A path pattern of a format that states no rule for its documents' paths, where no exposure rule hides the
				// repository first.
				return k == "defs" && (sub == "bob" || sub == "scoped meta" || sub == "ci by path") && ep != "customers"
			},
		})
	})
	writeCompiledCases(t, cases)
	// The names of an upstream's index are no names Quader stored: the compiled form decides them as MayRead does, also one the format
	// takes for no name, over a format that compares names as written and gives a package no document, as Conda's (R-CONDA-015).
	t.Run("the names an upstream's Conda index writes", func(t *testing.T) {
		f := newFixture().repo("channel", "remote", "apt", `{"remote":{"url":"https://channel.test"}}`)
		f.policy(policyDef{name: "alice-c", selectors: []string{"channel"}, pkgInc: []string{"lib*", "_*", "py?"}, pkgExc: []string{"lib*-dev"}, entries: map[string][]string{idAlice: {"read"}}})
		f.policy(policyDef{name: "bob-c", selectors: []string{"channel"}, pkgExc: []string{"zope.*", "7*"}, entries: map[string][]string{idBob: {"read"}}})
		agree(t, newTestEngine(t, f, func(o *Options) { o.Formats = testRegistry() }), &compiledCases{}, agreement{
			keys: []string{"channel"}, endpoints: []string{""}, addressed: []string{""}, versions: []string{""},
			subjects: map[string]Subject{
				"alice": aliceSub, "bob": bobSub,
				"scoped bob": tokenScop(bobSub, scope.Scope{Repositories: []scope.Grant{
					{Repositories: []string{"it/channel"}, Packages: scope.Patterns{Include: []string{"*.*", "*-*"}}, Actions: []string{"read"}},
				}}),
			},
			pkgs: []string{
				"libgcc", "libgcc-ng", "libxml2-dev", "_libgcc_mutex", "_openmp_mutex", "py4", "py.4", "python_abi", "ca-certificates", "zope.interface",
				"7zip", "ruamel.yaml.clib", "font-ttf-dejavu-sans-mono", "LibGCC", "Zope.Interface", "lib/gcc", "lib gcc",
			},
			goOnly: func(string, string, string, string) bool { return false },
		})
	})
	t.Run("R-AUTHZ-009 the gate of a nested virtual repository", func(t *testing.T) {
		e := newTestEngine(t, nestedRowsFixture(), func(o *Options) {
			o.Ceiling = NewExposureCeiling(map[string]string{"default": ExposureModeAll, "partners": ExposureModeRules}, testRegistry())
		})
		ci := ciSubject(frozenOf("101", systemTier("gitlab-internal/none", nil,
			inline([]string{"it/outer", "it/direct", "it/npm-x"}, nil, "", claims.Read))))
		agree(t, e, &compiledCases{}, agreement{
			keys: []string{"npm-x", "npm-y", "inner"},
			subjects: map[string]Subject{
				"bot": botSub, "alice": aliceSub, "bob": bobSub, "meta": userSub("user-meta", "meta", "group-auditors"), "ci": ci, "admin": adminSub,
				"ci bound to alice": withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idAlice, claims.Read)), active(idAlice, principal.KindUser)),
				"scoped bot":        tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/outer"}, Actions: []string{"read"}}}}),
			},
			endpoints: []string{"", "default", "partners"},
			addressed: []string{"", "outer", "inner", "direct"},
			pkgs:      []string{"@a/x", "plain"}, versions: []string{"", "1.0.0"},
			goOnly: func(string, string, string, string) bool { return false },
		})
	})
}

// compiledCISubjects are the CI subjects over compiledRowsFixture (R-AUTHZ-014, R-CI-024): a token by its mapping's policies, by inline
// grants with a package and with a path pattern, by the tier of a project and of another one, by a service account and a claim group, bound
// to a user who reads less (beside an unbound mapping too, and that under a scope), to one who is switched off and to an administrator, one
// whose mapping has ended, and one bound to an external user whose unbound mapping has ended.
func compiledCISubjects() map[string]Subject {
	byPath := inline([]string{"it/npm-a", "it/nu", "it/defs"}, nil, claims.OwnershipNone, claims.Read)
	byPath.Paths = &claims.PatternSet{Include: []string{"@acme/**", "acme.*/**", "x"}, Exclude: []string{"@acme/secret*"}}
	derived := systemTier("gitlab-internal/derived", nil)
	derived.ServiceAccounts, derived.ClaimGroups, derived.DerivedReadOnly = []string{idRowsAccount}, []string{idWeb}, true
	ended := systemTier("gitlab-internal/ended", nil, inline([]string{"*/*"}, nil, claims.OwnershipNone, claims.Read))
	ended.ExpiresAt = ptr(time.Now().Add(-time.Minute))
	external := active(idAlice, principal.KindUser)
	external.External = true
	switchedOff := active(idBob, principal.KindUser)
	switchedOff.Active = false
	halfBound := withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idCarol, claims.Read), systemTier("gitlab-internal/acme", nil)),
		active(idCarol, principal.KindUser))
	scoped := halfBound
	scoped.Scope = &scope.Scope{Repositories: []scope.Grant{
		{Repositories: []string{"it/npm-v"}, Packages: scope.Patterns{Include: []string{"@acme/*"}}, Actions: []string{"read"}},
		{Repositories: []string{"it/npm-b"}, Actions: []string{"read"}},
	}}
	return map[string]Subject{
		"ci by policy":  ciSubject(frozenOf("101", systemTier("gitlab-internal/acme", nil))),
		"ci by package": ciSubject(frozenOf("101", systemTier("gitlab-internal/pkgs", nil, inline([]string{"it/npm-*", "it/hub"}, []string{"@acme/*", "pl?in", "busybox"}, claims.OwnershipNone, claims.Read)))),
		"ci by path":    ciSubject(frozenOf("101", systemTier("gitlab-internal/paths", nil, byPath))),
		"ci of the project": ciSubject(frozenOf("101",
			projectTier("gitlab-internal/acme", "it", "project-it", inline([]string{"it/npm-int"}, []string{"@b/*"}, claims.OwnershipNone, claims.Read)))),
		"ci of another project": ciSubject(frozenOf("101",
			projectTier("gitlab-internal/acme", "web", idProjWeb, inline([]string{"*/*"}, nil, claims.OwnershipNone, claims.Read)))),
		"ci by its account": withPrincipals(frozenOf("101", derived), active(idRowsAccount, principal.KindServiceAccount)),
		"ci bound to alice": withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idAlice, claims.Read)), active(idAlice, principal.KindUser)),
		"ci bound and not":  halfBound,
		"ci bound to an administrator": withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", "user-root", claims.Read)),
			active("user-root", principal.KindUser, idOps)),
		"ci bound to nobody":         withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idBob, claims.Read)), switchedOff),
		"ci under a scope":           scoped,
		"ci whose mapping has ended": ciSubject(frozenOf("101", ended)),
		"ci bound to an external user beside an ended mapping": withPrincipals(frozenOf("101",
			boundTo("gitlab-internal/bound", idAlice, claims.Read), ended), external),
	}
}

// nestedRowsFixture is a virtual repository that reaches a member through a nested one: outer over inner and npm-y, inner over npm-x;
// direct lists npm-x before inner, so it reaches npm-x without a nested one. bot reads all of them, alice all but inner, bob
// outer, direct and some names of npm-x; the auditors hold content:metadata-read. The endpoint partners exposes outer.
func nestedRowsFixture() *fixture {
	f := newFixture().
		repo("npm-x", "local", "npm", "").
		repo("npm-y", "local", "npm", "").
		repo("inner", "virtual", "npm", `{"virtual": {"members": ["npm-x"]}}`).
		repo("outer", "virtual", "npm", `{"virtual": {"members": ["inner", "npm-y"]}}`).
		repo("direct", "virtual", "npm", `{"virtual": {"members": ["npm-x", "inner"]}}`)
	f.policy(policyDef{name: "bot", selectors: []string{"@any"}, entries: map[string][]string{idBot: {"read"}}})
	f.policy(policyDef{name: "alice", selectors: []string{"outer", "direct", "npm-x", "npm-y"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "bob", selectors: []string{"outer", "direct"}, entries: map[string][]string{idBob: {"read"}}})
	f.policy(policyDef{name: "bob-x", selectors: []string{"npm-x"}, pkgInc: []string{"@a/*"}, entries: map[string][]string{idBob: {"read"}}})
	f.bind(RoleAdmin, idOps).bind(RoleAuditor, "group-auditors")
	f.exposure(ruleDef{endpoint: "partners", name: "outer", repo: "outer", dims: ruleDims{Prereleases: true}})
	return f
}

// compiledRowsFixture holds a repository for each form a compiled row decision has to state:
//
//	npm-a    local npm, member of npm-v: a name pattern with "**", an exclude and "?" (carol), a path pattern (bob)
//	npm-b    local npm: a name pattern with "*" (alice), an escaped "*" (carol); exposed on partners by name and version globs
//	npm-pub  public: every subject reads it; npm-int internal: an internal subject reads it under its token scope
//	npm-unl  public and unlisted: a level reads no row of it, a grant does
//	nu       local NuGet-like: names and patterns fold to lower case, paths compare in lower case
//	hub      remote of an upstream whose names have two spellings; ghcr of one that has one
//	apt      no package document: a path pattern meets no path; defs the same without the rules of the document's path
//	hub, defs  formats without the versions dimension, each with a rule on partners that holds prereleases false
//
// The mapping gitlab-internal/acme reads by a policy of the instance (npm-b, nu, hub) and by one of the project (npm-a), and the account
// idRowsAccount is npm-a's own.
func compiledRowsFixture() *fixture {
	f := newFixture().
		repo("npm-a", "local", "npm", "").
		repo("npm-b", "local", "npm", "").
		repo("npm-v", "virtual", "npm", `{"virtual": {"members": ["npm-a"]}}`).
		repo("npm-pub", "local", "npm", "").
		repo("npm-int", "local", "npm", "").
		repo("npm-unl", "local", "npm", `{"unlisted": true}`).
		repo("nu", "local", "nuget", "").
		repo("hub", "remote", "img", `{"remote":{"url":"https://hub.test"}}`).
		repo("ghcr", "remote", "img", `{"remote":{"url":"https://ghcr.test"}}`).
		repo("apt", "local", "apt", "").
		repo("defs", "local", "defs", "")
	f.levels("npm-pub", "public", "public").levels("npm-int", "internal", "internal").levels("npm-unl", "public", "public")
	f.policy(policyDef{name: "bot", selectors: []string{"@any"}, entries: map[string][]string{idBot: {"read"}}})
	f.policy(policyDef{name: "alice-b", selectors: []string{"npm-b"}, pkgInc: []string{"@a/*"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "alice-nu", selectors: []string{"nu"}, pkgInc: []string{"Acme.*"}, pathExc: []string{"*.internal/**"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "bob-path", selectors: []string{"npm-a"}, pathInc: []string{"@acme/**"}, pathExc: []string{"@acme/secret*"}, entries: map[string][]string{idBob: {"read"}}})
	f.policy(policyDef{name: "bob-hub", selectors: []string{"hub", "ghcr"}, pkgInc: []string{"busybox"}, entries: map[string][]string{idBob: {"read"}}})
	f.policy(policyDef{name: "bob-apt", selectors: []string{"apt", "defs"}, pathExc: []string{"x"}, entries: map[string][]string{idBob: {"read"}}})
	f.policy(policyDef{name: "carol-a", selectors: []string{"npm-a"}, pkgInc: []string{"@acme/**", "pl?in"}, pkgExc: []string{"@acme/secret*"}, entries: map[string][]string{idCarol: {"read"}}})
	f.policy(policyDef{name: "carol-b", selectors: []string{"npm-b"}, pkgInc: []string{"a\\*b"}, entries: map[string][]string{idCarol: {"read"}}})
	f.policy(policyDef{name: "carol-hub", selectors: []string{"hub"}, pkgInc: []string{"*", "*/*"}, pkgExc: []string{"library/alpine"}, entries: map[string][]string{idCarol: {"read"}}})
	f.policy(policyDef{name: "carol-unl", selectors: []string{"npm-unl"}, pkgInc: []string{"plain"}, entries: map[string][]string{idCarol: {"read"}}})
	f.policy(policyDef{name: "ci-names", selectors: []string{"npm-b", "nu", "hub"}, pkgInc: []string{"@a/*", "Acme.*", "library/*"}, pkgExc: []string{"acme.secret"}, entries: map[string][]string{idMapAcm: {"read"}}})
	f.policy(policyDef{name: "ci-project", project: "project-it", selectors: []string{"npm-a"}, pkgInc: []string{"@acme/**"}, entries: map[string][]string{idMapAcm: {"read"}}})
	f.policy(policyDef{name: "ci-claims", selectors: []string{"npm-b"}, pkgInc: []string{"plain"}, entries: map[string][]string{idWeb: {"read"}}})
	f.accountGrant("npm-a", idRowsAccount, "it/npm-a/ci", "read")
	f.bind(RoleAdmin, idOps).bind(RoleAuditor, "group-auditors")
	f.exposure(ruleDef{endpoint: "customers", name: "acme", repo: "npm-a", dims: ruleDims{
		Packages: PatternLists{Include: []string{"@acme/*"}}, Versions: VersionLists{Range: ptr(">=2.0.0")},
	}})
	f.exposure(ruleDef{endpoint: "partners", name: "a-ones", repo: "npm-b", dims: ruleDims{
		Packages: PatternLists{Include: []string{"@a/*", "a\\*b"}}, Versions: VersionLists{Include: []string{"1.*"}, Exclude: []string{"1.0.*"}}, Prereleases: true,
	}})
	f.exposure(ruleDef{endpoint: "partners", name: "acme-docs", repo: "nu", dims: ruleDims{Paths: PatternLists{Include: []string{"acme.*/**"}}, Prereleases: true}})
	// A rule of a format without the versions dimension (img, defs) holds prereleases false, the one value the API takes there, and
	// refuses no version (Q-EP-117).
	f.exposure(ruleDef{endpoint: "partners", name: "short", repo: "hub", dims: ruleDims{Packages: PatternLists{Include: []string{"busybox"}}}})
	f.exposure(ruleDef{endpoint: "partners", name: "defs", repo: "defs", dims: ruleDims{}})
	f.exposure(ruleDef{endpoint: "partners", name: "through", repo: "npm-v", dims: ruleDims{Packages: PatternLists{Include: []string{"@acme/**"}}, Prereleases: true}})
	f.exposure(ruleDef{endpoint: "partners", name: "pub", repo: "npm-pub", dims: ruleDims{Prereleases: true}})
	f.exposure(ruleDef{endpoint: "partners", name: "off", repo: "npm-pub", disabled: true, dims: ruleDims{Prereleases: true}})
	f.exposure(ruleDef{endpoint: "partners", name: "int", repo: "npm-int", dims: ruleDims{Prereleases: false}})
	return f
}

// agreement is one run of the agreement check: every subject on every endpoint, addressing each repository named, reads every
// package and version of every key.
type agreement struct {
	keys      []string
	subjects  map[string]Subject
	endpoints []string
	addressed []string
	pkgs      []string
	versions  []string
	// goOnly names the subject, endpoint, addressed repository and key whose rows the decision point decides in Go: CompileRows
	// must refuse them, unless the subject reads no row whatever the exposure says, and compile every other one of a shape other than
	// ReadNone. A virtual repository is always Go's.
	goOnly func(sub, ep, via, key string) bool
}

func agree(t *testing.T, e *Engine, cases *compiledCases, a agreement) {
	t.Helper()
	ctx := context.Background()
	checked, compiled := 0, 0
	// decides is the first decision table met of a repository's fingerprint.
	decides := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(a.subjects)) {
		for _, ep := range a.endpoints {
			for _, via := range a.addressed {
				sub := onEP(a.subjects[name], ep)
				idx, err := e.Begin(ctx, sub, qrs(a.keys)...)
				if err != nil {
					t.Fatal(err)
				}
				rs, err := e.ReadScopeOn(ctx, idx, sub, qr(via), qrs(a.keys))
				if err != nil {
					t.Fatal(err)
				}
				for _, k := range a.keys {
					virtual := idx.repo(qr(k)).Class == repository.Virtual
					filter, ok := rs.(RowCompiler).CompileRows(qr(k))
					eval := filter.Evaluator()
					wantGo := virtual || a.goOnly(name, ep, via, k)
					noRow := ok && len(filter.Alts) == 0
					if ok == wantGo && rs.Shape(qr(k)) != ReadNone && !noRow {
						t.Errorf("%s on %q via %q: %s compiles %v", name, ep, via, k, ok)
					}
					readable := make([]byte, 0, len(a.pkgs)*len(a.versions))
					for _, p := range a.pkgs {
						for _, v := range a.versions {
							c := Coordinate{Repository: qr(k), Package: p, Version: v, Kind: KindMetadata, Actions: []Action{Read}, Addressed: qr(via)}
							// A row of a repository the addressed one does not reach is no read the client asked for (Q-AUTHZ-168).
							decided := idx.addressedReaches(qr(via), qr(k)) && e.DecideOn(ctx, idx, sub, e.atPackage(idx, c)).Outcome == Allow
							if got := rs.MayRead(qr(k), p, v); got != decided {
								t.Errorf("%s on %q via %q reads %s %s@%s: MayRead %v, DecideOn %v", name, ep, via, k, p, v, got, decided)
							}
							switch shape := rs.Shape(qr(k)); {
							case virtual:
								// A virtual repository holds no rows: ReadNone says so, and its gate allows a read whatever the shape.
							case shape == ReadAll && !decided:
								t.Errorf("%s on %q via %q: %s is ReadAll and %s@%s is refused", name, ep, via, k, p, v)
							case shape == ReadNone && decided:
								t.Errorf("%s on %q via %q: %s is ReadNone and %s@%s is allowed", name, ep, via, k, p, v)
							}
							if ok {
								if got := eval.Allows(p, v); got != decided {
									t.Errorf("%s on %q via %q reads %s %s@%s: the compiled form %v, DecideOn %v (%s)", name, ep, via, k, p, v, got, decided, rowfilter.Filter{1: filter}.JSON())
								}
								readable = append(readable, map[bool]byte{false: '0', true: '1'}[decided])
							}
							checked++
						}
					}
					if ok {
						compiled++
						set := fmt.Sprintf("%s %x", k, filter.Fingerprint())
						if first, met := decides[set]; met && first != string(readable) {
							t.Errorf("%s on %q via %q: the fingerprint of %s stands for %s and for %s", name, ep, via, k, first, readable)
						}
						decides[set] = string(readable)
						cases.add(compiledCase{Filter: filter, Names: a.pkgs, Versions: a.versions, Readable: string(readable)})
					}
				}
			}
		}
	}
	if checked == 0 || compiled == 0 {
		t.Fatalf("%d rows checked, %d filters compiled", checked, compiled)
	}
}

// compiledCase is one compiled filter of a repository and the decision point's answers: Readable holds '1' or '0' per name and
// version, the names outer, in the order of Names and Versions.
type compiledCase struct {
	Filter   rowfilter.Repo `json:"filter"`
	Names    []string       `json:"names"`
	Versions []string       `json:"versions"`
	Readable string         `json:"readable"`
}

// compiledCases are the distinct filters of a run, each once.
type compiledCases struct {
	seen  map[string]bool
	cases []compiledCase
}

func (c *compiledCases) add(k compiledCase) {
	key := string(rowfilter.Filter{0: k.Filter}.JSON()) + k.Readable
	if c.seen == nil {
		c.seen = map[string]bool{}
	}
	if !c.seen[key] {
		c.seen[key] = true
		c.cases = append(c.cases, k)
	}
}

var updateCompiledRows = flag.Bool("update-compiled-rows", false, "rewrite testdata/compiled_rows.json from the decision point")

const compiledRowsFile = "testdata/compiled_rows.json"

// writeCompiledCases compares the cases with testdata/compiled_rows.json, or rewrites it with -update-compiled-rows.
func writeCompiledCases(t *testing.T, c *compiledCases) {
	t.Helper()
	if t.Failed() {
		return
	}
	// One case per line: the file is read by the integration test, not by people.
	b := []byte("[\n")
	for i, k := range c.cases {
		line, err := json.Marshal(k)
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			b = append(b, ",\n"...)
		}
		b = append(b, line...)
	}
	b = append(b, "\n]\n"...)
	if *updateCompiledRows {
		if err := os.WriteFile(compiledRowsFile, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	have, err := os.ReadFile(compiledRowsFile)
	if err != nil || !bytes.Equal(have, b) {
		t.Fatalf("%s is not the decision point's (%v): rewrite it with go test ./internal/authz -run %s -update-compiled-rows", compiledRowsFile, err, t.Name())
	}
}

// TestR_API_029_ReadScopeExposureDecidesVersions: on an endpoint with rules the rows
// follow the rule's packages and range, and a pre-release is hidden unless the rule
// admits it.
func TestR_API_029_ReadScopeExposureDecidesVersions(t *testing.T) {
	e := newTestEngine(t, readScopeFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
	sub := onEP(botSub, "customers")
	idx, err := e.Begin(context.Background(), sub, qr("npm-a"), qr("npm-b"))
	if err != nil {
		t.Fatal(err)
	}
	rs, err := e.ReadScopeOn(context.Background(), idx, sub, qr(""), []qname.Repo{qr("npm-a"), qr("npm-b")})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		repo, pkg, version string
		want               bool
	}{
		{"npm-a", "@acme/sdk", "2.1.0", true},
		{"npm-a", "@acme/sdk", "1.9.0", false},
		{"npm-a", "@acme/sdk", "3.0.0-beta", false},
		{"npm-a", "other", "2.1.0", false},
		{"npm-b", "@acme/sdk", "2.1.0", false},
	} {
		if got := rs.MayRead(qr(tc.repo), tc.pkg, tc.version); got != tc.want {
			t.Errorf("%s %s@%s: %v, want %v", tc.repo, tc.pkg, tc.version, got, tc.want)
		}
	}
}
