package cleanup

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// fakeFormats: npm with release lines, deb without, generic without versions.
type fakeFormats struct{}

func (fakeFormats) Known(f string) bool {
	return f == "npm" || f == "deb" || f == "generic" || f == "conan"
}
func (fakeFormats) Versioned(f string) bool { return f != "generic" }
func (fakeFormats) For(f string) Format {
	switch f {
	case "npm", "conan":
		return semverLines{}
	case "generic":
		return genericModules{}
	}
	return NoFormat{}
}

// genericModules reads modules in a repository whose document names a module layout (R-GENERIC-012).
type genericModules struct{ NoFormat }

func (genericModules) Modules(r repository.Repository) Modules {
	if strings.Contains(string(r.Config), `"moduleLayout":"maven"`) {
		return pathModules{}
	}
	return nil
}

func repo(class repository.Class, format string) repository.Repository {
	return repository.Repository{ID: "7", Name: qname.Repo{Project: "web", Key: "r"}, Class: class, Format: format}
}

// modulesRepo is a generic local repository whose module layout is maven.
func modulesRepo() repository.Repository {
	r := repo(repository.Local, "generic")
	r.Config = []byte(`{"generic":{"moduleLayout":"maven"}}`)
	return r
}

// fieldCodes are the pointers and codes of a validation's violations.
func fieldCodes(err error) string {
	e, ok := errs.As(err)
	if !ok {
		return ""
	}
	var out []string
	for _, f := range e.Fields {
		out = append(out, f.Pointer+"="+f.Rule())
	}
	if len(out) == 0 {
		return e.Code
	}
	return strings.Join(out, " ")
}

