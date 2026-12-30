package requests

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// stubLookup is the catalogue as the requests see it: a guard that withholds the names given, and an upstream that has the subjects
// given ("name" or "name@version"). An upstream lookup while upstream is false fails the test.
type stubLookup struct {
	t        *testing.T
	withheld []string
	has      []string
	upstream bool
	asked    []string
}

func (s *stubLookup) Withholds(_ context.Context, _ int64, name string) (bool, error) {
	for _, w := range s.withheld {
		if name == w || strings.HasPrefix(name, w+"/") {
			return true, nil
		}
	}
	return false, nil
}

func (s *stubLookup) Exists(_ context.Context, _ int64, name, version string) (bool, error) {
	subject := name
	if version != "" {
		subject += "@" + version
	}
	if !s.upstream {
		s.t.Errorf("the upstream was asked for %s", subject)
	}
	s.asked = append(s.asked, subject)
	for _, h := range s.has {
		if h == subject {
			return true, nil
		}
	}
	return false, nil
}

// plainVersions takes any text as a version, as it stands.
type plainVersions struct{}

func (plainVersions) Canonical(v string) (string, bool) { return v, v != "" }

// npmLike is a registry of one format, npm, whose versions are any text and whose names are as written.
func npmLike() *catalog.Registry {
	cat := catalog.NewRegistry()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npm", Classes: []catalog.Class{catalog.Local}, Layout: "plain", ProtocolBasePath: "/api/npm/{project}/{key}/",
		PatternSubject: catalog.SubjectPath,
	}, VersionCanon: plainVersions{}})
	return cat
}

func remoteWith(t *testing.T, mode rc.Mode, list ...rules.Rule) Target {
	t.Helper()
	base := repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "npm-remote"}, Class: repository.Remote, Format: "npm"}
	repo, err := repository.WithRules(base, mode, list, repository.DeliveryCanon(nil, "npm"))
	if err != nil {
		t.Fatal(err)
	}
	return Target{Repo: repo}
}

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

// TestR_CUR_015_AnAskTellsTheAskerNoMoreOfTheUpstreamThanALookup: in mode onlyAllowed a reader's ask of any well-formed name the rules do
// not deliver is accepted without a word to the upstream, whether the upstream has it or not, and a name the search guard withholds is
// marked so that its examination does not start; in mode allExceptBlocked a withheld name is not asked either, and any other subject is
// checked at the upstream as the reader's own lookup would be (404 catalogue_not_found). A delivered subject is refused before any of it
// (Q-CUR-282). A stub catalogue in process; microseconds, no data.
func TestR_CUR_015_AnAskTellsTheAskerNoMoreOfTheUpstreamThanALookup(t *testing.T) {
	ctx := context.Background()
	reader := Caller{PrincipalID: "0194c3a0-0000-7000-8000-000000000001"}
	only := remoteWith(t, rc.OnlyAllowed,
		rules.Rule{Kind: rc.KindPackage, Name: "left-pad", Effect: rc.Allow},
		rules.Rule{Kind: rc.KindPackage, Name: "@acme/secret", Effect: rc.Block})
	all := remoteWith(t, rc.AllExceptBlocked,
		rules.Rule{Kind: rc.KindPackage, Name: "@acme/secret", Effect: rc.Block},
		rules.Rule{Kind: rc.KindVersion, Name: "lodash", Version: "4.17.20", Effect: rc.Block},
		rules.Rule{Kind: rc.KindVersion, Name: "lodash", Version: "9.9.9", Effect: rc.Block})

	cases := []struct {
		name     string
		target   Target
		in       AskInput
		upstream bool
		want     Subject
		code     string
	}{
		{"onlyAllowed: a name the upstream has", only, AskInput{Name: "express"}, false, Subject{Name: "express"}, ""},
		{
			"onlyAllowed: a name the upstream lacks", only,
			AskInput{Name: "no-such-package", Version: "1.0.0"},
			false,
			Subject{Name: "no-such-package", Version: "1.0.0"},
			"",
		},
		{"onlyAllowed: a blocked name", only, AskInput{Name: "@acme/secret"}, false, Subject{Name: "@acme/secret", Withheld: true}, ""},
		{"onlyAllowed: a delivered name", only, AskInput{Name: "left-pad"}, false, Subject{}, errs.CodeAlreadyDelivered},
		{"allExceptBlocked: a blocked name", all, AskInput{Name: "@acme/secret"}, false, Subject{Name: "@acme/secret", Withheld: true}, ""},
		{
			"allExceptBlocked: a blocked version the upstream has", all,
			AskInput{Name: "lodash", Version: "4.17.20"},
			true,
			Subject{Name: "lodash", Version: "4.17.20"},
			"",
		},
		{
			"allExceptBlocked: a blocked version the upstream lacks", all,
			AskInput{Name: "lodash", Version: "9.9.9"},
			true,
			Subject{},
			errs.CodeCatalogueNotFound,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := &stubLookup{t: t, withheld: []string{"@acme/secret"}, has: []string{"express", "lodash@4.17.20"}, upstream: c.upstream}
			s := &Service{o: Options{Lookup: l, Catalog: npmLike()}}
			c.in.Reads = func(name, version string) error {
				if want := (Subject{Name: c.in.Name, Version: c.in.Version}); (Subject{Name: name, Version: version}) != want {
					t.Errorf("the read of %q %q is decided, want %q %q", name, version, want.Name, want.Version)
				}
				return nil
			}
			got, err := s.Check(ctx, c.target, reader, c.in)
			if codeOf(err) != c.code || (c.code == "" && err != nil) {
				t.Fatalf("Check = %+v, %v; want the code %q", got, err, c.code)
			}
			if got != c.want {
				t.Errorf("Check = %+v, want %+v", got, c.want)
			}
			if c.upstream && len(l.asked) != 1 {
				t.Errorf("the upstream was asked %q, want once", l.asked)
			}
		})
	}
}

