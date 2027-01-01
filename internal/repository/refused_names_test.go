package repository

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

// TestR_REPO_023_TheRefusedNamesAreWhatTheRemoteRefuses: the names stated for a listing's statement are those RemoteRefused refuses, name by
// name: of claims of every form and more than one expression holds, of members claims, of both spellings of an official image, and
// through a virtual repository whose pin rules, the most specific of either spelling first, lead names to the remote, through a nested one
// where its own rule hands the name down. The names and beginnings a statement
// looks for cover every refused name. Unit, milliseconds.
func TestR_REPO_023_TheRefusedNamesAreWhatTheRemoteRefuses(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("team", Local, "npm")
	remote := f.repo("remote", Remote, "npm")
	inner := f.virtual("inner", "npm", []string{"remote"}, []PinRule{{Packages: []string{"nested"}, Members: []string{"remote"}}})
	outer := f.virtual("outer", "npm", []string{"team", "inner"}, nil)
	handing := f.virtual("handing", "npm", []string{"team", "inner"}, []PinRule{{Packages: []string{"nested", "a.b"}, Members: []string{"inner"}}})
	// The outer rule names the remote, the nested one takes the name from it: the routing leaves the remote out, and neither form refuses.
	f.virtual("shut", "npm", []string{"team", "remote"}, []PinRule{{Packages: []string{"corp-**"}, Members: []string{"team"}}})
	apart := f.virtual("apart", "npm", []string{"shut"}, []PinRule{{Packages: []string{"corp-**"}, Members: []string{"remote"}}})
	pins := f.virtual("pins", "npm", []string{"team", "remote"}, []PinRule{
		{Packages: []string{"@acme/*", "@acme/secret-shown"}, Members: []string{"remote"}},
		{Packages: []string{"@acme/secret-*", "@acme/closed"}, Members: []string{"team"}},
	})
	hub := f.twoSpellings(remote)
	hubPins := f.virtual("hub-pins", "npm", []string{"team", "remote"}, []PinRule{
		{Packages: []string{"alpine", "tool-*", "library/**", "deep**", "quay"}, Members: []string{"remote"}},
		{Packages: []string{"library/tool-*", "library/tool-ab*", "library/busy*", "tool-x*", "*", "de**", "library/quay"}, Members: []string{"team"}},
	})
	for _, p := range []string{"@acme/*", "corp-**", "nested", "a.b", "library/alpine", "busy*", "tool-*", "deep**", "quay"} {
		f.claim("team", p, ScopeGlobal)
	}
	f.claim("team", "ours", ScopeMembers)
	for i := range patternsPerFactor {
		f.claim("team", fmt.Sprintf("many-%d", i), ScopeGlobal)
	}
	rt, idx := &Routing{cat: f.cat}, buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	names := []string{
		"@acme/x", "@acme/closed", "@acme/secret-1", "@acme/secret-shown", "@acmex", "corp-a", "corp-", "corp", "nested", "a.b", "axb", "ours",
		"alpine", "library/alpine", "busybox", "library/busybox", "library/nginx", "nginx", "many-0", "many-199", "many-200", "left-pad",
		"tool-a", "library/tool-a", "tool-x1", "library/tool-x1", "tool-ab1", "library/tool-ab1", "deep-1", "library/deep-1", "deep/x", "library/deep/x", "quay", "library/quay",
	}
	for _, c := range []struct {
		name    string
		remote  Repository
		through []Repository
		// expressions per expression of claims; served are names of the case that are not refused.
		factors int
		served  []string
	}{
		{"addressed directly", remote, nil, 1, nil},
		{"through pin rules", remote, []Repository{pins}, 1, []string{"@acme/x"}},
		{"through a nested repository's pin rule, which the repository above it does not follow", remote, []Repository{outer}, 1, nil},
		{"through a rule that hands a name to the nested repository, whose rule names the remote", remote, []Repository{handing}, 2, []string{"nested"}},
		{"through a rule that names the remote, which the nested repository's rule takes the name from", remote, []Repository{apart}, 2, []string{"corp-a"}},
		{"through nested repositories and a direct one", remote, []Repository{handing, pins, apart}, 4, []string{"nested", "corp-a", "@acme/x"}},
		{"through more nested repositories than are stated in full", remote, []Repository{handing, handing, handing, handing}, 1 << nestedFactors, []string{"nested"}},
		{"through two repositories", remote, []Repository{inner, pins}, 1, []string{"nested", "@acme/x"}},
		{"with two spellings", hub, nil, 1, nil},
		{"with two spellings, through pin rules on either", hub, []Repository{hubPins}, 1, nil},
	} {
		t.Run("R-REPO-023 "+c.name, func(t *testing.T) {
			got := refusedNames(rt, idx, c.remote, c.through)
			if want := 2 * c.factors; len(got.Factors) != want {
				t.Errorf("%d expressions for %d claims, want %d", len(got.Factors), len(f.rows), want)
			}
			rows := got.Restrict(rowfilter.All()).Evaluator()
			for _, n := range c.served {
				if !rows.Allows(n, "") {
					t.Errorf("%s is refused", n)
				}
			}
			for _, n := range names {
				want := remoteRefused(f.cat, idx, c.remote, n, nil)
				for i := range c.through {
					want = want && remoteRefused(f.cat, idx, c.remote, n, &c.through[i])
					// Two pin rules that tie are decided by the name as typed, and a listing shows what is served under either.
					if second, ok := c.remote.spelled(n); ok {
						want = want && remoteRefused(f.cat, idx, c.remote, second.second, &c.through[i])
					}
				}
				if refused := !rows.Allows(n, ""); refused != want {
					t.Errorf("%s: refused %v, want %v", n, refused, want)
				}
				if canonical, _ := c.remote.Spellings(n); want && !covered(got, canonical) {
					t.Errorf("%s is refused and no statement looks for %s", n, canonical)
				}
			}
		})
	}
	if none := refusedNames(rt, buildClaimIndex(nil, slog.New(slog.DiscardHandler)), remote, nil); !none.Empty() {
		t.Errorf("without a claim: %+v", none)
	}
}

