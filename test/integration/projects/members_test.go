//go:build integration

package projects

import (
	"fmt"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/textfold"
)

// TestR_AUTHZ_026_Members: the members of a project and their roles over HTTP (R-AUTHZ-026, Q-AUTHZ-207,
// Q-AUTHZ-208, Q-AUTHZ-193): a PUT adds (201) or sets the role (200), the same role again changes nothing, a DELETE
// removes (204); only users and groups are members; the writes leave the project's version alone (Q-AUTHZ-185).
func TestR_AUTHZ_026_Members(t *testing.T) {
	f := newFixture(t)
	f.create(t, "web")
	f.e.User("dave")
	f.e.Group("everyone")
	f.e.Exec("UPDATE user_group SET auto_join = true WHERE principal_id = (SELECT id FROM principal WHERE name = 'everyone' AND kind = 'group')")

	t.Run("R-AUTHZ-026 adding a group answers 201, the same role again 200 and records nothing", func(t *testing.T) {
		f := f.at(t)
		r := f.member(t, "web", "group:web-leads", "owner")
		wantStatus(t, r, 201, "")
		if m := r.JSON(t); m["principal"] != "group:web-leads" || m["kind"] != "group" || m["role"] != "owner" || m["project"] != "web" {
			t.Fatalf("%v", m)
		}
		if f.events("authz.project.member_added") != 1 || f.journal("authz.project.member_added") != 0 {
			t.Errorf("events %d, journal %d", f.events("authz.project.member_added"), f.journal("authz.project.member_added"))
		}
		epoch := f.epoch()
		again := f.member(t, "web", "group:web-leads", "owner")
		wantStatus(t, again, 200, "")
		if f.epoch() != epoch || again.Epoch() != epoch || f.events("authz.project.member_added") != 1 || f.events("authz.project.member_changed") != 0 {
			t.Error("a write that changes nothing raised the epoch or recorded an event")
		}
	})
	t.Run("R-AUTHZ-026 a user is a member too, and the reference may be percent-encoded", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.do(f.admin, "PUT", base+"/web/members/user%3Adave", map[string]any{"role": "maintainer"}), 201, "")
		list := f.do(f.admin, "GET", base+"/web/members", nil)
		wantStatus(t, list, 200, "")
		var got []string
		for _, it := range list.Items(t) {
			got = append(got, fmt.Sprintf("%v=%v", it["principal"], it["role"]))
		}
		if !slices.Equal(got, []string{"group:web-leads=owner", "user:dave=maintainer"}) {
			t.Fatalf("members %v", got)
		}
	})
	t.Run("R-AUTHZ-026 only users and groups are members, and no auto-join group: 422 for the rest, 404 for the unknown", func(t *testing.T) {
		f := f.at(t)
		for _, ref := range []string{"sa:ci-bot", "authenticated", "anonymous", "ci:gitlab%2Fmain", "bastion:partners"} {
			wantStatus(t, f.member(t, "web", ref, "reader"), 422, "not_a_member")
		}
		wantStatus(t, f.member(t, "web", "group:everyone", "reader"), 422, "auto_join")
		wantStatus(t, f.member(t, "web", "user:nobody", "reader"), 404, "")
		wantStatus(t, f.member(t, "web", "user:dave", "admin"), 422, "")
		wantStatus(t, f.member(t, "nothing", "user:dave", "reader"), 404, "")
	})
	t.Run("R-AUTHZ-026 a lower role is a change, journaled as a narrowing (R-AUTHZ-031)", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.member(t, "web", "user:dave", "reader"), 200, "")
		if f.events("authz.project.member_changed") != 1 || f.journal("authz.project.member_changed") != 1 {
			t.Errorf("events %d, journal %d", f.events("authz.project.member_changed"), f.journal("authz.project.member_changed"))
		}
		if f.detail("authz.project.member_changed", "before") != "maintainer" || f.detail("authz.project.member_changed", "after") != "reader" {
			t.Errorf("before %s, after %s", f.detail("authz.project.member_changed", "before"), f.detail("authz.project.member_changed", "after"))
		}
	})
	t.Run("R-AUTHZ-026 a member write leaves the project's version alone", func(t *testing.T) {
		f := f.at(t)
		if got := f.do(f.admin, "GET", base+"/web", nil); got.Header.Get("ETag") != `"1"` || got.JSON(t)["members"] != float64(2) {
			t.Errorf("ETag %s, members %v", got.Header.Get("ETag"), got.JSON(t)["members"])
		}
	})
	t.Run("R-AUTHZ-026 a removal answers 204 and is journaled, a second one 404", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.do(f.admin, "DELETE", base+"/web/members/user:dave", nil), 204, "")
		if f.events("authz.project.member_removed") != 1 || f.journal("authz.project.member_removed") != 1 {
			t.Errorf("events %d, journal %d", f.events("authz.project.member_removed"), f.journal("authz.project.member_removed"))
		}
		wantStatus(t, f.do(f.admin, "DELETE", base+"/web/members/user:dave", nil), 404, "")
	})
	t.Run("R-AUTHZ-026 an Owner adds a member and changes its role; a Developer is refused, a caller that is no member hidden", func(t *testing.T) {
		f := f.at(t)
		epoch := fmt.Sprint(f.epoch())
		wantStatus(t, f.do(f.alice, "PUT", base+"/web/members/user:dave", map[string]any{"role": "maintainer"}, authz.HeaderMinEpoch, epoch), 201, "")
		r := f.do(f.alice, "PUT", base+"/web/members/user:dave", map[string]any{"role": "developer"}, authz.HeaderMinEpoch, epoch)
		wantStatus(t, r, 200, "")
		dave := f.e.Known("user", "dave")
		wantStatus(t, f.do(dave, "PUT", base+"/web/members/user:bob", map[string]any{"role": "reader"}, authz.HeaderMinEpoch, fmt.Sprint(r.Epoch())), 403, "")
		wantStatus(t, f.do(f.bob, "PUT", base+"/web/members/user:bob", map[string]any{"role": "owner"}, authz.HeaderMinEpoch, fmt.Sprint(r.Epoch())), 404, "")
		wantStatus(t, f.do(f.bob, "GET", base+"/web/members", nil, authz.HeaderMinEpoch, fmt.Sprint(r.Epoch())), 404, "")
	})
	t.Run("R-AUTHZ-026 R-API-010 the members are searched by name and display name, the best match first, page by page", func(t *testing.T) {
		f := f.at(t)
		f.create(t, "crowd")
		for name, display := range map[string]string{"zoe": "Anna Zorn", "ann": "", "joanna": "", "mia": "Mia Sann-Ann", "ben": "Ben Ode"} {
			f.e.User(name)
			f.e.Exec("UPDATE app_user SET display_name = nullif($2, ''), display_fold = nullif($3, '') WHERE principal_id = (SELECT id FROM principal WHERE name = $1 AND kind = 'user')", name, display, textfold.Fold(display))
			wantStatus(t, f.member(t, "crowd", "user:"+name, "reader"), 201, "")
		}
		f.e.Group("annex")
		wantStatus(t, f.member(t, "crowd", "group:annex", "reader"), 201, "")
		read := func(query string) (names []string, pages int) {
			for cursor := ""; ; {
				list := f.do(f.auditor, "GET", base+"/crowd/members?"+query+cursor, nil)
				wantStatus(t, list, 200, "")
				pages++
				for _, it := range list.Items(t) {
					names = append(names, fmt.Sprint(it["principal"]))
				}
				next, more := list.JSON(t)["nextCursor"].(string)
				if !more {
					return names, pages
				}
				cursor = "&cursor=" + url.QueryEscape(next)
			}
		}
		// Named so, starting with it (a group before a user), a word that does, a part.
		want := []string{"user:ann", "group:annex", "user:zoe", "user:mia", "user:joanna"}
		if got, pages := read("q=ANN&limit=2"); !slices.Equal(got, want) || pages != 3 {
			t.Errorf("q=ANN: %v in %d pages, want %v in 3", got, pages, want)
		}
		all := []string{"group:annex", "user:ann", "user:zoe", "user:ben", "user:joanna", "user:mia"}
		if got, pages := read("limit=4"); !slices.Equal(got, all) || pages != 2 {
			t.Errorf("every member: %v in %d pages, want %v in 2", got, pages, all)
		}
		for _, none := range []string{"q=%25", "q=a.n", "q=dave"} {
			if got, _ := read(none); len(got) != 0 {
				t.Errorf("%s found %v", none, got)
			}
		}
	})
	t.Run("R-AUTHZ-026 the auditor reads the members and writes none", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.do(f.auditor, "GET", base+"/web/members", nil), 200, "")
		wantStatus(t, f.member(t, "web", "user:bob", "reader"), 201, "")
		wantStatus(t, f.do(f.auditor, "DELETE", base+"/web/members/user:bob", nil), 403, "")
	})
}

