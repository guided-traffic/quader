package authz

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_EP_012_ARuleExposesAClassTheFormatExposesWholeWithoutNarrowing: a format that names a class an endpoint exposes whole
// (catalog.Exposure.Whole, Q-EP-115), as RPM names its remotes (formats/rpm.md Q-RPM-92), takes a rule without packages, versions or
// path patterns that restrict on a repository of that class, and refuses every dimension that would narrow with 422
// dimension_not_supported and the format's reason; the other classes narrow as before. The journal's replay applies the same check.
// In process, microseconds.
func TestR_EP_012_ARuleExposesAClassTheFormatExposesWholeWithoutNarrowing(t *testing.T) {
	reg := catalog.NewRegistry()
	const reason = "its metadata are signed by its upstream's key"
	reg.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "rpmish", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "rpmish",
			PatternSubject: catalog.SubjectName, PackageNames: true, NoPackageDocument: "a root's metadata list every package",
		},
		Names:        exactNames{},
		DocumentPath: noDocumentPath,
		Exposure: catalog.Exposure{
			Exposable: true, Packages: true, Versions: true, Versioning: semverish{},
			Whole: map[catalog.Class]string{catalog.Remote: reason},
		},
	})
	s := NewExposureService(ExposureServiceOptions{Ceiling: NewExposureCeiling(nil, reg)})
	narrowing := ExposureRuleInput{
		Name: "r", Repository: "it/rpm-remote", Packages: PatternLists{Include: []string{"quader-*"}},
		Versions: VersionLists{Exclude: []string{"2.*"}, Range: ptr("<3.0.0")},
	}
	pointers := func(ps []ProblemField) []string {
		var out []string
		for _, p := range ps {
			out = append(out, p.Pointer+" "+p.Code)
		}
		return out
	}
	t.Run("a remote's rule that narrows is refused, every narrowing dimension named with the reason", func(t *testing.T) {
		ps := s.validateWhole(narrowing, "rpmish", repository.Remote, "/rule")
		if got, want := pointers(ps), []string{"/rule/packages dimension_not_supported", "/rule/versions dimension_not_supported"}; !slices.Equal(got, want) {
			t.Fatalf("%v, want %v", got, want)
		}
		for _, p := range ps {
			if !strings.Contains(p.Detail, reason) || !strings.Contains(p.Detail, "whole") {
				t.Errorf("the detail %q does not say that the repository is exposed whole and why", p.Detail)
			}
		}
	})
	t.Run("a range alone narrows too", func(t *testing.T) {
		in := ExposureRuleInput{Name: "r", Versions: VersionLists{Range: ptr(">=1.0.0")}}
		if got := pointers(s.validateWhole(in, "rpmish", repository.Remote, "")); !slices.Equal(got, []string{"/versions " + errs.CodeDimensionNotSupported}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("a remote's rule without narrowing is taken", func(t *testing.T) {
		in := ExposureRuleInput{Name: "r", Repository: "it/rpm-remote", Paths: PatternLists{Include: []string{"**"}}}
		if ps := s.validateWhole(in, "rpmish", repository.Remote, ""); len(ps) != 0 {
			t.Fatalf("%v", pointers(ps))
		}
	})
	t.Run("the local and the virtual class narrow", func(t *testing.T) {
		for _, c := range []repository.Class{repository.Local, repository.Virtual} {
			if ps := s.validateWhole(narrowing, "rpmish", c, ""); len(ps) != 0 {
				t.Fatalf("%s: %v", c, pointers(ps))
			}
		}
	})
	t.Run("the journal's replay holds a remote's narrowing state invalid", func(t *testing.T) {
		raw := mustJSON(stateOfRule(narrowing))
		r := exposureReplay{reg: reg}
		if st := r.journalState(raw, ExposureRule{Format: "rpmish", Class: repository.Remote, ExposureRuleInput: narrowing}); st.Valid {
			t.Fatal("a journaled rule that narrows a remote the format exposes whole is replayed as valid")
		}
		if st := r.journalState(raw, ExposureRule{Format: "rpmish", Class: repository.Local, ExposureRuleInput: narrowing}); !st.Valid {
			t.Fatal("the same rule on a local repository is not replayed as valid")
		}
	})
}

// TestR_EP_013_APathWithoutAPackageOfAFormatThatCutsItsDocumentsIsDecidedOnTheRepository: a format that cuts every document without a
// package to the endpoint's view (catalog.Exposure.Documents, Q-EP-115), as RPM cuts a root's metadata (formats/rpm.md Q-RPM-93), has
// such a path decided by the ceiling on the repository: an enabled rule of it exposes the path, whatever packages the rule names, and a
// repository without one hides it. A package's file is decided on its package and version as before, a format without the declaration
// hides a path without a package as before, and the grants still decide on the path, so a grant limited to packages reads no root's
// metadata on the endpoint as it reads none on another. In process, microseconds.
func TestR_EP_013_APathWithoutAPackageOfAFormatThatCutsItsDocumentsIsDecidedOnTheRepository(t *testing.T) {
	reg := catalog.NewRegistry()
	for _, id := range []catalog.ID{"rpmish", "apkish"} {
		reg.Register(catalog.Entry{
			Facts: catalog.Facts{
				ID: id, Classes: []catalog.Class{catalog.Local}, Layout: string(id),
				PatternSubject: catalog.SubjectName, PackageNames: true, NoPackageDocument: "a root's metadata list every package",
			},
			Names:        exactNames{},
			DocumentPath: noDocumentPath,
			Exposure:     catalog.Exposure{Exposable: true, Packages: true, Versions: true, Versioning: semverish{}, Documents: id == "rpmish"},
		})
	}
	f := newFixture().repo("rpm-local", "local", "rpmish", "").repo("rpm-other", "local", "rpmish", "").repo("apk-local", "local", "apkish", "")
	f.policy(policyDef{name: "all", selectors: []string{"rpm-local", "rpm-other", "apk-local"}, entries: map[string][]string{idBot: {"read"}}})
	f.policy(policyDef{name: "hello", selectors: []string{"rpm-local"}, pkgInc: []string{"quader-hello"}, entries: map[string][]string{idCarol: {"read"}}})
	hello := ruleDims{Packages: PatternLists{Include: []string{"quader-hello"}}, Versions: VersionLists{Range: ptr("<2.0.0")}}
	f.exposure(ruleDef{endpoint: "customers", name: "hello", repo: "rpm-local", dims: hello})
	f.exposure(ruleDef{endpoint: "customers", name: "hello", repo: "apk-local", dims: hello})
	e := newTestEngine(t, f, func(o *Options) {
		o.Formats = reg
		o.Ceiling = NewExposureCeiling(map[string]string{"default": ExposureModeAll, "customers": ExposureModeRules}, reg)
	})
	const repomd = "el10/x86_64/repodata/repomd.xml"
	pkg := func(repo, name, version string) Coordinate {
		c := read(repo, name, "el10/x86_64/"+name+"-"+version+"-1.noarch.rpm")
		c.Version = version
		return c
	}
	bot := onEP(botSub, "customers")
	n := 0
	runAuthzCases(t, e, []authzCase{
		{"a root's metadata of a repository with a rule are read", bot, read("rpm-local", "", repomd), Allow, ReasonAllowGrant, ""},
		{"a root's key is read", bot, read("rpm-local", "", "signing-key.asc"), Allow, ReasonAllowGrant, ""},
		{"a repository without a rule hides its metadata", bot, read("rpm-other", "", repomd), DenyHidden, ReasonExposure, Read},
		{"a package the rule exposes is read", bot, pkg("rpm-local", "quader-hello", "1.0.0"), Allow, ReasonAllowGrant, ""},
		{"a version outside the rule's range is hidden", bot, pkg("rpm-local", "quader-hello", "2.0.0"), DenyHidden, ReasonExposure, Read},
		{"a package the rule does not name is hidden", bot, pkg("rpm-local", "quader-tool", "1.0.0"), DenyHidden, ReasonExposure, Read},
		{"a format without the declaration hides a path without a package", bot, read("apk-local", "", "x86_64/APKINDEX.tar.gz"), DenyHidden, ReasonExposure, Read},
		{"a grant limited to packages reads no metadata on the endpoint", onEP(carolSub, "customers"), read("rpm-local", "", repomd), DenyHidden, ReasonNoGrant, Read},
		{"nor on the default endpoint", onEP(carolSub, "default"), read("rpm-local", "", repomd), DenyHidden, ReasonNoGrant, Read},
	}, &n)
	if n != 9 {
		t.Fatalf("%d cases ran", n)
	}
	t.Run("the explanation names the rule that exposes the metadata", func(t *testing.T) {
		x := e.Index()
		if rule, reason := e.o.Ceiling.(*ExposureCeiling).explainAt(x, "customers", read("rpm-local", "", repomd), Read); rule != "hello" || reason != ExposureExposed {
			t.Fatalf("rule %q, reason %q", rule, reason)
		}
	})
}

// TestR_EP_013_APathTheFormatAnswersForTheRepositoryIsDecidedOnTheRepository: a path without a package that the format declares an
// answer for the repository as a whole (catalog.Exposure.RepositoryPaths, Q-EP-118), as Go declares its relay's supported, latest and
// tiles (formats/go.md R-GO-014), is decided by the ceiling on the repository: an enabled rule of it exposes the path whatever packages
// the rule names, and a repository without one hides it. A lookup names its module and is decided on it, a path without a package the
// declaration does not name is hidden as before, and the grants still decide on the path, so a grant limited to packages reads no such
// path on any endpoint (formats/go.md H-4190). In process, microseconds.
func TestR_EP_013_APathTheFormatAnswersForTheRepositoryIsDecidedOnTheRepository(t *testing.T) {
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "goish", Classes: []catalog.Class{catalog.Remote}, Layout: "goish", PatternSubject: catalog.SubjectName, PackageNames: true,
		},
		Names:        exactNames{},
		DocumentPath: func(name string) (string, bool) { return name + "/@v/list", name != "" },
		Exposure: catalog.Exposure{
			Exposable: true, Packages: true, Versions: true, Versioning: semverish{},
			RepositoryPaths: func(p string) bool { return strings.HasPrefix(p, "sumdb/") && !strings.Contains(p, "/lookup/") },
		},
	})
	f := newFixture().repo("go-remote", "remote", "goish", "").repo("go-other", "remote", "goish", "")
	f.policy(policyDef{name: "all", selectors: []string{"go-remote", "go-other"}, entries: map[string][]string{idBot: {"read"}}})
	f.policy(policyDef{name: "lib", selectors: []string{"go-remote"}, pkgInc: []string{"example.com/lib"}, entries: map[string][]string{idCarol: {"read"}}})
	f.exposure(ruleDef{endpoint: "customers", name: "lib", repo: "go-remote", dims: ruleDims{Packages: PatternLists{Include: []string{"example.com/lib"}}}})
	e := newTestEngine(t, f, func(o *Options) {
		o.Formats = reg
		o.Ceiling = NewExposureCeiling(map[string]string{"default": ExposureModeAll, "customers": ExposureModeRules}, reg)
	})
	const supported, tile = "sumdb/sum.golang.org/supported", "sumdb/sum.golang.org/tile/8/0/000"
	lookup := func(module string) Coordinate {
		return read("go-remote", module, "sumdb/sum.golang.org/lookup/"+module+"@v1.0.0")
	}
	bot := onEP(botSub, "customers")
	n := 0
	runAuthzCases(t, e, []authzCase{
		{"supported of a repository with a rule is read", bot, read("go-remote", "", supported), Allow, ReasonAllowGrant, ""},
		{"a tile is read", bot, read("go-remote", "", tile), Allow, ReasonAllowGrant, ""},
		{"a repository without a rule hides it", bot, read("go-other", "", supported), DenyHidden, ReasonExposure, Read},
		{"a lookup of a module the rule exposes is read", bot, lookup("example.com/lib"), Allow, ReasonAllowGrant, ""},
		{"a lookup of a module the rule does not name is hidden", bot, lookup("example.com/tool"), DenyHidden, ReasonExposure, Read},
		{"a path without a package the format does not declare is hidden", bot, read("go-remote", "", "example.com/"), DenyHidden, ReasonExposure, Read},
		{"a grant limited to packages reads no such path on the endpoint", onEP(carolSub, "customers"), read("go-remote", "", supported), DenyHidden, ReasonNoGrant, Read},
		{"nor on the default endpoint", onEP(carolSub, "default"), read("go-remote", "", supported), DenyHidden, ReasonNoGrant, Read},
	}, &n)
	if n != 8 {
		t.Fatalf("%d cases ran", n)
	}
	t.Run("the explanation names the rule that exposes the path", func(t *testing.T) {
		if rule, reason := e.o.Ceiling.(*ExposureCeiling).explainAt(e.Index(), "customers", read("go-remote", "", tile), Read); rule != "lib" || reason != ExposureExposed {
			t.Fatalf("rule %q, reason %q", rule, reason)
		}
	})
}