// TestR_STOR_037_ARuleIsValidatedInItsScope: the defaults of the plain path, the required condition, the schedule's bound, the ways of
// execution per lifetime, the conditions a format does not offer, the scope of an instance-wide rule, and the classes that have no
// rules. Unit, milliseconds, no data.
func TestR_STOR_037_ARuleIsValidatedInItsScope(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	cond := Spec{Conditions: Conditions{OlderThanDays: 90}}
	at := now.Add(48 * time.Hour)
	instance := Spec{Conditions: Conditions{OlderThanDays: 90}, Formats: []string{"npm"}, Repositories: &Repositories{Include: []string{"*/npm-*"}}}
	for _, c := range []struct {
		name string
		t    Target
		in   Input
		want string // "" valid; otherwise a substring of the violations
	}{
		{"the plain path: a one-time rule with a condition", Target{Repo: repo(repository.Local, "npm")}, Input{Key: "old", Lifetime: Once, Spec: cond}, ""},
		{"no condition", Target{Repo: repo(repository.Local, "npm")}, Input{Key: "old", Lifetime: Once}, "/spec/conditions=required"},
		{
			"a schedule more often than the minimum",
			Target{Repo: repo(repository.Local, "npm")},
			Input{Key: "old", Lifetime: Permanent, Schedule: "0 * * * *", Spec: cond},
			"/schedule=too_frequent",
		},
		{
			"a schedule of another dialect",
			Target{Repo: repo(repository.Local, "npm")},
			Input{Key: "old", Lifetime: Permanent, Schedule: "0 3 * * 7", Spec: cond},
			"/schedule=cron",
		},
		{"every six hours", Target{Repo: repo(repository.Local, "npm")}, Input{Key: "old", Lifetime: Permanent, Schedule: "0 */6 * * *", Spec: cond}, ""},
		{
			"days after marking belong to a permanent rule",
			Target{Repo: repo(repository.Local, "npm")},
			Input{Key: "old", Lifetime: Once, Spec: cond, Execute: Execute{Mode: ExecuteAfterDays, AfterDays: 7}},
			"/execute/mode=not_for_kind",
		},
		{
			"a time belongs to a one-time rule",
			Target{Repo: repo(repository.Local, "npm")},
			Input{Key: "old", Lifetime: Permanent, Schedule: "30 2 * * *", Spec: cond, Execute: Execute{Mode: ExecuteAt, At: &at}},
			"/execute/mode=not_for_kind",
		},
		{
			"release lines on a format without them",
			Target{Repo: repo(repository.Local, "deb")},
			Input{Key: "old", Lifetime: Once, Spec: Spec{Conditions: Conditions{NotInCurrentMajor: true}}},
			"/spec/conditions=not_for_kind",
		},
		{
			"release lines on a format with them",
			Target{Repo: repo(repository.Local, "npm")},
			Input{Key: "old", Lifetime: Once, Spec: Spec{Conditions: Conditions{OlderPatchOfOlderMinor: true}}},
			"",
		},
		{
			"keep the newest on files",
			Target{Repo: repo(repository.Local, "generic")},
			Input{Key: "old", Lifetime: Once, Spec: Spec{Conditions: Conditions{KeepNewest: 3}}},
			"/spec/conditions/keepNewest=not_for_kind",
		},
		{
			"keep the newest, release lines and versions in a repository read as modules (R-GENERIC-012)",
			Target{Repo: modulesRepo()},
			Input{Key: "old", Lifetime: Once, Spec: Spec{
				Conditions: Conditions{KeepNewest: 3, NotInCurrentMajor: true}, Versions: Patterns{Include: []string{"1.*"}},
				Paths: Patterns{Exclude: []string{"**/*.pom"}},
			}},
			"",
		},
		{
			"keep the newest in an instance-wide rule over generic repositories",
			Target{},
			Input{Key: "everywhere", Lifetime: Once, Spec: Spec{
				Conditions: Conditions{KeepNewest: 3}, Formats: []string{"generic"}, Repositories: &Repositories{Include: []string{"*/*"}},
			}},
			"/spec/conditions/keepNewest=not_for_kind",
		},
		{"a remote's cache (the owner's O2 b)", Target{Repo: repo(repository.Remote, "npm")}, Input{Key: "old", Lifetime: Once, Spec: cond}, ""},
		{"a virtual repository", Target{Repo: repo(repository.Virtual, "npm")}, Input{Key: "old", Lifetime: Once, Spec: cond}, "not_applicable"},
		{"an instance-wide rule", Target{}, Input{Key: "everywhere", Lifetime: Once, Spec: instance}, ""},
		{
			"an instance-wide rule without formats and repositories",
			Target{},
			Input{Key: "everywhere", Lifetime: Once, Spec: cond},
			"/spec/formats=required /spec/repositories/include=required",
		},
		{"a bare key in an instance context", Target{}, Input{Key: "everywhere", Lifetime: Once, Spec: Spec{
			Conditions: cond.Conditions,
			Formats:    []string{"npm"}, Repositories: &Repositories{Include: []string{"npm-ci"}},
		}}, "=pattern"},
		{"the reserved key", Target{}, Input{Key: ReservedKey, Lifetime: Once, Spec: instance}, "reserved_name"},
		{"the key of the unsaved rule's preview, instance-wide", Target{}, Input{Key: PreviewKey, Lifetime: Once, Spec: instance}, "reserved_name"},
		{"the key of the unsaved rule's preview, a repository's", Target{Repo: repo(repository.Local, "npm")}, Input{Key: PreviewKey, Lifetime: Once, Spec: cond}, "reserved_name"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := validate(c.in, c.t, fakeFormats{}, now, 6*time.Hour)
			got := fieldCodes(err)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("refused: %v %s", err, got)
			case c.want != "" && !strings.Contains(got, c.want):
				t.Fatalf("got %q, want %q", got, c.want)
			case c.want == "" && (out.Action != ActionSchedule || out.Execute.Mode != ExecuteButton || out.Enabled == nil || !*out.Enabled):
				t.Fatalf("the defaults: %+v", out)
			}
		})
	}
}

// TestR_STOR_037_ARemoteRuleWarns: a rule on a remote repository, and an instance-wide rule whose selectors may reach one, carry the
// warning remote_cache (the owner's answer to O2 of W-82); a rule on a local repository and one that names only local ones do not.
// Unit, milliseconds, no data.
func TestR_STOR_037_ARemoteRuleWarns(t *testing.T) {
	if w := Warnings(Rule{RepoID: 7}, repo(repository.Remote, "npm")); len(w) != 1 || w[0].Code != WarningRemoteCache {
		t.Fatalf("remote: %v", w)
	}
	if w := Warnings(Rule{RepoID: 7}, repo(repository.Local, "npm")); len(w) != 0 {
		t.Fatalf("local: %v", w)
	}
	inst := func(sel string) []Warning {
		return Warnings(Rule{Spec: Spec{Repositories: &Repositories{Include: []string{sel}}}}, repository.Repository{})
	}
	if len(inst("@any-local:npm")) != 0 || len(inst("@any-remote")) != 1 || len(inst("*/npm-*")) != 1 {
		t.Fatalf("instance-wide: %v %v %v", inst("@any-local:npm"), inst("@any-remote"), inst("*/npm-*"))
	}
}