// TestR_AUTHZ_026_AProjectMayHaveNoOwner: nothing keeps a project's last Owner. The Owner group's member removes or
// demotes the only Owner, and an administrator of Quader removes it, each leaving the project without one (Q-AUTHZ-360).
func TestR_AUTHZ_026_AProjectMayHaveNoOwner(t *testing.T) {
	f := newFixture(t)
	f.create(t, "web")
	owners := func() int64 {
		return f.e.Number("SELECT count(*) FROM project_member m JOIN project p ON p.id = m.project_id WHERE p.key = 'web' AND m.role = 'owner'")
	}
	t.Run("R-AUTHZ-026 the Owner group's member demotes the only Owner", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.member(t, "web", "group:web-leads", "owner"), 201, "")
		epoch := fmt.Sprint(f.epoch())
		wantStatus(t, f.do(f.alice, "PUT", base+"/web/members/group:web-leads", map[string]any{"role": "maintainer"}, authz.HeaderMinEpoch, epoch), 200, "")
		if n := owners(); n != 0 {
			t.Fatalf("%d Owners left", n)
		}
	})
	t.Run("R-AUTHZ-026 the Owner group's member removes the only Owner", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.member(t, "web", "group:web-leads", "owner"), 200, "")
		epoch := fmt.Sprint(f.epoch())
		wantStatus(t, f.do(f.alice, "DELETE", base+"/web/members/group:web-leads", nil, authz.HeaderMinEpoch, epoch), 204, "")
		if n := owners(); n != 0 {
			t.Fatalf("%d Owners left", n)
		}
	})
	t.Run("R-AUTHZ-026 an administrator of quader removes the last Owner", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.member(t, "web", "user:alice", "owner"), 201, "")
		wantStatus(t, f.do(f.admin, "DELETE", base+"/web/members/user:alice", nil), 204, "")
		if n := f.e.Number("SELECT count(*) FROM project_member m JOIN project p ON p.id = m.project_id WHERE p.key = 'web'"); n != 0 {
			t.Fatalf("%d members left", n)
		}
	})
}

