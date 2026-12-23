package repository

import (
	"log/slog"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A virtual repository of a format whose protocol is /files/ takes members of every format, each decided by its own; no pin rule
// and no claim acts in it (Q-REPO-543, formats/generic.md Q-GENERIC-33). In npmCatalog, pathfmt is such a format and npmlike one
// with a protocol of its own.

func TestR_REPO_017_AVirtualRepositoryOfTheFilesProtocolTakesMembersOfEveryFormat(t *testing.T) {
	s := &Service{cat: npmCatalog()}
	row := func(format string, class Class) q.LockRepositoriesByKeysRow {
		return q.LockRepositoriesByKeysRow{ID: 3, Key: "m", Class: string(class), Format: format, Lifecycle: string(Active), Config: []byte(`{}`)}
	}
	files := memberCheck{format: "pathfmt", anyFormat: true, ref: "m", found: true}
	for _, c := range []struct {
		name  string
		check memberCheck
		row   q.LockRepositoriesByKeysRow
		code  string
	}{
		{"a local member of another format", files, row("npmlike", Local), ""},
		{"a remote member of another format", files, row("npmlike", Remote), ""},
		{"a member of the project upstream of another format", memberCheck{format: "pathfmt", anyFormat: true, ref: "upstream/npmjs", found: true}, upstreamRow("npmlike", "preset", false, true, false), ""},
		{"a remote Debian repository without upstream keys: only a Debian virtual repository signs what it merges", files, row(debFormat, Remote), ""},
		{"a virtual member of another format is refused: a virtual member is of the virtual repository's own format (R-REPO-018)", files, row("npmlike", Virtual), errs.ReasonOtherFormat.String()},
		{"a virtual member of the own format is taken (R-REPO-018)", files, row("pathfmt", Virtual), ""},
		{"a virtual repository of a format with a protocol of its own takes a virtual member of its format (R-REPO-018)", memberCheck{format: "npmlike", ref: "m", found: true}, row("npmlike", Virtual), ""},
		{"a system repository of the project upstream stays refused", memberCheck{format: "pathfmt", anyFormat: true, ref: "upstream/scanner", found: true}, upstreamRow("npmlike", "system", false, false, false), errs.ReasonSystemOnly.String()},
		{"a virtual repository of a format with a protocol of its own refuses another format", memberCheck{format: "npmlike", ref: "m", found: true}, row("pathfmt", Local), errs.ReasonOtherFormat.String()},
		{"a Debian virtual repository refuses a remote Debian repository without upstream keys", memberCheck{format: debFormat, ref: "m", found: true}, row(debFormat, Remote), errs.ReasonNeedsOther.String()},
	} {
		t.Run("R-REPO-017 "+c.name, func(t *testing.T) {
			c.check.row = c.row
			if got := s.checkMember(c.check); got.reason.String() != c.code {
				t.Fatalf("verdict %+v, want code %q", got, c.code)
			}
		})
	}

	t.Run("R-REPO-017 the rule follows the catalog's protocol, not a format's name", func(t *testing.T) {
		pathfmt, _ := npmCatalog().Lookup("pathfmt")
		npmlike, _ := npmCatalog().Lookup("npmlike")
		if !AnyFormatMembers(pathfmt.Facts) || AnyFormatMembers(npmlike.Facts) {
			t.Fatal("AnyFormatMembers does not follow the protocol base path")
		}
	})
}

func TestR_GENERIC_010_AVirtualRepositoryOfTheFilesProtocolHasNoPinRules(t *testing.T) {
	check := func(format string, rules []PinRule) map[string]string {
		t.Helper()
		v := &validation{}
		d := &Document{Key: "all", Class: Virtual, Format: format, Virtual: &VirtualSettings{Members: []string{"a"}, Pinning: Pinning{Rules: rules}}}
		validateVirtual(v, npmCatalog(), d)
		out := map[string]string{}
		for _, f := range v.fields {
			out[f.Pointer] = f.Rule()
		}
		return out
	}
	rule := []PinRule{{Packages: []string{"tools/**"}, Members: []string{"a"}}}
	if got := check("pathfmt", rule); got["/virtual/pinning"] != errs.ReasonNotForKind.String() || len(got) != 1 {
		t.Fatalf("a pin rule: %v, want not_applicable at /virtual/pinning", got)
	}
	if got := check("pathfmt", nil); len(got) != 0 {
		t.Fatalf("no pin rule: %v", got)
	}
	if got := check("npmlike", []PinRule{{Packages: []string{"@acme/*"}, Members: []string{"a"}}}); len(got) != 0 {
		t.Fatalf("a format with a protocol of its own keeps its pin rules: %v", got)
	}
}

func TestR_REPO_019_EachMemberIsRoutedByItsOwnFormat(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("npm-local", Local, "npmlike", include("@acme/*"))
	// A name pattern matches the npm member's package name, never the path the name is a part of.
	f.repo("npm-pad", Local, "npmlike", include("left-pad"))
	f.repo("npm-open", Local, "npmlike")
	f.repo("npm-remote", Remote, "npmlike")
	f.repo("tools", Local, "pathfmt", include("tools/**"))
	f.repo("files", Local, "pathfmt")
	// A members claim of npm-open on left-pad would take the name from every other npm member in an npm virtual repository.
	f.claim("npm-open", "left-pad", ScopeMembers)
	v := f.virtual("all", "pathfmt", []string{"npm-local", "npm-pad", "npm-open", "npm-remote", "tools", "files"}, nil)
	route := func(req RouteRequest) Route {
		return routeOf(f.cat, buildClaimIndex(f.rows, slog.New(slog.DiscardHandler)), true, nil, v, req)
	}
	const tarball = "left-pad/-/left-pad-1.0.0.tgz"

	t.Run("R-REPO-019 step 2 the members' patterns decide the path as their own formats describe it; no claim decides", func(t *testing.T) {
		r := route(RouteRequest{Path: tarball, Members: map[string]RouteRequest{"npmlike": {Name: "left-pad", Path: tarball}, "pathfmt": {Path: tarball}}})
		if !r.Admitted || !slices.Equal(memberKeys(r), []string{"npm-pad", "npm-open", "npm-remote", "files"}) || r.Decision.Kind != "" {
			t.Fatalf("route = %+v", r)
		}
		if r.Dropped[rn("npm-local")] != DropNotAdmitted || r.Dropped[rn("tools")] != DropNotAdmitted {
			t.Fatalf("dropped = %v", r.Dropped)
		}
	})

	t.Run("R-REPO-019 a member whose format gave no description is matched on the path alone", func(t *testing.T) {
		r := route(RouteRequest{Path: "tools/x.zip"})
		if !slices.Equal(memberKeys(r), []string{"npm-local", "npm-pad", "npm-open", "npm-remote", "tools", "files"}) {
			t.Fatalf("route = %+v", r)
		}
	})
}

// TestR_REPO_023_AVirtualRepositoryOfAnyFormatDropsARefusedRemote: a global claim takes the package name a remote member's own format gives
// the request from that member, with a reason of its own, and leaves the claiming member and every other name; with
// proxy.claims.remote_refusal off it takes nothing, and neither does a claim of scope members (R-REPO-023 "Remote refusal", Q-REPO-738).
func TestR_REPO_023_AVirtualRepositoryOfAnyFormatDropsARefusedRemote(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("npm-local", Local, "npmlike")
	f.repo("npm-remote", Remote, "npmlike")
	f.repo("npm-hidden", Remote, "npmlike", exclude("@acme/*"))
	f.claim("npm-local", "@acme/*", ScopeGlobal)
	f.claim("npm-local", "left-pad", ScopeMembers)
	v := f.virtual("all", "pathfmt", []string{"npm-local", "npm-remote", "npm-hidden"}, nil)
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	route := func(refusal bool, name string) Route {
		p := name + "/-/x-1.0.0.tgz"
		return routeOf(f.cat, idx, refusal, nil, v, RouteRequest{Path: p, Members: map[string]RouteRequest{"npmlike": {Name: name, Path: p}}})
	}
	for _, c := range []struct {
		name    string
		refusal bool
		pkg     string
		members []string
		reason  string
	}{
		{"a claimed name", true, "@acme/ui", []string{"npm-local"}, DropRefusedClaimed},
		{"a claimed name with the refusal off", false, "@acme/ui", []string{"npm-local", "npm-remote"}, ""},
		{"a name no global claim covers", true, "left-pad", []string{"npm-local", "npm-remote", "npm-hidden"}, ""},
	} {
		t.Run("R-REPO-023 "+c.name, func(t *testing.T) {
			r := route(c.refusal, c.pkg)
			if !r.Admitted || !slices.Equal(memberKeys(r), c.members) || r.Dropped[rn("npm-remote")] != c.reason {
				t.Fatalf("members %v, dropped %v; want %v and npm-remote dropped for %q", memberKeys(r), r.Dropped, c.members, c.reason)
			}
		})
	}
	if r := route(true, "@acme/ui"); r.Dropped[rn("npm-hidden")] != DropNotAdmitted {
		t.Fatalf("a member whose patterns do not admit the name keeps that reason: %v", r.Dropped)
	}
}

func TestR_REPO_017_OnlyADebianVirtualRepositoryHoldsAMemberToItsUpstreamKeys(t *testing.T) {
	refs := []q.ListReferencingVirtualsRow{{ID: 1, Key: "files-all", Format: "generic"}, {ID: 2, Key: "deb-all", Format: debFormat}}
	got := debSigners(refs)
	if len(got) != 1 || got[0].Key != "deb-all" {
		t.Fatalf("signers = %+v", got)
	}
	if len(debSigners([]q.ListReferencingVirtualsRow{{ID: 1, Key: "files-all", Format: "generic"}})) != 0 {
		t.Fatal("a virtual repository of the /files/ protocol holds a Debian member to its keys")
	}
}
