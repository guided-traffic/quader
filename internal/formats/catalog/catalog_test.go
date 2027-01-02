package catalog

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
)

// lower is a name rule that compares case-insensitively, as NuGet does.
type lower struct{}

func (lower) Normalize(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	return strings.ToLower(name), true
}

type rangeless struct{}

func (rangeless) ValidateRange(string) error        { return nil }
func (rangeless) Prerelease(string) (bool, bool)    { return false, true }
func (rangeless) InRange(version, expr string) bool { return version == expr }

// below are the facts of a remote format whose upstream test asks the file at a place a person names.
func below(file, value string) Facts {
	return Facts{
		ID: "belowfmt", Classes: []Class{Remote}, Layout: "x", PatternSubject: SubjectName, PackageNames: true, ProbeBelow: file, ProbeBelowValue: value,
	}
}

func valid(id string) Entry {
	return Entry{Facts: Facts{ID: ID(id), Classes: []Class{Local}, Layout: id, PatternSubject: SubjectPath}}
}

func TestR_REPO_003_RegisterRefusesAMalformedEntry(t *testing.T) {
	bad := map[string]Entry{
		"upper case":                 valid("Generic"),
		"one character":              valid("x"),
		"an API version":             valid("v1"),
		"no class":                   {Facts: Facts{ID: "nocls", Layout: "x", PatternSubject: SubjectPath}},
		"no layout":                  {Facts: Facts{ID: "nolay", Classes: []Class{Local}, PatternSubject: SubjectPath}},
		"no subject":                 {Facts: Facts{ID: "nosub", Classes: []Class{Local}, Layout: "x"}},
		"a class twice":              {Facts: Facts{ID: "twice", Classes: []Class{Local, Local}, Layout: "x", PatternSubject: SubjectPath}},
		"a class out of the set":     {Facts: Facts{ID: "oos", Classes: []Class{"mirror"}, Layout: "x", PatternSubject: SubjectPath}},
		"package names, no rule":     {Facts: Facts{ID: "norule", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectName, PackageNames: true}},
		"a rule, no package names":   {Facts: Facts{ID: "norule2", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath}, Names: lower{}},
		"versions, no versioning":    {Facts: Facts{ID: "nover", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath}, Exposure: Exposure{Exposable: true, Versions: true}},
		"dimensions, not exposable":  {Facts: Facts{ID: "nodim", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath}, Exposure: Exposure{Tags: true}},
		"whole class, not exposable": {Facts: Facts{ID: "nowhole", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath}, Exposure: Exposure{Whole: map[Class]string{Local: "r"}}},
		"documents, not exposable":   {Facts: Facts{ID: "nodocs", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath}, Exposure: Exposure{Documents: true}},
		"repository paths, not exposable": {
			Facts: Facts{ID: "norepopaths", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath}, Exposure: Exposure{RepositoryPaths: func(string) bool { return true }},
		},
		// R-AUTHZ-018: an ownership default needs package names and is enforce or off.
		"an ownership default without package names": {Facts: Facts{ID: "noown", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath, OwnershipDefault: OwnershipEnforce}},
		"a name fold without a key":                  {Facts: Facts{ID: "nokey", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectName, PackageNames: true}, Names: lower{}, Fold: &NameFold{}},
		"a name fold without a name rule":            {Facts: Facts{ID: "foldonly", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath}, Fold: &NameFold{Key: strings.ToLower}},
		"a name fold without the class local":        {Facts: Facts{ID: "foldremote", Classes: []Class{Remote}, Layout: "x", PatternSubject: SubjectName, PackageNames: true}, Names: lower{}, Fold: &NameFold{Key: strings.ToLower}},
		"an ownership default out of the set":        {Facts: Facts{ID: "badown", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectName, PackageNames: true, OwnershipDefault: "sometimes"}, Names: lower{}},
		// Q-DEB-76160: a probe at a place a person names is a relative path with one place holder, of a format with package names.
		"a probe below the URL without a place holder":  {Facts: below("dists/Release", ""), Names: lower{}},
		"a probe below the URL with two place holders":  {Facts: below("<folder>/<suite>/Release", ""), Names: lower{}},
		"a probe below the URL that starts at the host": {Facts: below("/dists/<suite>/Release", ""), Names: lower{}},
		"a place holder that is part of a segment":      {Facts: below("dists/v<suite>/Release", ""), Names: lower{}},
		"a rule of a place holder that is not anchored": {Facts: below("dists/<suite>/Release", "[a-z]+"), Names: lower{}},
		"a rule of a place holder without a template":   {Facts: below("", "^[a-z]+$"), Names: lower{}},
		"a probe below the URL without package names": {
			Facts: Facts{ID: "nofolder", Classes: []Class{Remote}, Layout: "x", PatternSubject: SubjectPath, ProbeBelow: "<folder>/index"},
		},
		"a probe's file with its signature within, without a detached one": {
			Facts: Facts{ID: "nosigned", Classes: []Class{Remote}, Layout: "x", PatternSubject: SubjectPath, ProbeSignedFile: "InRelease"},
		},
		"a probe's file with its signature within that is a path": {
			Facts:  Facts{ID: "signedpath", Classes: []Class{Remote}, Layout: "x", PatternSubject: SubjectPath, ProbeSignedFile: "a/InRelease"},
			Verify: func(ProbeAnswer, json.RawMessage) ProbeVerdict { return ProbeVerdict{} }, VerifyBodyBytes: 1, VerifySignatureSuffix: ".gpg",
		},
		// Q-HF-11: a default artifact limit is a remote's, of at least one byte.
		"a default artifact limit without the class remote": {Facts: Facts{ID: "nolim", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath, DefaultMaxArtifactBytes: new(int64(1))}},
		"a default artifact limit of no byte":               {Facts: Facts{ID: "zerolim", Classes: []Class{Remote}, Layout: "x", PatternSubject: SubjectPath, DefaultMaxArtifactBytes: new(int64(0))}},
		// R-REPO-044: pass-through is a remote's.
		"pass-through without the class remote": {Facts: Facts{ID: "nopass", Classes: []Class{Local, Virtual}, Layout: "x", PatternSubject: SubjectPath, PassThrough: true}},
		// R-REPO-048: the shadowing check runs for a format with package names and claims alone.
		"fixed versions without claims": {Facts: Facts{ID: "nofixed", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectName, PackageNames: true, VersionsFixed: true}, Names: lower{}},
		"a reason against pass-through without the class remote": {
			Facts: Facts{ID: "nowhy", Classes: []Class{Local, Virtual}, Layout: "x", PatternSubject: SubjectPath, NoPassThrough: "it reads its files back"},
		},
		"pass-through and a reason against it": {
			Facts: Facts{ID: "both", Classes: []Class{Remote}, Layout: "x", PatternSubject: SubjectPath, PassThrough: true, NoPassThrough: "it reads its files back"},
		},
		// Q-VSX-116: the decision point reads a version's number alone, so a rule without pre-releases would expose a flagged one.
		"versions exposed and a pre-release flag of the data": {
			Facts:    Facts{ID: "noflag", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectName, PackageNames: true, PrereleaseFlag: "a flag"},
			Names:    lower{},
			Exposure: Exposure{Exposable: true, Packages: true, Versions: true, Versioning: rangeless{}},
		},
	}
	for name, e := range bad {
		t.Run("R-REPO-003 Register panics on "+name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			NewRegistry().Register(e)
		})
	}
}

