//go:build integration

package backup

import (
	"context"
	"errors"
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

// TestR_HA_054_AnAccountYoungerThanTheBackupComesBackDisabled: a person whose account was created after t and then disabled by an
// administrator or by SCIM, or marked external, also at its creation, is in no backup. The replay creates the account again with its ID, name and sign-ins,
// disabled and without a group, so the next sign-in is refused instead of making a new active internal one, until an administrator enables
// the account, a user of SCIM's included. A dormant and a deleted account are not created, and neither is one whose name another account of
// the restored database holds or the configuration gives to the local administrator. One that was disabled and then deleted is created, and
// its line says to delete it again.
func TestR_HA_054_AnAccountYoungerThanTheBackupComesBackDisabled(t *testing.T) {
	tw := newTwin(t)
	src := tw.open(tw.src)
	ids, prov, ctx := newIdentity(t, src), provisioner(t, src), context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	on := true
	signIn := func(p *principal.PGProvisioner, name, sub string) error {
		_, err := p.SignIn(ctx, loginClaims(name, sub))
		return err
	}
	disable := func(name, reason string) {
		t.Helper()
		must(ids.manager.DisableUser(ctx, producerAdmin, name, principal.DisableOptions{Reason: reason}))
	}
	_, err := ids.manager.CreateGroup(ctx, producerAdmin, principal.NewGroup{Name: "everyone", AutoJoin: true})
	must(err)
	must(signIn(prov, "reused", "sub-before"))
	must(signIn(prov, "holder", "sub-moved"))
	src.ship(newMemStore())
	src.close()
	tw.snapshot() // t

	src = tw.open(tw.src)
	ids, prov = newIdentity(t, src), provisioner(t, src)
	for _, name := range []string{"late", "partner", "gone", "idle", "fired", twinLocalAdministrator} {
		must(signIn(prov, name, "sub-"+name))
	}
	disable("late", "admin")
	_, err = ids.manager.UpdateUser(ctx, producerAdmin, "partner", principal.UserPatch{External: &on, Expected: errs.AnyRevision})
	must(err)
	link := principal.PendingIdentity{Provider: "corp", Issuer: idpIssuer}
	_, err = ids.manager.CreateUser(ctx, producerAdmin, principal.NewUser{Name: "invited", External: true, Identities: []principal.PendingIdentity{link}})
	must(err)
	must(ids.manager.DeleteUser(ctx, producerAdmin, "gone"))
	disable("fired", "admin")
	fired := src.text("SELECT id::text FROM principal WHERE name = 'fired'")
	must(ids.manager.DeleteUser(ctx, producerAdmin, "fired"))
	disable(twinLocalAdministrator, "admin")
	disable("idle", "dormant")
	scimCaller := principal.Caller{Actor: producerAdmin.Actor, SCIM: true}
	sam, err := ids.manager.SCIMCreateUser(ctx, scimCaller, principal.SCIMUser{UserName: "sam", ExternalID: "e-sam"}, link)
	must(err)
	off := false
	_, err = ids.manager.SCIMUpdateUser(ctx, scimCaller, sam.ID, principal.SCIMUser{UserName: "sam", ExternalID: "e-sam", Active: &off})
	must(err)
	for name, sub := range map[string]string{"reused": "sub-after", "holder": "sub-moved"} {
		must(ids.manager.DeleteUser(ctx, producerAdmin, name))
		next := map[string]string{"reused": "reused", "holder": "successor"}[name]
		must(signIn(prov, next, sub))
		disable(next, "admin")
	}
	idOf := func(s *twinSide, name string) string {
		return s.text("SELECT coalesce((SELECT id::text FROM principal WHERE kind = 'user' AND name = $1), '')", name)
	}
	want := map[string]string{}
	for _, name := range []string{"late", "partner", "invited", "sam", "successor"} {
		want[name] = idOf(src, name)
	}
	want["fired"] = fired
	for name, named := range map[string]int64{"late": 1, "sam": 1, "idle": 0} {
		if n := src.number("SELECT count(*) FROM revocation_outbox WHERE event = 'user.disabled' AND entry->>'username' = $1 AND entry ? 'identities'", name); n != named {
			t.Errorf("%d entries of %s name its sign-ins, want %d", n, name, named)
		}
	}
	store := newMemStore()
	src.ship(store)
	if n := src.number("SELECT count(*) FROM audit_event WHERE action IN ('user.disabled', 'user.external_changed') AND details::text LIKE '%sub-%'"); n != 0 {
		t.Errorf("%d audit events name the provider's subject", n)
	}
	src.close()

	rst := tw.open(tw.restored)
	held := idOf(rst, "reused")
	_, printed := rst.replay(store, tw.copied, rst.changes)
	after, signs := newIdentity(t, rst).manager, provisioner(t, rst)
	for name, id := range want {
		if got := idOf(rst, name); got != id {
			t.Errorf("%s has the ID %q after the replay, want the source's %s", name, got, id)
			continue
		}
		if n := rst.number("SELECT count(*) FROM group_membership WHERE member_id = $1::uuid", id); n != 0 {
			t.Errorf("%s has %d memberships, want none", name, n)
		}
	}
	for _, name := range []string{"late", "partner", "invited", "sam", "successor", "fired"} {
		if err := signIn(signs, name, "sub-"+name); err == nil {
			t.Errorf("%s signs in after the restore", name)
		} else if name != "successor" && !errors.Is(err, principal.ErrUserDisabled) {
			t.Errorf("%s: %v, want the refusal of a disabled account", name, err)
		}
	}
	for _, name := range []string{"partner", "invited"} {
		if u, err := after.GetUser(ctx, name); err != nil || !u.External {
			t.Errorf("%s comes back external %v, %v", name, u.External, err)
		}
	}
	for _, name := range []string{"gone", "idle", twinLocalAdministrator} {
		if id := idOf(rst, name); id != "" {
			t.Errorf("%s was created", name)
		}
	}
	if id := idOf(rst, "reused"); id != held {
		t.Errorf("the restored account reused was replaced: %s, was %s", id, held)
	}
	if n := rst.number("SELECT count(*) FROM user_identity WHERE user_id = $1::uuid", want["successor"]); n != 0 {
		t.Error("a sign-in another account holds was linked")
	}
	for _, line := range []string{
		"late: the account is younger than the backup. It exists again, disabled, without groups and grants. Enable it if the person should sign in, and add them to their groups again.",
		"partner: the account is younger than the backup.",
		"sam: the account is younger than the backup. It exists again, disabled, without groups and grants. Enable it if the person should sign in",
		"fired: the account was deleted after the backup and is disabled here. Delete it again.",
		twinLocalAdministrator + ": the configuration gives this name to the local administrator, so nothing was created.",
		"reused: another account of the restored installation holds this name, so nothing was created. Look whether it is the same person's.",
		"A sign-in of this account belongs to another account now and was not linked.",
	} {
		if !strings.Contains(printed, line) {
			t.Errorf("the replay does not print %q:\n%s", line, printed)
		}
	}
	if strings.Contains(printed, "sub-") {
		t.Errorf("the replay prints the provider's subject:\n%s", printed)
	}

	t.Run("R-BAK-024 a second replay creates nothing again", func(t *testing.T) {
		rst := rst.at(t)
		users := rst.number("SELECT count(*) FROM app_user")
		if again, out := rst.replay(store, tw.copied, rst.changes); again.Counts[journal.Applied] != 0 || rst.number("SELECT count(*) FROM app_user") != users {
			t.Errorf("second replay: %v\n%s", again.Counts, out)
		}
	})
	t.Run("R-AUTH-044 an administrator enables the partner, who signs in and is external", func(t *testing.T) {
		if err := after.EnableUser(ctx, producerAdmin, "partner"); err != nil {
			t.Fatal(err)
		}
		if err := signIn(signs, "partner", "sub-partner"); err != nil {
			t.Fatal(err)
		}
		if u, err := after.GetUser(ctx, "partner"); err != nil || !u.IsExternal || u.ID != want["partner"] {
			t.Errorf("partner %+v, %v", u, err)
		}
	})
	t.Run("R-AUTH-039 the identity provider finds its user by the name and enables it only after an administrator did", func(t *testing.T) {
		in := principal.SCIMUser{UserName: "sam", ExternalID: "e-sam", Active: &off}
		_, err := after.SCIMCreateUser(ctx, scimCaller, in, link)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeAlreadyExists {
			t.Fatalf("a create of the name answers %v, want already_exists", err)
		}
		_, found, err := after.SCIMListUsers(ctx, principal.SCIMFilter{Attr: "userName", Value: "sam"}, 0, 10)
		if err != nil || len(found) != 1 || found[0].ID != sam.ID || found[0].Active {
			t.Fatalf("the provider finds %+v, %v", found, err)
		}
		update := func(active bool) (principal.SCIMUserRecord, error) {
			in.Active = &active
			return after.SCIMUpdateUser(ctx, scimCaller, sam.ID, in)
		}
		if u, err := update(false); err != nil || u.Active || u.ExternalID != "e-sam" {
			t.Errorf("active false: %+v, %v", u, err)
		}
		_, err = update(true)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeConflict {
			t.Errorf("active true before an administrator enabled the user answers %v, want conflict", err)
		}
		if u, err := after.GetUser(ctx, "sam"); err != nil || u.Status != principal.StatusDisabled {
			t.Errorf("sam is %v, %v; want disabled", u.Status, err)
		}
		if err := after.EnableUser(ctx, producerAdmin, "sam"); err != nil {
			t.Fatalf("an administrator enables sam: %v", err)
		}
		if u, err := update(true); err != nil || !u.Active {
			t.Errorf("active true after it: %+v, %v", u, err)
		}
	})
	t.Run("an entry that names no account, a broken one, or another principal's ID creates nobody", func(t *testing.T) {
		rst := rst.at(t)
		robot := seedAccount(rst, "robot")
		const ghost = "0192f1c4-0000-7000-8000-00000000dead"
		forged, users := newMemStore(), rst.number("SELECT count(*) FROM principal")
		handWritten(t, forged, "user.disabled", fmt.Appendf(nil, `{"principalId":%q,"disabledReason":"admin"}`, ghost))
		handWritten(t, forged, "user.disabled", fmt.Appendf(nil, `{"principalId":%q,"username":"ghost","disabledReason":"admin","origin":"root","identities":[]}`, ghost))
		handWritten(t, forged, "user.disabled", fmt.Appendf(nil, `{"principalId":%q,"username":"ghost","disabledReason":"admin","origin":"jit","identities":[]}`, robot))
		handWritten(t, forged, "user.external_changed", fmt.Appendf(nil, `{"principalId":%q,"name":"ghost","before":true,"after":false,"origin":"jit","identities":[]}`, ghost))
		fs, out := rst.replay(forged, tw.copied, rst.changes)
		if rst.number("SELECT count(*) FROM principal") != users || fs.Counts[journal.SubjectUnknown] != 3 || fs.Counts[journal.Skipped] != 1 {
			t.Errorf("counts %v\n%s", fs.Counts, out)
		}
	})
}
