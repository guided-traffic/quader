package repository

import (
	"log/slog"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_REPO_019_AMemberIsAskedWhereTheRouteKeepsIt: whether a request for a package's name through a virtual repository is put to a member
// (Q-REPO-234560) is what the route of the request says, for claims, pin rules and patterns of the repository and of a nested one, a
// disabled member and a repository that takes members of every format, with the remote refusal on and off. Unit, milliseconds.
func TestR_REPO_019_AMemberIsAskedWhereTheRouteKeepsIt(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("own", Local, "npmlike")
	f.repo("other", Local, "npmlike")
	f.repo("open", Local, "npmlike", exclude("kept-in"))
	f.repo("off", Local, "npmlike", disabled())
	f.repo("mirror", Remote, "npmlike")
	f.claim("own", "@acme/*", ScopeMembers)
	f.claim("other", "@corp/*", ScopeGlobal)
	members := []string{"own", "other", "open", "off", "mirror"}
	f.virtual("team", "npmlike", members, []PinRule{{Packages: []string{"vendor-*"}, Members: []string{"other"}}}, exclude("internal-*"))
	pins := []PinRule{{Packages: []string{"@corp/*", "@acme/ui"}, Members: []string{"mirror"}}, {Packages: []string{"left-pad"}, Members: []string{"own"}}}
	virtuals := []Repository{
		f.virtual("plain", "npmlike", members, nil),
		f.virtual("pinned", "npmlike", members, pins),
		f.virtual("patterns", "npmlike", members, nil, include("@acme/*", "left-*"), exclude("left-over")),
		f.virtual("outer", "npmlike", []string{"team"}, nil),
		f.virtual("handing", "npmlike", []string{"team", "open"}, []PinRule{{Packages: []string{"@corp/*"}, Members: []string{"team"}}}),
		f.virtual("some", "npmlike", []string{"own", "mirror"}, nil),
		f.virtual("files", "pathfmt", members, nil),
	}
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	nameOf := func(id int64) qname.Repo { return rn(f.keys[id]) }
	asked, left := 0, 0
	for _, refusal := range []bool{true, false} {
		for _, v := range virtuals {
			for _, name := range []string{"@acme/ui", "@acme/x", "@corp/x", "vendor-sdk", "internal-tool", "left-pad", "left-over", "kept-in", "free"} {
				r := routeOf(f.cat, idx, refusal, nameOf, v, RouteRequest{Name: name, Members: map[string]RouteRequest{"npmlike": {Name: name}}})
				for _, k := range members {
					want := r.Admitted && slices.Contains(memberKeys(r), k)
					if got := routed(f.cat, idx, refusal, v, f.repos[k], name); got != want {
						t.Errorf("%s through %s is put to %s: %v, want %v (refusal %v)", name, v.Name, k, got, want, refusal)
					}
					if want && refusal && k == "mirror" && remoteRefused(f.cat, idx, f.repos[k], name, &v) {
						t.Errorf("%s through %s is put to a remote that refuses it", name, v.Name)
					}
					if want {
						asked++
					} else {
						left++
					}
				}
			}
		}
	}
	if asked == 0 || left == 0 {
		t.Errorf("%d members asked and %d left out: the shapes show one side alone", asked, left)
	}
	if routed(f.cat, idx, true, f.repos["own"], f.repos["own"], "free") {
		t.Error("a repository that is no virtual one puts a request to a member")
	}
}

// TestR_REPO_019_AMemberIsAskedForANameThatDecidesNoRoute: a name the format cannot fold leaves no member out, and a member in which a name
// has two spellings is asked where the route of either keeps it. Unit, microseconds.
func TestR_REPO_019_AMemberIsAskedForANameThatDecidesNoRoute(t *testing.T) {
	f := hubFixture(t)
	v := f.virtual("v", "img", []string{"own", "hub"}, []PinRule{
		{Packages: []string{"busybox"}, Members: []string{"own"}},
		{Packages: []string{"library/busybox"}, Members: []string{"hub"}},
		{Packages: []string{"nginx"}, Members: []string{"own"}},
	})
	idx := buildClaimIndex(nil, slog.New(slog.DiscardHandler))
	for name, want := range map[string]bool{"busybox": true, "library/busybox": true, "nginx": false, "library/nginx": false, "redis": true} {
		if got := routed(f.cat, idx, true, v, f.repos["hub"], name); got != want {
			t.Errorf("%s is put to the remote: %v, want %v", name, got, want)
		}
	}

	strict := foldingFixture(t)
	strict.repo("remote", Remote, "folding")
	all := strict.virtual("all", "folding", []string{"remote"}, nil)
	if !routed(strict.cat, idx, true, all, strict.repos["remote"], "no name") {
		t.Error("a name that decides no route leaves the remote out")
	}
}