func TestR_REPO_003_TheRegistryServesTheFactsOnce(t *testing.T) {
	r := NewRegistry()
	r.Register(valid("probe-b"))
	r.Register(valid("probe-a"))
	t.Run("a duplicate ID panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		r.Register(valid("probe-a"))
	})
	t.Run("Lookup ignores blanks and finds the entry", func(t *testing.T) {
		if e, ok := r.Lookup(" probe-a "); !ok || e.ID != "probe-a" {
			t.Fatalf("Lookup = %+v, %v", e, ok)
		}
		if _, ok := r.Lookup("missing"); ok {
			t.Fatal("found a format that is not registered")
		}
	})
	t.Run("List is sorted by ID", func(t *testing.T) {
		got := r.List()
		if len(got) != 2 || got[0].ID != "probe-a" || got[1].ID != "probe-b" {
			t.Fatalf("List = %v", got)
		}
	})
	t.Run("Supports follows the class list", func(t *testing.T) {
		f := valid("x1").Facts
		if !f.Supports(Local) || f.Supports(Remote) || f.Supports(Virtual) {
			t.Fatal("Supports")
		}
	})
	t.Run("the registry keeps its own copy of the class list", func(t *testing.T) {
		classes := []Class{Local, Remote}
		e := valid("copied")
		e.Classes = classes
		r2 := NewRegistry()
		r2.Register(e)
		classes[0] = Virtual
		if got, _ := r2.Lookup("copied"); !slices.Equal(got.Classes, []Class{Local, Remote}) {
			t.Fatalf("classes = %v", got.Classes)
		}
	})
	t.Run("Or turns nil into the process registry", func(t *testing.T) {
		if Or(nil) != Default() || Or(r) != r {
			t.Fatal("Or")
		}
	})
}

