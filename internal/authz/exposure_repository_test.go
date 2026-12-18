package authz

import (
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_EP_013_ARepositorysExposureDecidesAsTheDecisionPoint: the exposure of one repository on one endpoint without an index
// (RepositoryExposure, which the format contract's kit decides with, Q-ARCH-1359) refuses exactly the coordinates the decision point's
// ceiling refuses on the same rules compiled into the index, with the same error, and its view answers as the index's view: a path
// without a package of a format that cuts its documents (Q-EP-115), of one that declares it an answer for the repository (Q-EP-118) and
// of one that does neither, a version of a format without the versions dimension (Q-EP-117), path patterns, a version's range and
// pre-release, a tag, a disabled rule, a write and a coordinate without actions. A rule the API refuses is refused with its problems.
// In process, microseconds.
func TestR_EP_013_ARepositorysExposureDecidesAsTheDecisionPoint(t *testing.T) {
	reg := testRegistry()
	// rpmish cuts its documents; apkish has package names alone, a format without the versions dimension (Q-EP-117); goish declares its relay's paths the repository's.
	for id, x := range map[catalog.ID]catalog.Exposure{
		"rpmish": {
			Exposable: true, Packages: true, Versions: true, Versioning: semverish{}, Documents: true,
			Whole: map[catalog.Class]string{catalog.Remote: "its metadata are its upstream's"},
		},
		"apkish": {Exposable: true, Packages: true},
		"goish":  {Exposable: true, Packages: true, Versions: true, Versioning: semverish{}, RepositoryPaths: func(p string) bool { return strings.HasPrefix(p, "sumdb/") }},
	} {
		reg.Register(catalog.Entry{
			Facts: catalog.Facts{
				ID: id, Classes: []catalog.Class{catalog.Local, catalog.Remote}, Layout: string(id),
				PatternSubject: catalog.SubjectName, PackageNames: true, NoPackageDocument: "a root's metadata list every package",
			},
			Names:        exactNames{},
			DocumentPath: noDocumentPath,
			Exposure:     x,
		})
	}
	rules := map[string][]ExposureRuleInput{
		"rpm-local": {{Name: "hello", Enabled: true, Packages: PatternLists{Include: []string{"quader-hello"}}, Versions: VersionLists{Range: ptr("<2.0.0")}}},
		"apk-local": {{Name: "hello", Enabled: true, Packages: PatternLists{Include: []string{"quader-hello"}}}},
		"go-local":  {{Name: "lib", Enabled: true, Packages: PatternLists{Include: []string{"example.com/lib"}}}},
		"npm-local": {
			{
				Name: "sdk", Enabled: true, Packages: PatternLists{Include: []string{"@acme/*"}, Exclude: []string{"@acme/internal"}},
				Paths: PatternLists{Exclude: []string{"@acme/secret"}}, Versions: VersionLists{Exclude: []string{"2.0.1"}, Range: ptr(">=2.0.0")},
				Tags: PatternLists{Include: []string{"latest"}},
			},
			{Name: "off", Packages: PatternLists{Include: []string{"@other/*"}}, Prereleases: true},
		},
		"files": {{Name: "releases", Enabled: true, Paths: PatternLists{Include: []string{"releases/**"}}}},
	}
	formatOf := map[string]string{"rpm-local": "rpmish", "apk-local": "apkish", "go-local": "goish", "npm-local": "npm", "files": "generic"}
	f := newFixture()
	for _, key := range []string{"rpm-local", "apk-local", "go-local", "npm-local", "files"} {
		f.repo(key, "local", formatOf[key], "")
	}
	f.policy(policyDef{name: "all", selectors: []string{"@any"}, entries: map[string][]string{idBot: {"read"}}})
	for key, rs := range rules {
		for _, in := range rs {
			f.exposure(ruleDef{endpoint: "customers", name: in.Name, repo: key, disabled: !in.Enabled, dims: dimsOf(normInput(in))})
		}
	}
	cl := NewExposureCeiling(map[string]string{"default": ExposureModeAll, "customers": ExposureModeRules}, reg)
	e := newTestEngine(t, f, func(o *Options) { o.Formats, o.Ceiling = reg, cl })
	x := map[string]*RepositoryExposure{}
	for key, rs := range rules {
		re, err := NewRepositoryExposure(reg, ExposedRepository{Name: qr(key), Class: repository.Local, Format: formatOf[key]}, rs)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		x[key] = re
	}
	at := func(repo, pkg, version, path string, actions ...Action) Coordinate {
		return Coordinate{Repository: qr(repo), Package: pkg, Version: version, Path: path, Kind: KindArtifact, Actions: actions}
	}
	refused := 0
	for _, c := range []Coordinate{
		at("rpm-local", "", "", "el10/x86_64/repodata/repomd.xml", Read),
		at("rpm-local", "quader-hello", "1.0.0", "el10/x86_64/quader-hello-1.0.0-1.noarch.rpm", Read),
		at("rpm-local", "quader-hello", "2.0.0", "el10/x86_64/quader-hello-2.0.0-1.noarch.rpm", Read),
		at("rpm-local", "quader-tool", "1.0.0", "el10/x86_64/quader-tool-1.0.0-1.noarch.rpm", Read),
		at("rpm-local", "quader-hello", "1.0.0", "el10/x86_64/quader-hello-1.0.0-1.noarch.rpm", Deploy),
		at("rpm-local", "", "", "el10/x86_64/repodata/repomd.xml", Read, Deploy),
		at("rpm-local", "", "", "el10/x86_64/repodata/repomd.xml"),
		at("apk-local", "", "", "v3.25/main/x86_64/APKINDEX.tar.gz", Read),
		at("apk-local", "quader-hello", "1.0.0", "v3.25/main/x86_64/quader-hello-1.0.0.apk", Read),
		at("apk-local", "quader-hello", "2.0_rc1", "v3.25/main/x86_64/quader-hello-2.0_rc1.apk", Read),
		at("apk-local", "quader-tool", "1.0.0", "v3.25/main/x86_64/quader-tool-1.0.0.apk", Read),
		at("go-local", "", "", "sumdb/sum.golang.org/supported", Read),
		at("go-local", "", "", "sumdb/sum.golang.org/tile/8/0/000", Read),
		at("go-local", "example.com/lib", "", "sumdb/sum.golang.org/lookup/example.com/lib@v1.0.0", Read),
		at("go-local", "example.com/tool", "", "sumdb/sum.golang.org/lookup/example.com/tool@v1.0.0", Read),
		at("go-local", "", "", "example.com/", Read),
		at("npm-local", "@acme/sdk", "", "@acme/sdk", Read),
		at("npm-local", "@acme/sdk", "2.1.0", "@acme/sdk/-/sdk-2.1.0.tgz", Read),
		at("npm-local", "@acme/sdk", "2.0.1", "@acme/sdk/-/sdk-2.0.1.tgz", Read),
		at("npm-local", "@acme/sdk", "1.9.0", "@acme/sdk/-/sdk-1.9.0.tgz", Read),
		at("npm-local", "@acme/sdk", "2.2.0-rc.1", "@acme/sdk/-/sdk-2.2.0-rc.1.tgz", Read),
		at("npm-local", "@acme/internal", "", "@acme/internal", Read),
		at("npm-local", "@acme/secret", "", "@acme/secret", Read),
		at("npm-local", "@other/lib", "", "@other/lib", Read),
		at("npm-local", "", "", "@acme/", Read),
		at("npm-local", "", "", "", Read),
		at("files", "", "", "releases/1.0/app.zip", Read),
		at("files", "", "", "internal/x.bin", Read),
	} {
		name := fmt.Sprintf("%s %s %s %s %v", c.Repository.Key, c.Package, c.Version, c.Path, c.Actions)
		d := e.Decide(t.Context(), onEP(botSub, "customers"), c)
		want := d.Reason == ReasonExposure || d.Reason == ReasonEndpointReadOnly
		got := x[c.Repository.Key].Refusal(c)
		switch {
		case (got != nil) != want:
			t.Errorf("%s: the kit's exposure refuses %v, the decision point decides %+v", name, got, d)
		case want:
			refused++
			gp, _ := errs.ProblemOf(got, "/x", "r")
			dp, _ := errs.ProblemOf(d.Err(), "/x", "r")
			if fmt.Sprint(gp) != fmt.Sprint(dp) {
				t.Errorf("%s: the kit's refusal %+v, the decision point's %+v", name, gp, dp)
			}
		}
	}
	if refused < 10 {
		t.Fatalf("%d coordinates were refused: the table holds too little", refused)
	}
	t.Run("the views answer alike", func(t *testing.T) {
		idx := e.Index()
		for key, re := range x {
			iv, kv := cl.View(idx, "customers", qr(key)), re.View()
			for _, pkg := range []string{"@acme/sdk", "@acme/internal", "@acme/secret", "@other/lib", "quader-hello", "quader-tool"} {
				if iv.Package(pkg) != kv.Package(pkg) {
					t.Errorf("%s: Package(%s) index %v, kit %v", key, pkg, iv.Package(pkg), kv.Package(pkg))
				}
				for _, v := range []string{"1.0.0", "2.0.1", "2.1.0", "2.2.0-rc.1"} {
					if iv.Version(pkg, v) != kv.Version(pkg, v) || iv.Tag(pkg, "latest", v) != kv.Tag(pkg, "latest", v) || iv.Tag(pkg, "next", v) != kv.Tag(pkg, "next", v) {
						t.Errorf("%s: %s %s is decided otherwise by the kit's view", key, pkg, v)
					}
				}
			}
		}
	})
	t.Run("a rule the API refuses is refused", func(t *testing.T) {
		for _, c := range []struct {
			name  string
			repo  ExposedRepository
			rules []ExposureRuleInput
			want  string
		}{
			{
				"a narrowing rule on a class the format exposes whole",
				ExposedRepository{Name: qr("rpm-remote"), Class: repository.Remote, Format: "rpmish"},
				[]ExposureRuleInput{{Name: "r", Enabled: true, Packages: PatternLists{Include: []string{"quader-*"}}}},
				"/packages dimension_not_supported",
			},
			{
				"pre-releases of a format without versions",
				ExposedRepository{Name: qr("files"), Class: repository.Local, Format: "generic"},
				[]ExposureRuleInput{{Name: "r", Enabled: true, Prereleases: true}},
				"/prereleases dimension_not_supported",
			},
			{
				"a name the API does not take",
				ExposedRepository{Name: qr("files"), Class: repository.Local, Format: "generic"},
				[]ExposureRuleInput{{Name: "Rule One", Enabled: true}},
				"/name pattern",
			},
			{
				"another repository",
				ExposedRepository{Name: qr("files"), Class: repository.Local, Format: "generic"},
				[]ExposureRuleInput{{Name: "r", Repository: "it/other"}},
				"names the repository",
			},
			{
				"a name twice",
				ExposedRepository{Name: qr("files"), Class: repository.Local, Format: "generic"},
				[]ExposureRuleInput{{Name: "r"}, {Name: "r"}},
				"named twice",
			},
		} {
			if _, err := NewRepositoryExposure(reg, c.repo, c.rules); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: %v, want an error naming %q", c.name, err, c.want)
			}
		}
	})
}