// TestR_CUR_015_AnAskNeedsReadOfWhatItAsksFor: who may not read the artifact asked for gets that refusal, before the rules, the search
// guard and the upstream are asked, so a delivered name, a blocked version and a guarded name answer alike; an ask without the decision
// is an error of the program (Q-CUR-36950). A stub catalogue in process; microseconds, no data.
func TestR_CUR_015_AnAskNeedsReadOfWhatItAsksFor(t *testing.T) {
	ctx := context.Background()
	reader := Caller{PrincipalID: "0194c3a0-0000-7000-8000-000000000001"}
	all := remoteWith(t, rc.AllExceptBlocked, rules.Rule{Kind: rc.KindVersion, Name: "lodash", Version: "4.17.20", Effect: rc.Block})
	only := remoteWith(t, rc.OnlyAllowed, rules.Rule{Kind: rc.KindPackage, Name: "left-pad", Effect: rc.Allow})
	refusal := errs.E(errs.NotFound, errs.CodeNotFound, "not found")
	for _, c := range []struct {
		name   string
		target Target
		in     AskInput
	}{
		{"a blocked version", all, AskInput{Name: "lodash", Version: "4.17.20"}},
		{"a delivered name", only, AskInput{Name: "left-pad"}},
		{"a guarded name", only, AskInput{Name: "@acme/secret"}},
		{"a name of no rule", only, AskInput{Name: "express"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := &stubLookup{t: t, withheld: []string{"@acme/secret"}, has: []string{"lodash@4.17.20"}}
			s := &Service{o: Options{Lookup: l, Catalog: npmLike()}}
			c.in.Reads = func(string, string) error { return refusal }
			if got, err := s.Check(ctx, c.target, reader, c.in); !errors.Is(err, refusal) || got != (Subject{}) {
				t.Errorf("Check = %+v, %v; want the refusal of the read", got, err)
			}
			c.in.Reads = nil
			if got, err := s.Check(ctx, c.target, reader, c.in); err == nil || codeOf(err) != "" || got != (Subject{}) {
				t.Errorf("Check without the decision = %+v, %v; want an error of the program", got, err)
			}
		})
	}
}

// TestR_CUR_015_AnAllowOfASubjectTheUpstreamLacksAllowsNothing: an allow looks the subject up at the upstream unless its examination
// stored a version (an allow as a package looks the package up), and a subject the upstream lacks answers 404 catalogue_not_found
// saying that nothing was allowed (Q-CUR-282). A stub catalogue in process; microseconds, no data.
func TestR_CUR_015_AnAllowOfASubjectTheUpstreamLacksAllowsNothing(t *testing.T) {
	v := "1.0.0"
	open := Entry{ID: "e", Name: "typo-pkg", Version: &v, State: rc.RequestOpen}
	for _, c := range []struct {
		name     string
		e        Entry
		examined bool
		want     bool
	}{
		{"an open entry nothing examined", open, false, true},
		{"an open entry whose examination stored a version", open, true, false},
		{"an entry allowed already", Entry{ID: "e", Name: "x", State: rc.RequestAllowed}, false, false},
		{"no entry", Entry{}, false, false},
	} {
		if got := needsLookup(c.e, c.examined); got != c.want {
			t.Errorf("%s: needsLookup = %v, want %v", c.name, got, c.want)
		}
	}
	l := &stubLookup{t: t, has: []string{"typo-pkg"}, upstream: true}
	s := &Service{o: Options{Lookup: l}}
	tgt := remoteWith(t, rc.OnlyAllowed)
	err := s.upstreamHas(context.Background(), tgt, "typo-pkg", "1.0.0", "Nothing was allowed.")
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeCatalogueNotFound || !strings.Contains(e.Detail, "has no typo-pkg 1.0.0. Nothing was allowed.") {
		t.Errorf("an allow of a version the upstream lacks: %v", err)
	}
	if err := s.upstreamHas(context.Background(), tgt, "typo-pkg", "", "Nothing was allowed."); err != nil {
		t.Errorf("an allow as the package the upstream has: %v", err)
	}
}