func TestR_ARCH_010_NothingRegistersAfterFreeze(t *testing.T) {
	r := NewRegistry()
	r.Register(valid("early"))
	r.Freeze()
	defer func() {
		if recover() == nil {
			t.Fatal("registered after Freeze")
		}
	}()
	r.Register(valid("late"))
}

func TestR_ARCH_032_TheRegistryIsSafeForConcurrentUse(t *testing.T) {
	r := NewRegistry()
	var wg sync.WaitGroup
	for _, id := range []string{"con-a", "con-b", "con-c", "con-d"} {
		wg.Add(2)
		go func() { defer wg.Done(); r.Register(valid(id)) }()
		go func() { defer wg.Done(); r.List(); r.Lookup(id) }()
	}
	wg.Wait()
	if n := len(r.List()); n != 4 {
		t.Fatalf("%d formats, want 4", n)
	}
}

// TestR_AUTHZ_005_OneNameNormaliser is the rule the decision point, the
// repository model and the exposure rules share: a name and a pattern fold with
// the one function of the format, and a format without a rule folds nothing.
func TestR_AUTHZ_005_OneNameNormaliser(t *testing.T) {
	r := NewRegistry()
	files := valid("files")
	pkg := valid("pkgs")
	pkg.PackageNames, pkg.PatternSubject, pkg.Names = true, SubjectName, lower{}
	r.Register(files)
	r.Register(pkg)
	cases := []struct {
		name, format, in, want string
		ok                     bool
	}{
		{"a format with a rule folds a name", "pkgs", "Acme.Core", "acme.core", true},
		{"and folds a pattern with the same function", "pkgs", "Acme.*", "acme.*", true},
		{"and leaves the pattern characters unchanged", "pkgs", `[A-Z]?{A,B}!\*`, `[a-z]?{a,b}!\*`, true},
		{"it is idempotent", "pkgs", "acme.core", "acme.core", true},
		{"a string that is no name is reported", "pkgs", "", "", false},
		{"a format without a rule folds nothing", "files", "Acme.Core", "Acme.Core", true},
		{"a format the registry does not know folds nothing", "elsewhere", "Acme.Core", "Acme.Core", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := r.NormalizeName(c.format, c.in)
			if got != c.want || ok != c.ok {
				t.Fatalf("NormalizeName(%q, %q) = %q, %v; want %q, %v", c.format, c.in, got, ok, c.want, c.ok)
			}
			if again, _ := r.NormalizeName(c.format, got); c.ok && again != got {
				t.Fatalf("not idempotent: %q then %q", got, again)
			}
		})
	}
}

