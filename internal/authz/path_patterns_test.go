package authz

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
)

// TestR_AUTHZ_005_AGrantsPathPatternsAreRefusedOverWhatItsWriterMayRead: the decision point answers, for a token scope's element and a
// CI inline grant, which path patterns cannot work on a repository their selectors cover: every pattern that restricts where the
// packages have no path (Q-AUTHZ-343), an upper-case letter over a format with lower-case paths (Q-AUTHZ-253), a pattern inside a
// package (Q-AUTHZ-255). Only a repository one of the readers may read counts (Q-AUTHZ-466): a hidden one is neither named nor
// refused, beside a readable one the readable one is named, and of several the first by qualified name, on every call. Unit, a
// fixture of eight repositories, milliseconds.
func TestR_AUTHZ_005_AGrantsPathPatternsAreRefusedOverWhatItsWriterMayRead(t *testing.T) {
	f := newFixture()
	for _, r := range []struct{ key, format string }{
		{"apt-a", "apt"},
		{"apt-b", "apt"},
		{"files", "generic"},
		{"npm-a", "npm"},
		{"npm-b", "npm"},
		{"nuget-a", "nuget"},
		{"nuget-b", "nuget"},
		{"nuget-c", "nuget"},
	} {
		f.repo(r.key, "local", r.format, "")
	}
	f.policy(policyDef{name: "all", selectors: []string{"@any"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "some", selectors: []string{"nuget-b", "nuget-c", "npm-b"}, entries: map[string][]string{idBob: {"read"}}})
	e := newTestEngine(t, f, func(o *Options) {
		o.Ceiling = NewExposureCeiling(map[string]string{"customers": ExposureModeRules}, testRegistry())
	})
	alice, bob, carol := userSub(idAlice, "alice"), userSub(idBob, "bob"), userSub(idCarol, "carol")
	narrowed := alice
	narrowed.Scope = &scope.Scope{Repositories: []scope.Grant{{Repositories: []string{inst("npm-a")}, Actions: []string{"read"}}}}
	onEndpoint := alice
	onEndpoint.Endpoint = "customers"
	all := []Subject{alice}
	everything := []string{"*/*"}

	for _, tc := range []struct {
		name             string
		readers          []Subject
		selectors        []string
		include, exclude []string
		want             []string // "<list>/<index> <repository>"
	}{
		// The lower-case formats (Q-AUTHZ-253).
		{"an upper-case exclude on a NuGet repository", all, []string{inst("nuget-a")}, nil, []string{"acme.open/**", "Acme.Secret/**"}, []string{"exclude/1 it/nuget-a"}},
		{"a selector by format", all, []string{"@any-local:nuget"}, nil, []string{"Acme.Secret/**"}, []string{"exclude/0 it/nuget-a"}},
		{"lower-case patterns", all, []string{inst("nuget-a")}, []string{"acme.secret/**"}, nil, nil},
		{"an upper-case pattern on an npm repository", all, []string{inst("npm-a")}, []string{"Acme/**"}, nil, nil},
		{"a template's letters are judged when it is rendered", all, []string{inst("nuget-a")}, []string{"{{Project}}/**"}, nil, nil},
		{"a literal upper-case letter beside a template", all, []string{inst("nuget-a")}, []string{"{{project}}/Lib/**"}, nil, []string{"include/0 it/nuget-a"}},
		// A pattern inside a package (Q-AUTHZ-255).
		{"a tarball on an npm repository", all, []string{inst("npm-a")}, []string{"open/**"}, []string{"hidden/-/hidden-2.0.0.tgz"}, []string{"exclude/0 it/npm-a"}},
		{"packages on an npm repository", all, []string{inst("npm-a")}, []string{"hidden", "@acme/**"}, nil, nil},
		{"a tarball's pattern on a format without packages", all, []string{inst("files")}, []string{"hidden/-/hidden-2.0.0.tgz"}, nil, nil},
		{
			"each pattern by its own rule, the letter case before the place", all,
			[]string{"*/n*"},
			[]string{"Acme/-/x.tgz", "acme/**"},
			[]string{"acme/-/x.tgz"},
			[]string{"include/0 it/nuget-a", "exclude/0 it/npm-a"},
		},
		// Packages without a path (Q-AUTHZ-343).
		{"an exclude on an APT repository", all, []string{inst("apt-a")}, nil, []string{"secret/**"}, []string{"exclude/0 it/apt-a"}},
		{"include and exclude, before any other rule", all, everything, []string{"Pool/**"}, []string{"x"}, []string{"include/0 it/apt-a", "exclude/0 it/apt-a"}},
		{"a template restricts whatever it renders to", all, []string{inst("apt-a")}, []string{"{{ project }}/**"}, nil, []string{"include/0 it/apt-a"}},
		{"an include of everything", all, []string{inst("apt-a")}, []string{"**"}, nil, nil},
		// Whose reads count (Q-AUTHZ-466).
		{"a hidden NuGet repository", []Subject{carol}, []string{inst("nuget-a")}, []string{"Acme/**"}, nil, nil},
		{"a hidden npm repository", []Subject{carol}, []string{inst("npm-a")}, []string{"x/-/x.tgz"}, nil, nil},
		{"a hidden APT repository", []Subject{bob}, []string{inst("apt-a")}, nil, []string{"secret/**"}, nil},
		{"a hidden repository beside a readable one", []Subject{bob}, everything, []string{"Acme/**"}, nil, []string{"include/0 it/nuget-b"}},
		{"either of two readers", []Subject{carol, bob}, everything, []string{"Acme/**"}, nil, []string{"include/0 it/nuget-b"}},
		{"a reader whose credential leaves the repository out", []Subject{narrowed}, everything, []string{"Acme/**"}, nil, nil},
		{"a reader on an endpoint, whose exposure does not count", []Subject{onEndpoint}, everything, []string{"Acme/**"}, nil, []string{"include/0 it/apt-a"}},
		{"nobody", nil, everything, []string{"Acme/**"}, nil, nil},
		{"a selector that does not parse", all, []string{"nuget-a", "it/{{ x }}"}, []string{"Acme/**"}, nil, nil},
	} {
		t.Run("R-AUTHZ-016 "+tc.name, func(t *testing.T) {
			for range 20 { // the index is a map: an answer that depended on its order would change between calls
				var got []string
				for _, p := range e.PathPatternProblems(t.Context(), tc.readers, instanceContext, tc.selectors, tc.include, tc.exclude) {
					got = append(got, p.List+"/"+strconv.Itoa(p.Index)+" "+p.Repo.String())
					if !strings.Contains(p.Detail, p.Repo.String()) || !strings.Contains(p.Detail, strconv.Quote(p.Pattern)) {
						t.Fatalf("the sentence names neither the pattern nor the repository: %+v", p)
					}
					if p.NoPackagePath != strings.HasPrefix(p.Repo.Key, "apt") {
						t.Fatalf("NoPackagePath of %+v", p)
					}
				}
				if !slices.Equal(got, tc.want) {
					t.Fatalf("problems %q, want %q", got, tc.want)
				}
			}
		})
	}
	t.Run("R-CI-013 a bare key is read in its project", func(t *testing.T) {
		if got := e.PathPatternProblems(t.Context(), all, projectContext("it"), []string{"nuget-c"}, []string{"Acme/**"}, nil); len(got) != 1 || got[0].Repo != qr("nuget-c") {
			t.Fatalf("problems %+v, want one on it/nuget-c", got)
		}
	})
}
