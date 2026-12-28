package v1

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
)

// TestR_AUTHZ_019_WhoAddedAnOwnerIsNamedToInternalCallers: the owners view names who added an owner where the audience is internal
// (Q-AUTHZ-1142), and shows the rest to every reader.
func TestR_AUTHZ_019_WhoAddedAnOwnerIsNamedToInternalCallers(t *testing.T) {
	added := authz.Owner{Owner: "user:bob", Display: "bob", Reason: "added", AddedAt: time.Unix(1, 0), AddedBy: "user:ada"}
	claimed := added
	claimed.Reason, claimed.AddedBy = "first-publish", ""
	for name, c := range map[string]struct {
		owner authz.Owner
		names bool
		want  string
	}{
		"an outside reader":                  {added, false, ""},
		"an internal reader":                 {added, true, "user:ada"},
		"a claim by publish, which has none": {claimed, true, ""},
	} {
		got := packageOwnerOf(c.owner, c.names, false)
		by := ""
		if got.AddedBy != nil {
			by = *got.AddedBy
		}
		if by != c.want || (c.want == "") != (got.AddedBy == nil) {
			t.Errorf("%s: addedBy = %q, want %q", name, by, c.want)
		}
		if got.Owner != c.owner.Owner || got.Display != c.owner.Display || string(got.Reason) != c.owner.Reason || !got.AddedAt.Equal(c.owner.AddedAt) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestR_AUTHZ_019_AUserAmongTheOwnersIsDescribedToWhoIsToldThePeople: a user among the owners carries the ID its generated avatar is
// made of, its display name and its picture for a caller who is told a project's people, and nothing of them for everyone else; an
// owner that is no user has none (Q-AUTHZ-9100). Unit tier, milliseconds.
func TestR_AUTHZ_019_AUserAmongTheOwnersIsDescribedToWhoIsToldThePeople(t *testing.T) {
	bob := authz.Owner{Owner: "user:bob", Display: "bob", Reason: "added", UserID: "u-bob", DisplayName: "Bob Doe", AvatarSHA256: "abc"}
	got := packageOwnerOf(bob, false, true)
	if got.Id == nil || *got.Id != "u-bob" || got.DisplayName == nil || *got.DisplayName != "Bob Doe" || got.AvatarUrl == nil || *got.AvatarUrl != "/api/v1/avatars/abc" {
		t.Errorf("told: %+v", got)
	}
	if got := packageOwnerOf(bob, false, false); got.Id != nil || got.DisplayName != nil || got.AvatarUrl != nil {
		t.Errorf("not told: %+v", got)
	}
	if got := packageOwnerOf(authz.Owner{Owner: "group:web", Display: "web"}, true, true); got.Id != nil || got.DisplayName != nil || got.AvatarUrl != nil {
		t.Errorf("a group: %+v", got)
	}
}

// TestR_AUTHZ_019_WhoIsToldTheOwnersPeople: the members of the repository's project and a holder of projects:read are told, another
// caller from outside is not, nor for a project it is no member of. Unit tier, milliseconds.
func TestR_AUTHZ_019_WhoIsToldTheOwnersPeople(t *testing.T) {
	member := projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleReader}}
	for name, c := range map[string]struct {
		caller  projectCaller
		project string
		want    bool
	}{
		"a member of the project":          {member, "web", true},
		"a member of another project":      {member, "docs", false},
		"a holder of projects:read":        {projectCaller{caps: map[string]bool{"projects:read": true}}, "docs", true},
		"a caller from outside, no member": {projectCaller{}, "web", false},
	} {
		s := New(Options{Access: c.caller})
		if got, err := s.toldPeople(t.Context(), c.project); err != nil || got != c.want {
			t.Errorf("%s: %v %v, want %v", name, got, err, c.want)
		}
	}
}