func TestR_EP_018_ExposureFactsFailClosed(t *testing.T) {
	r := NewRegistry()
	plain := valid("plain")
	exposed := valid("exposed")
	exposed.Exposure = Exposure{Exposable: true}
	versioned := valid("versioned")
	versioned.PackageNames, versioned.PatternSubject, versioned.Names = true, SubjectName, lower{}
	versioned.Exposure = Exposure{Exposable: true, Packages: true, Versions: true, Versioning: rangeless{}}
	r.Register(plain)
	r.Register(exposed)
	r.Register(versioned)
	if e, _ := r.Lookup("plain"); e.Exposure.Exposable {
		t.Fatal("the zero Exposure must not be exposable")
	}
	if e, _ := r.Lookup("exposed"); !e.Exposure.Exposable || e.Exposure.Versions {
		t.Fatalf("exposure = %+v", e.Exposure)
	}
	if e, _ := r.Lookup("versioned"); e.Exposure.Versioning == nil || !e.Exposure.Packages {
		t.Fatalf("exposure = %+v", e.Exposure)
	}
}

// The registry root is a fact of the registration (Q-OCI-4): at most one format is the root of a host, and its base path is
// the registry's.
func TestRegistryRootIsChecked(t *testing.T) {
	root := func(id string) Entry {
		e := valid(id)
		e.RegistryRoot, e.ProtocolBasePath = true, RegistryRootBasePath
		return e
	}
	t.Run("a registry root is accepted once", func(t *testing.T) {
		r := NewRegistry()
		r.Register(root("probe-root"))
		if e, ok := r.Lookup("probe-root"); !ok || !e.RegistryRoot {
			t.Fatalf("entry = %+v", e)
		}
		defer func() {
			if msg, _ := recover().(string); !strings.Contains(msg, "registry root") {
				t.Fatalf("panic = %q", msg)
			}
		}()
		r.Register(root("probe-root2"))
	})
	t.Run("the root has the base path of the registry", func(t *testing.T) {
		e := root("probe-badbase")
		e.ProtocolBasePath = "/api/probe-badbase/{project}/{key}/"
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		NewRegistry().Register(e)
	})
	t.Run("a format that is no root may have the base path of an API format", func(t *testing.T) {
		e := valid("probe-api")
		e.ProtocolBasePath = "/api/probe-api/{project}/{key}/"
		NewRegistry().Register(e)
	})
}

// remoteWith is a format with the remote class and the given presets.
func remoteWith(id string, presets ...UpstreamPreset) Entry {
	e := valid(id)
	e.Classes = []Class{Local, Remote}
	e.UpstreamPresets = presets
	return e
}

// withProbe gives the format a probe path of its own.
func withProbe(e Entry) Entry {
	e.ProbePath = "probe"
	return e
}

func preset(id, url string, def bool, hosts ...PresetHost) UpstreamPreset {
	return UpstreamPreset{ID: id, DisplayName: "Registry " + id, URL: url, Default: def, ExtraHosts: hosts}
}

func withContact(p UpstreamPreset) UpstreamPreset {
	p.AsksContact = true
	return p
}