// TestR_AUTHZ_029_ARefusedWriteLeavesNoEvent: the audit event is recorded in the transaction of the write, so a write
// that is refused records nothing, raises no epoch and leaves no journal entry.
func TestR_AUTHZ_029_ARefusedWriteLeavesNoEvent(t *testing.T) {
	f := newFixture(t)
	f.create(t, "web")
	f.seedRepo("web", "npm", "active")
	wantStatus(t, f.member(t, "web", "group:web-leads", "owner"), 201, "")
	events := f.e.Number("SELECT count(*) FROM audit_event WHERE category = 'authz'")
	epoch, outbox := f.epoch(), f.e.Number("SELECT count(*) FROM revocation_outbox")

	wantStatus(t, f.do(f.admin, "DELETE", base+"/web", nil), 409, "project_not_empty")
	wantStatus(t, f.do(f.admin, "PUT", base+"/web", map[string]any{"displayName": "X"}), 428, "")
	wantStatus(t, f.do(f.admin, "PUT", base+"/web", map[string]any{"displayName": "X"}, "If-Match", `"9"`), 412, "")
	wantStatus(t, f.member(t, "web", "user:nobody", "reader"), 404, "")
	wantStatus(t, f.member(t, "web", "sa:ci-bot", "reader"), 422, "not_a_member")
	wantStatus(t, f.do(f.admin, "POST", base+"/web/repositories/npm/move", map[string]any{"project": "nothing"}), 404, "")

	if got := f.e.Number("SELECT count(*) FROM audit_event WHERE category = 'authz'"); got != events {
		t.Errorf("%d authz events, was %d", got, events)
	}
	if f.epoch() != epoch || f.e.Number("SELECT count(*) FROM revocation_outbox") != outbox {
		t.Error("a refused write raised the epoch or wrote a journal entry")
	}
}
