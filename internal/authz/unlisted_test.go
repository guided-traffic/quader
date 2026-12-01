package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/qname"
)

// unlistedFixture: generic-hidden is public and unlisted, generic-int internal and unlisted with hideExistence false, generic-open
// public and listed. Alice reads generic-hidden and generic-int by a grant.
func unlistedFixture() *fixture {
	f := newFixture().
		repo("generic-hidden", "local", "generic", `{"unlisted":true}`).
		repo("generic-int", "local", "generic", `{"unlisted":true,"hideExistence":"false"}`).
		repo("generic-open", "local", "generic", "")
	f.levels("generic-hidden", "public", "public").levels("generic-int", "internal", "internal").levels("generic-open", "public", "public")
	f.policy(policyDef{name: "alice-files", selectors: []string{"generic-hidden", "generic-int"}, entries: map[string][]string{idAlice: {"read"}}})
	return f
}

// TestR_GENERIC_018_ALevelReadsFilesOfAnUnlistedRepositoryAndNoListing: whoever reads an unlisted repository only by its level reads
// a file by its path and the repository itself, and no listing, item description, metadata of a path or search; the refusal is the
// 404 of a missing path with the reason deny.unlisted, never a challenge or a 403, also where hideExistence is false. A grant reads
// everything as on any repository, and a listed repository is untouched.
func TestR_GENERIC_018_ALevelReadsFilesOfAnUnlistedRepositoryAndNoListing(t *testing.T) {
	e := newTestEngine(t, unlistedFixture(), nil)
	frank := session(Subject{Kind: principal.KindUser, ID: "user-frank", Name: "frank"})
	file := func(key, path string) Coordinate {
		return Coordinate{Repository: qr(key), Path: path, Kind: KindArtifact, Actions: []Action{Read}}
	}
	listing := func(key, path string) Coordinate {
		return Coordinate{Repository: qr(key), Path: path, Kind: KindMetadata, Actions: []Action{Read}, Listing: true}
	}
	repoItself := func(key string) Coordinate {
		return Coordinate{Repository: qr(key), Kind: KindMetadata, Actions: []Action{Read}}
	}
	cases := []struct {
		name   string
		sub    Subject
		c      Coordinate
		want   Outcome
		reason string
	}{
		{"an anonymous caller fetches a file of the public unlisted repository", anonSub, file("generic-hidden", "tools/x.bin"), Allow, ReasonAllowVisibility},
		{"an anonymous caller reads the repository itself", anonSub, repoItself("generic-hidden"), Allow, ReasonAllowVisibility},
		{"an anonymous caller may not list the root", anonSub, listing("generic-hidden", ""), DenyHidden, ReasonUnlisted},
		{"an anonymous caller may not list a folder", anonSub, listing("generic-hidden", "tools"), DenyHidden, ReasonUnlisted},
		{"an anonymous caller reads no metadata of a path", anonSub, Coordinate{Repository: qr("generic-hidden"), Path: "tools/x.bin", Kind: KindMetadata, Actions: []Action{Read}}, DenyHidden, ReasonUnlisted},
		{"an anonymous caller gets no search", anonSub, Coordinate{Repository: qr("generic-hidden"), Kind: KindSearch, Actions: []Action{Read}}, DenyHidden, ReasonUnlisted},
		{"an anonymous caller writes nothing", anonSub, Coordinate{Repository: qr("generic-hidden"), Path: "x", Kind: KindWrite, Actions: []Action{Deploy}}, DenyUnauthenticated, ReasonUnauthenticated},
		{"an internal user fetches a file of the internal unlisted repository", frank, file("generic-int", "a/b.txt"), Allow, ReasonAllowVisibility},
		{"an internal user's refused listing is 404 although hideExistence is false", frank, listing("generic-int", "a"), DenyHidden, ReasonUnlisted},
		{"an external user reads nothing of the internal repository", external(frank), file("generic-int", "a/b.txt"), DenyVisible, ReasonNoGrant},
		{"a grant lists the unlisted repository", aliceSub, listing("generic-hidden", ""), Allow, ReasonAllowGrant},
		{"a grant lists the internal unlisted repository", aliceSub, listing("generic-int", "a"), Allow, ReasonAllowGrant},
		{"an anonymous caller lists a repository that is not unlisted", anonSub, listing("generic-open", ""), Allow, ReasonAllowVisibility},
	}
	for _, c := range cases {
		t.Run("R-GENERIC-018 "+c.name, func(t *testing.T) {
			d := e.Decide(t.Context(), c.sub, c.c)
			if d.Outcome != c.want || d.Reason != c.reason {
				t.Fatalf("decision %+v, want outcome %d with %s", d, c.want, c.reason)
			}
			if c.want == DenyHidden && d.Status() != 404 {
				t.Fatalf("status %d, want 404", d.Status())
			}
		})
	}
	t.Run("R-GENERIC-018 the listing of a level reader is refused row by row", func(t *testing.T) {
		got, err := e.PathsAllowed(t.Context(), anonSub, Coordinate{Repository: qr("generic-hidden"), Kind: KindMetadata, Listing: true}, Read, []string{"a", "b/c"}, nil)
		if err != nil || got[0] || got[1] {
			t.Fatalf("rows %v (%v), want none", got, err)
		}
	})
	t.Run("R-GENERIC-018 the repository stays in a level reader's list of repositories", func(t *testing.T) {
		keys, err := e.Readable(t.Context(), anonSub, []qname.Repo{qr("generic-hidden"), qr("generic-int"), qr("generic-open")})
		if err != nil || len(keys) != 2 || keys[0] != qr("generic-hidden") || keys[1] != qr("generic-open") {
			t.Fatalf("readable %v (%v)", keys, err)
		}
	})
}