// TestR_REPO_062_RegisterRefusesPresetsThatBreakTheRules: a format's upstream presets are refused at registration on a format
// without the remote class, without a default or with two, with an id or a URL twice, with an id out of its shape, without a
// name or a URL, with a host pattern twice in one preset, and with a probe path that is not relative to its URL; the test of a preset's
// URL asks the preset's probe path, also of a format without one (R-REPO-024, formats/maven.md Q-MVN-33, formats/debian.md Q-REPO-630).
func TestR_REPO_062_RegisterRefusesPresetsThatBreakTheRules(t *testing.T) {
	a := preset("alpha", "https://a.example.com/", true, PresetHost{Pattern: "auth.example.com", SendCredentials: true})
	b := preset("beta", "https://b.example.com/", false)
	local := valid("probe-local")
	local.UpstreamPresets = []UpstreamPreset{a}
	bad := map[string]Entry{
		"presets without the remote class": local,
		"no default":                       remoteWith("probe-nodef", preset("alpha", "https://a.example.com/", false), b),
		"two defaults":                     remoteWith("probe-twodef", a, preset("beta", "https://b.example.com/", true)),
		"an id twice":                      remoteWith("probe-idtwice", a, preset("alpha", "https://b.example.com/", false)),
		"a URL twice":                      remoteWith("probe-urltwice", a, preset("beta", "https://a.example.com/", false)),
		"an id out of its shape":           remoteWith("probe-badid", a, preset("Beta_1", "https://b.example.com/", false)),
		"no display name":                  remoteWith("probe-noname", a, UpstreamPreset{ID: "beta", URL: "https://b.example.com/"}),
		"no URL":                           remoteWith("probe-nourl", a, UpstreamPreset{ID: "beta", DisplayName: "Beta"}),
		"a host pattern twice": remoteWith("probe-hosttwice", preset("alpha", "https://a.example.com/", true,
			PresetHost{Pattern: "auth.example.com", SendCredentials: true}, PresetHost{Pattern: "auth.example.com"})),
		"a probe path below the root":       withProbe(remoteWith("probe-rootpath", a, UpstreamPreset{ID: "beta", DisplayName: "Beta", URL: "https://b.example.com/", ProbePath: "/x"})),
		"terms not over https":              remoteWith("probe-termshttp", a, withTerms(b, PresetTerms{URL: "http://t.example/", Note: TermsNoteAnaconda, Version: "2025-07-15"})),
		"terms with a note no screen words": remoteWith("probe-termsnote", a, withTerms(b, PresetTerms{URL: "https://t.example/", Note: "other", Version: "2025-07-15"})),
		"terms whose version is no date":    remoteWith("probe-termsver", a, withTerms(b, PresetTerms{URL: "https://t.example/", Note: TermsNoteAnaconda, Version: "v2"})),
		"two presets of one host, one with terms": remoteWith("probe-termshost", a,
			withTerms(b, PresetTerms{URL: "https://t.example/", Note: TermsNoteAnaconda, Version: "2025-07-15"}),
			preset("gamma", "https://b.example.com/other/", false)),
		"a pace below none":                          remoteWith("probe-paceneg", a, withPace(b, -1)),
		"a pace above a remote's":                    remoteWith("probe-pacemax", a, withPace(b, MaxUpstreamRequestsPerMinute+1)),
		"two presets of one host, one of a pace":     remoteWith("probe-pacehost", a, withPace(b, 20), preset("gamma", "https://b.example.com/other/", false)),
		"an anonymous ceiling below none":            remoteWith("probe-ceilneg", a, withCeiling(b, -1)),
		"a preset that asks for a contact over http": remoteWith("probe-askhttp", a, withContact(preset("beta", "http://b.example.com/", false))),
		"two presets of one host, one that asks for a contact": remoteWith("probe-askhost", a, withContact(b),
			preset("gamma", "https://b.example.com/other/", false)),
		"two presets of one host, one of an anonymous ceiling": remoteWith("probe-ceilhost", a, withCeiling(b, 20),
			preset("gamma", "https://b.example.com/other/", false)),
	}
	for name, e := range bad {
		t.Run("R-REPO-062 Register panics on "+name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			NewRegistry().Register(e)
		})
	}
	t.Run("R-REPO-062 the presets of a remote format are accepted and served in their order", func(t *testing.T) {
		r := NewRegistry()
		r.Register(remoteWith("probe-ok", b, a))
		e, _ := r.Lookup("probe-ok")
		if len(e.UpstreamPresets) != 2 || e.UpstreamPresets[0].ID != "beta" || e.UpstreamPresets[1].ID != "alpha" {
			t.Fatalf("presets = %+v", e.UpstreamPresets)
		}
		if d, ok := e.DefaultPreset(); !ok || d.ID != "alpha" {
			t.Errorf("default = %+v, %v", d, ok)
		}
		if p, ok := e.PresetFor("https://b.example.com/"); !ok || p.ID != "beta" {
			t.Errorf("preset for b = %+v, %v", p, ok)
		}
		if _, ok := e.PresetFor("https://c.example.com/"); ok {
			t.Error("a URL of no preset names one")
		}
	})
	t.Run("R-REPO-024 the test of a preset's URL asks the preset's probe path, any other URL the format's", func(t *testing.T) {
		e := withProbe(remoteWith("probe-path", a, UpstreamPreset{ID: "beta", DisplayName: "Beta", URL: "https://b.example.com/", ProbePath: "b/probe"}))
		NewRegistry().Register(e)
		for url, want := range map[string]string{"https://b.example.com/": "b/probe", "https://a.example.com/": "probe", "https://c.example.com/": "probe"} {
			if got := e.ProbePathFor(url); got != want {
				t.Errorf("the probe path of %s = %q, want %q", url, got, want)
			}
		}
	})
	t.Run("R-REPO-024 a preset of a format without a probe path asks its own, any other URL the URL itself", func(t *testing.T) {
		e := remoteWith("probe-nopath", a, UpstreamPreset{ID: "beta", DisplayName: "Beta", URL: "https://b.example.com/", ProbePath: "b/probe"})
		NewRegistry().Register(e)
		for url, want := range map[string]string{"https://b.example.com/": "b/probe", "https://a.example.com/": "", "https://c.example.com/": ""} {
			if got := e.ProbePathFor(url); got != want {
				t.Errorf("the probe path of %s = %q, want %q", url, got, want)
			}
		}
	})
	t.Run("R-REPO-062 a format without presets has no default", func(t *testing.T) {
		if _, ok := valid("probe-none").DefaultPreset(); ok {
			t.Error("a default without presets")
		}
	})
}