// twoSpellings is the remote with names of two spellings, as one of Docker Hub has them, and the rewrite of the format's names for a
// statement registered.
func (f *routeFixture) twoSpellings(remote Repository) Repository {
	f.cat.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "npm", Classes: []Class{Local, Remote, Virtual}, Layout: "npm", ProtocolBasePath: "/api/npm/{project}/{key}/",
			PatternSubject: SubjectName,
		},
		SpellingRewrite: func(string) []catalog.Rewrite {
			return []catalog.Rewrite{{Pattern: "^library/([^/]+)$", Replacement: `\1`}, {Pattern: "^([^/]+)$", Replacement: `library/\1`}}
		},
	})
	remote.remote = &RemoteSettings{URL: "https://hub.example.test"}
	remote.spell = func(name string) (string, string) {
		rest, full := strings.CutPrefix(name, "library/")
		switch {
		case strings.Contains(rest, "/"):
			return name, ""
		case full:
			return name, rest
		}
		return "library/" + name, name
	}
	return remote
}

// TestR_REPO_023_TheRefusedNamesAgreeWithTheRemoteForEveryPairOfPinRules: with every name claimed, a pin rule that lists a remote whose names
// have two spellings and one that does not, each on one of the patterns below, leave the statement and RemoteRefused of one answer for
// every name: refused where the remote refuses it under both spellings, a tie of the two rules included. Unit, 240 pairs, no data.
func TestR_REPO_023_TheRefusedNamesAgreeWithTheRemoteForEveryPairOfPinRules(t *testing.T) {
	patterns := []string{
		"a", "a*", "a**", "ab*", "ab**", "abc", "*", "**",
		"library/a", "library/a*", "library/a**", "library/ab*", "library/abc", "library/*", "library/**", "l**",
	}
	names := []string{"a", "ab", "abc", "abd", "b", "l", "a/x", "ab/x", "library/a", "library/ab", "library/abc", "library/abd", "library/b", "library/a/x"}
	f := newRouteFixture(t)
	f.repo("team", Local, "npm")
	remote := f.twoSpellings(f.repo("remote", Remote, "npm"))
	f.claim("team", "**", ScopeGlobal)
	rt, idx := &Routing{cat: f.cat}, buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	for _, to := range patterns {
		for _, away := range patterns {
			if to == away {
				continue
			}
			v := f.virtual("pins", "npm", []string{"team", "remote"}, []PinRule{
				{Packages: []string{to}, Members: []string{"remote"}}, {Packages: []string{away}, Members: []string{"team"}},
			})
			rows := refusedNames(rt, idx, remote, []Repository{v}).Restrict(rowfilter.All()).Evaluator()
			for _, n := range names {
				want := remoteRefused(f.cat, idx, remote, n, &v)
				if second, ok := remote.spelled(n); ok {
					want = want && remoteRefused(f.cat, idx, remote, second.second, &v)
				}
				if refused := !rows.Allows(n, ""); refused != want {
					t.Errorf("%s to the remote, %s away from it: %s is refused %v, want %v", to, away, n, refused, want)
				}
			}
		}
	}
}

func covered(r RefusedNames, name string) bool {
	for _, n := range r.Exact {
		if n == name {
			return true
		}
	}
	for _, p := range r.Prefixes {
		if name >= p.Low && name < p.High {
			return true
		}
	}
	return false
}