// TestR_GENERIC_018_AnUnlistedRepositoryIsPartialForALevelReader: the read shape of a level reader is ReadRows, never ReadAll, so a
// listing decides every row and a Bastion asks for every read (R-BAS-012); a grant without patterns stays ReadAll, and a listed
// public repository too.
func TestR_GENERIC_018_AnUnlistedRepositoryIsPartialForALevelReader(t *testing.T) {
	e := newTestEngine(t, unlistedFixture(), nil)
	keys := []qname.Repo{qr("generic-hidden"), qr("generic-open")}
	shape := func(sub Subject) ReadScope {
		t.Helper()
		idx, err := e.Begin(t.Context(), sub, keys...)
		if err != nil {
			t.Fatal(err)
		}
		rs, err := e.ReadScopeOn(t.Context(), idx, sub, qname.Repo{}, keys)
		if err != nil {
			t.Fatal(err)
		}
		return rs
	}
	if rs := shape(anonSub); rs.Shape(qr("generic-hidden")) != ReadRows || rs.Shape(qr("generic-open")) != ReadAll {
		t.Errorf("anonymous: unlisted %v, listed %v; want rows and all", rs.Shape(qr("generic-hidden")), rs.Shape(qr("generic-open")))
	}
	if rs := shape(aliceSub); rs.Shape(qr("generic-hidden")) != ReadAll {
		t.Errorf("a reader by a grant: %v, want all", rs.Shape(qr("generic-hidden")))
	}
}

// TestR_GENERIC_018_AnUnreadableDocumentListsNothingByALevel: a stored document that does not read fails closed: a level reads no
// listing of it.
func TestR_GENERIC_018_AnUnreadableDocumentListsNothingByALevel(t *testing.T) {
	f := newFixture().repo("generic-broken", "local", "generic", `{"unlisted":`)
	f.levels("generic-broken", "public", "public")
	e := newTestEngine(t, f, nil)
	if d := e.Decide(t.Context(), anonSub, Coordinate{Repository: qr("generic-broken"), Kind: KindMetadata, Actions: []Action{Read}, Listing: true}); d.Outcome != DenyHidden {
		t.Fatalf("decision %+v, want 404", d)
	}
}