// TestR_REPO_062_APresetsIDIsARepositoryKeyOfTheProjectUpstream: a preset's id is the key of a repository of the project upstream
// (R-REPO-066, Q-REPO-387), so the registry refuses an id another registered format's preset has, an id that is no repository key,
// a reserved key, and settings the format's schema refuses for a remote repository.
func TestR_REPO_062_APresetsIDIsARepositoryKeyOfTheProjectUpstream(t *testing.T) {
	mustPanic := func(t *testing.T, r *Registry, e Entry) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		r.Register(e)
	}
	t.Run("an id another format's preset has is refused", func(t *testing.T) {
		r := NewRegistry()
		r.Register(remoteWith("probe-first", preset("shared", "https://a.example.com/", true)))
		mustPanic(t, r, remoteWith("probe-second", preset("shared", "https://b.example.com/", true)))
		if _, ok := r.Lookup("probe-second"); ok {
			t.Error("the refused format was registered")
		}
		r.Register(remoteWith("probe-third", preset("shared-too", "https://b.example.com/", true)))
	})
	t.Run("an id that is no repository key is refused", func(t *testing.T) {
		mustPanic(t, NewRegistry(), remoteWith("probe-short", preset("a", "https://a.example.com/", true)))
		mustPanic(t, NewRegistry(), remoteWith("probe-long", preset(strings.Repeat("a", 65), "https://a.example.com/", true)))
	})
	for _, id := range ReservedPresetIDs() {
		t.Run("the reserved id "+id+" is refused", func(t *testing.T) {
			mustPanic(t, NewRegistry(), remoteWith("probe-reserved", preset(id, "https://a.example.com/", true)))
		})
	}
	withSettings := func(id string, settings string) Entry {
		e := remoteWith(id, preset("alpha", "https://a.example.com/", true))
		e.SettingsSchema = []byte(testSchema)
		e.UpstreamPresets[0].Settings = []byte(settings)
		return e
	}
	t.Run("R-REPO-062 settings the format's schema refuses for a remote repository are refused", func(t *testing.T) {
		mustPanic(t, NewRegistry(), withSettings("probe-badset", `{"limit": 0}`))
		mustPanic(t, NewRegistry(), withSettings("probe-localset", `{"guard": true}`))
	})
	t.Run("R-REPO-062 settings that validate are kept with the preset, as a copy", func(t *testing.T) {
		r := NewRegistry()
		e := withSettings("probe-set", `{"limit": 3}`)
		r.Register(e)
		e.UpstreamPresets[0].Settings[1] = 'X'
		got, _ := r.Lookup("probe-set")
		if string(got.UpstreamPresets[0].Settings) != `{"limit": 3}` {
			t.Fatalf("settings = %s", got.UpstreamPresets[0].Settings)
		}
	})
	t.Run("settings in effect that are not stored are checked and kept the same way", func(t *testing.T) {
		withDefaults := func(id, settings, defaults string) Entry {
			e := withSettings(id, settings)
			e.UpstreamPresets[0].SettingDefaults = []byte(defaults)
			return e
		}
		mustPanic(t, NewRegistry(), withDefaults("probe-baddef", ``, `{"limit": 0}`))
		mustPanic(t, NewRegistry(), withDefaults("probe-bothdef", `{"limit": 3}`, `{"limit": 4}`))
		r := NewRegistry()
		e := withDefaults("probe-def", ``, `{"limit": 4}`)
		r.Register(e)
		e.UpstreamPresets[0].SettingDefaults[1] = 'X'
		if got, _ := r.Lookup("probe-def"); string(got.UpstreamPresets[0].SettingDefaults) != `{"limit": 4}` {
			t.Fatalf("setting defaults = %s", got.UpstreamPresets[0].SettingDefaults)
		}
	})
}

