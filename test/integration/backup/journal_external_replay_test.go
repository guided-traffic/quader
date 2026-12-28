//go:build integration

package backup

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_AUTH_044_WhoBecameExternalThroughAGroupStaysExternalAfterARestore: a restore brings no membership back that was added after
// t, so a person who became external by joining a group is marked external themselves (Q-AUTH-27980): the join of a marked group by
// an administrator and by group synchronization, the group that was marked after the join, the group the restored database does not
// know, and the group whose synchronized members the replay of a rename removes. Who was a member at t is external through the group
// alone, and nobody joins a group.
func TestR_AUTH_044_WhoBecameExternalThroughAGroupStaysExternalAfterARestore(t *testing.T) {
	tw := newTwin(t)
	src := tw.open(tw.src)
	ids, prov, ctx := newIdentity(t, src), provisioner(t, src), context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	group := func(m *principal.Manager, name string, members ...string) {
		t.Helper()
		_, err := m.CreateGroup(ctx, producerAdmin, principal.NewGroup{Name: name})
		must(err)
		if len(members) > 0 {
			_, err = m.PatchMembers(ctx, producerAdmin, name, "", members, nil)
			must(err)
		}
	}
	on := true
	mark := func(m *principal.Manager, name string) {
		t.Helper()
		_, err := m.UpdateGroup(ctx, producerAdmin, name, principal.GroupPatch{MembersExternal: &on, Expected: errs.AnyRevision})
		must(err)
	}
	signIn := func(p *principal.PGProvisioner, name string, groups ...string) {
		t.Helper()
		_, err := p.SignIn(ctx, loginClaims(name, "sub-"+name, func(c *principal.LoginClaims) { c.Groups = groups }))
		must(err)
	}
	for _, name := range []string{"alice", "carol", "dave", "erin", "olga", "paul"} {
		_, err := ids.manager.CreateUser(ctx, producerAdmin, principal.NewUser{Name: name, Email: name + "@example.com"})
		must(err)
	}
	seedAccount(src, "robot")
	group(ids.manager, "partners", "alice")
	group(ids.manager, "vendors", "olga")
	group(ids.manager, "suppliers")
	group(ids.manager, "staff")
	mark(ids.manager, "partners")
	mark(ids.manager, "suppliers")
	signIn(prov, "bob")
	signIn(prov, "frank", "suppliers")
	src.ship(newMemStore()) // what the setup journaled is shipped before t
	src.close()
	tw.snapshot() // t

	src = tw.open(tw.src)
	ids, prov = newIdentity(t, src), provisioner(t, src)
	_, err := ids.manager.PatchMembers(ctx, producerAdmin, "partners", "", []string{"erin", "sa:robot"}, nil)
	must(err)
	_, err = ids.manager.PatchMembers(ctx, producerAdmin, "staff", "", []string{"paul"}, nil)
	must(err)
	signIn(prov, "bob", "partners")
	_, err = ids.manager.PatchMembers(ctx, producerAdmin, "vendors", "", []string{"carol"}, nil)
	must(err)
	mark(ids.manager, "vendors")
	group(ids.manager, "contractors", "dave")
	mark(ids.manager, "contractors")
	renamed := "suppliers-eu"
	_, err = ids.manager.UpdateGroup(ctx, producerAdmin, "suppliers", principal.GroupPatch{Name: &renamed, Expected: errs.AnyRevision})
	must(err)
	store := newMemStore()
	src.ship(store)
	src.close()

	rst := tw.open(tw.restored)
	memberships := rst.number("SELECT count(*) FROM group_membership")
	epoch := rst.epoch("auth")
	sum, printed := rst.replay(store, tw.copied, rst.changes)
	after := newIdentity(t, rst).manager
	for name, own := range map[string]bool{"alice": false, "olga": false, "bob": true, "carol": true, "dave": true, "erin": true, "frank": true} {
		u, err := after.GetUser(ctx, name)
		must(err)
		if !u.IsExternal || u.External != own {
			t.Errorf("%s: external %v, by the own flag %v; want external, by the own flag %v", name, u.IsExternal, u.External, own)
		}
	}
	if u, err := after.GetUser(ctx, "paul"); err != nil || u.IsExternal {
		t.Errorf("paul joined a group that marks nobody and is external: %v, %v", u.IsExternal, err)
	}
	if n := rst.number("SELECT count(*) FROM group_membership"); n != memberships-1 {
		t.Errorf("%d memberships after the replay, %d before: only the synchronized one of the renamed group goes, none is added", n, memberships)
	}
	if rst.epoch("auth") == epoch {
		t.Error("the principal caches are not told")
	}
	for _, line := range []string{
		"partners (external by their own flag: erin)", "bob (external by their own flag)", "vendors (external by their own flag: carol)",
		"suppliers (detached from group synchronization; external by their own flag: frank)", "(external by their own flag: dave)",
	} {
		if !strings.Contains(printed, line) {
			t.Errorf("the replay does not print %q:\n%s", line, printed)
		}
	}
	if sum.Counts[journal.Suspended] != 0 {
		t.Errorf("counts %v, want nothing suspended", sum.Counts)
	}

	t.Run("R-BAK-024 a second replay applies nothing again", func(t *testing.T) {
		rst := rst.at(t)
		if again, out := rst.replay(store, tw.copied, rst.changes); again.Counts[journal.Applied] != 0 {
			t.Errorf("second replay: %v\n%s", again.Counts, out)
		}
	})
	t.Run("an entry marks no local administrator, no unknown person, and nobody when it is malformed", func(t *testing.T) {
		rst := rst.at(t)
		paul, partners := rst.text("SELECT id::text FROM principal WHERE name = 'paul'"), rst.text("SELECT id::text FROM principal WHERE name = 'partners'")
		admin := seedUser(rst, "local-admin")
		rst.exec("UPDATE app_user SET is_break_glass = true WHERE principal_id = $1::uuid", admin)
		const ghost = "0192f1c4-0000-7000-8000-00000000dead"
		forged := newMemStore()
		joined := func(member, source string) {
			handWritten(t, forged, "group.members.changed", fmt.Appendf(nil, `{"groupId":%q,"removed":[],"externalAdded":{%q:[%q]}}`, partners, source, member))
		}
		joined(admin, "manual")
		joined(ghost, "manual")
		joined(paul, "elsewhere")
		joined("paul", "manual")
		handWritten(t, forged, "user.groups.synced", fmt.Appendf(nil, `{"userId":%q,"removed":[],"externalAdded":[{"groupId":%q,"source":""}]}`, paul, partners))
		handWritten(t, forged, "group.external_changed", fmt.Appendf(nil, `{"principalId":%q,"after":true,"members":{"manual":["x"]}}`, partners))
		fs, out := rst.replay(forged, tw.copied, rst.changes)
		var got []journal.Outcome
		for _, r := range fs.Results {
			got = append(got, r.Outcome)
		}
		slices.Sort(got)
		want := []journal.Outcome{journal.AlreadyInEffect, journal.SubjectUnknown, journal.Skipped, journal.Skipped, journal.Skipped, journal.Skipped}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("outcomes %v, want %v\n%s", got, want, out)
		}
		if n := rst.number("SELECT count(*) FROM app_user WHERE external AND principal_id IN ($1::uuid, $2::uuid)", admin, paul); n != 0 {
			t.Errorf("%d people were marked by an entry that marks nobody", n)
		}
	})
}
