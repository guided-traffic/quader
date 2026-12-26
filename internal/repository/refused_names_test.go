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
// through a virtual repository whose pin rules, the most specific first, leave names to the remote. The names and beginnings a statement
// looks for cover every refused name. Unit, milliseconds.
func TestR_REPO_023_TheRefusedNamesAreWhatTheRemoteRefuses(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("team", Local, "npm")
	remote := f.repo("remote", Remote, "npm")
	inner := f.virtual("inner", "npm", []string{"remote"}, []PinRule{{Packages: []string{"nested"}, Members: []string{"remote"}}})
	outer := f.virtual("outer", "npm", []string{"team", "inner"}, nil)
	pins := f.virtual("pins", "npm", []string{"team", "remote"}, []PinRule{
		{Packages: []string{"@acme/*", "@acme/secret-shown"}, Members: []string{"remote"}},
		{Packages: []string{"@acme/secret-*", "@acme/closed"}, Members: []string{"team"}},
	})
	hub := remote
	hub.Name, hub.remote = rn("hub"), &RemoteSettings{URL: "https://hub.example.test"}
	hub.spell = func(name string) (string, string) {
		if rest, ok := strings.CutPrefix(name, "library/"); ok {
			return name, rest
		}
		if strings.Contains(name, "/") {
			return name, ""
		}
		return "library/" + name, name
	}
	for _, p := range []string{"@acme/*", "corp-**", "nested", "a.b", "library/alpine", "busy*"} {
		f.claim("team", p, ScopeGlobal)
	}
	f.claim("team", "ours", ScopeMembers)
	for i := range patternsPerFactor {
		f.claim("team", fmt.Sprintf("many-%d", i), ScopeGlobal)
	}
	f.cat.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "npm", Classes: []Class{Local, Remote, Virtual}, Layout: "npm", ProtocolBasePath: "/api/npm/{project}/{key}/",
			PatternSubject: SubjectName,
		},
		SpellingRewrite: func(string) []catalog.Rewrite {
			return []catalog.Rewrite{{Pattern: "^library/([^/]+)$", Replacement: `\1`}, {Pattern: "^([^/]+)$", Replacement: `library/\1`}}
		},
	})
	rt, idx := &Routing{cat: f.cat}, buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	names := []string{
		"@acme/x", "@acme/closed", "@acme/secret-1", "@acme/secret-shown", "@acmex", "corp-a", "corp-", "corp", "nested", "a.b", "axb", "ours",
		"alpine", "library/alpine", "busybox", "library/busybox", "library/nginx", "nginx", "many-0", "many-199", "many-200", "left-pad",
	}
	for _, c := range []struct {
		name    string
		remote  Repository
		through []Repository
	}{
		{"addressed directly", remote, nil},
		{"through pin rules", remote, []Repository{pins}},
		{"through a nested repository's pin rule", remote, []Repository{outer}},
		{"through two repositories", remote, []Repository{inner, pins}},
		{"with two spellings", hub, nil},
	} {
		t.Run("R-REPO-023 "+c.name, func(t *testing.T) {
			got := refusedNames(rt, idx, c.remote, c.through)
			if len(got.Factors) != 2 {
				t.Errorf("%d expressions for %d claims, want 2", len(got.Factors), len(f.rows))
			}
			rows := got.Restrict(rowfilter.All()).Evaluator()
			for _, n := range names {
				want := remoteRefused(f.cat, idx, c.remote, n, nil)
				for i := range c.through {
					want = want && remoteRefused(f.cat, idx, c.remote, n, &c.through[i])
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