// TestR_REPO_062_ASettingsDefaultListIsThePresetsElseTheSchemas: the list in effect for a remote that sets none is the one of the preset
// at its address, else the schema's default, else none (formats/alpine.md Q-APK-108070). Microseconds, no data.
func TestR_REPO_062_ASettingsDefaultListIsThePresetsElseTheSchemas(t *testing.T) {
	f := Facts{
		SettingsSchema: []byte(`{"properties":{"list":{"default":["s"]},"plain":{}}}`),
		UpstreamPresets: []UpstreamPreset{
			{URL: "https://a.example.com/"}, {URL: "https://b.example.com/", SettingDefaults: []byte(`{"list":["p","q"]}`)},
		},
	}
	for _, c := range []struct {
		member, url string
		want        []string
	}{
		{"list", "https://b.example.com/", []string{"p", "q"}},
		{"list", "https://a.example.com/", []string{"s"}},
		{"list", "https://c.example.com/", []string{"s"}},
		{"plain", "https://b.example.com/", nil},
		{"none", "https://b.example.com/", nil},
	} {
		if got := f.DefaultList(c.member, func(preset string) bool { return preset == c.url }); !slices.Equal(got, c.want) {
			t.Errorf("%s at %s: %q, want %q", c.member, c.url, got, c.want)
		}
	}
}

// withPace is p with the pace of its upstream (R-REPO-3270).
func withPace(p UpstreamPreset, perMinute int) UpstreamPreset {
	p.UpstreamRequestsPerMinute = perMinute
	return p
}

// withCeiling is p with the anonymous ceiling a remote of it starts with (R-LIM-015).
func withCeiling(p UpstreamPreset, perHour int) UpstreamPreset {
	p.AnonymousRequestsPerHour = perHour
	return p
}

// withTerms is p with its provider's terms.
func withTerms(p UpstreamPreset, t PresetTerms) UpstreamPreset {
	p.Terms = &t
	return p
}
