//go:build integration

package virtual

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// deleteRepo deletes a repository, detaching it from the virtual repositories that list it, with the confirmation token of a
// refusal or none.
func (r *replica) deleteRepo(key, token string) error {
	c := caller
	c.ConfirmShadowing = token
	_, err := r.svc.Delete(context.Background(), c, qr(key), true)
	return err
}

// lifecycle reads a repository's lifecycle from the table: the snapshot no longer addresses one being deleted.
func (r *replica) lifecycle(key string) string {
	r.t.Helper()
	var out string
	if err := r.db.InTx(context.Background(), func(tx meta.Tx) error {
		ptx, _ := postgres.Unwrap(tx)
		return ptx.QueryRow(context.Background(), `SELECT lifecycle FROM repositories WHERE key = $1`, key).Scan(&out)
	}); err != nil {
		r.t.Fatal(err)
	}
	return out
}

// TestR_REPO_048_DeletingARepositoryWhoseClaimsDecidedNamesAsksFirst is the shadowing check of a delete (Q-REPO-530): the delete
// of a local repository whose claims decided names that another local member of a virtual repository holds (a claim of scope
// members where the repository is a member, one of scope global everywhere) answers 409 with those names and leaves the
// repository as it was; the confirmed delete marks it for deletion and audits each name; a delete that frees no held name asks
// nothing. While the deletion job runs, the claims stay in the table and in routing (Q-REPO-106), and a first publish's check
// meets what serves the names once the repository is gone. One-version names; the remote member is the fake engine, the deletion
// job is queued and never runs.
func TestR_REPO_048_DeletingARepositoryWhoseClaimsDecidedNamesAsksFirst(t *testing.T) {
	e := newEnv(t)
	remote := vt.NewRemote()
	rec := &shadowEvents{}
	a := e.newReplica("virt-del", replicaOpts{grants: standardGrants(), remote: remote, recorder: rec})
	a.create("upstream", "remote", "")
	remote.Register(a.repo("upstream"))
	for _, k := range []string{"owner", "team", "sandbox", "lone"} {
		a.create(k, "local", `"local":{"autoClaim":false}`)
	}
	// Created empty, so neither create asks.
	a.create("all", "virtual", `"virtual":{"members":["owner","team","upstream"]}`)
	a.create("all2", "virtual", `"virtual":{"members":["sandbox","upstream"]}`)
	a.create("solo", "virtual", `"virtual":{"members":["lone","upstream"]}`)
	a.publish("team", "lodash", "1.0.0")
	a.publish("sandbox", "acme-b", "1.0.0")
	a.publish("lone", "lone-pkg", "1.0.0")
	if err := a.putClaims("owner", "", repository.ClaimEntry{Pattern: "lodash"}, repository.ClaimEntry{Pattern: "acme-*", Scope: repository.ScopeGlobal}); err != nil {
		t.Fatalf("adding claims asks nothing: %v", err)
	}
	if err := a.putClaims("lone", "", repository.ClaimEntry{Pattern: "lone-pkg"}); err != nil {
		t.Fatal(err)
	}
	rec.take()
	remote.SetPathState("upstream", "lodash", virtual.EntryState{Stored: true})
	remote.SetPathProbe("upstream", "acme-b", virtual.ProbeResult{Outcome: virtual.NotServed})

	t.Run("R-REPO-048 a delete that frees no held name asks nothing", func(t *testing.T) {
		a := a.at(t)
		if err := a.deleteRepo("lone", ""); err != nil {
			t.Fatalf("deleting the only local member that holds its claimed name: %v", err)
		}
		if got := a.lifecycle("lone"); got != string(repository.Deleting) || len(rec.take()) != 0 {
			t.Fatalf("lifecycle %s, or audited", got)
		}
	})

	t.Run("R-REPO-048 deleting a repository whose claims decided held names asks first, and the confirmed delete audits each name", func(t *testing.T) {
		a := a.at(t)
		claims := a.claimPatterns("owner")
		err := a.deleteRepo("owner", "")
		shadowed, unchecked := unconfirmed(t, err)
		if !slices.Equal(shadowed, []string{"acme-b", "lodash"}) || len(unchecked) != 0 {
			t.Fatalf("shadowed %v unchecked %v", shadowed, unchecked)
		}
		if d := detailOf(err); !strings.HasPrefix(d, "Deleting the repository would let the other members") {
			t.Fatalf("detail %q", d)
		}
		if a.lifecycle("owner") != string(repository.Active) || !slices.Contains(membersOf(t, a, "all"), "owner") ||
			!slices.Equal(a.claimPatterns("owner"), claims) || len(rec.take()) != 0 {
			t.Fatal("the refused delete changed the repository, its membership or its claims, or audited")
		}
		refusedOnce(t, a, "owner")
		withheld, _ := toldNothing()
		var out []repository.BatchDeleted
		undo := errors.New("undo")
		if err := a.svc.WithShadowing(context.Background(), withheld, func(c repository.Caller) error {
			return a.db.InTx(context.Background(), func(tx meta.Tx) error {
				var err error
				if out, err = a.svc.BatchDeleteTx(context.Background(), tx, c, "it", []string{"owner", "solo"}, true, nil); err != nil {
					return err
				}
				return undo
			})
		}); !errors.Is(err, undo) {
			t.Fatal(err)
		}
		change, _ := audit.RefusedBy(out[0].Err)
		if out[0].Err == nil || out[0].Err.Code != errs.CodeShadowingWithheld || !slices.Equal(change.Of, []audit.Changed{audit.OfRepository(qr("owner"))}) || out[1].Err != nil {
			t.Fatalf("in a batch: %+v, the change %v", out, change)
		}
		if err := a.deleteRepo("owner", errToken(t, err)); err != nil {
			t.Fatal(err)
		}
		if a.lifecycle("owner") != string(repository.Deleting) || slices.Contains(membersOf(t, a, "all"), "owner") {
			t.Fatal("the confirmed delete did not mark the repository or detach it")
		}
		evs := rec.take()
		if len(evs) != 2 || evs[0]["package"] != "lodash" || evs[0]["repository"] != "it/team" || evs[1]["package"] != "acme-b" ||
			evs[1]["repository"] != "it/sandbox" || evs[0]["change"] != "it/owner" || evs[1]["change"] != "it/owner" {
			t.Fatalf("events %v", evs)
		}
		by, _ := evs[1]["claimedBy"].([]any)
		if len(by) != 1 || by[0].(map[string]any)["repository"] != "it/owner" || by[0].(map[string]any)["virtual"] != "it/all2" {
			t.Fatalf("claimedBy %v", evs[1])
		}
	})

	t.Run("R-REPO-048 while the deletion job runs, a first publish is checked against what serves the name once the claims are gone", func(t *testing.T) {
		a := a.at(t)
		// The global claim acme-* of owner is still in the table and in routing; the check of a first publish of acme-c into
		// sandbox meets the remote member, which serves it beside sandbox once the row goes.
		ctx := context.Background()
		waitFor(t, "the exposure set without the claims of the repository being deleted", 10*time.Second, func() bool {
			set, _, err := a.routing.ExposureSet(ctx, a.repo("sandbox"), "acme-c")
			return err == nil && len(set) == 1 && set[0].Virtual.Name == qr("all2") && set[0].Remote.Name == qr("upstream")
		})
	})
}

// TestR_REPO_013_AVirtualRepositoryThatAnotherListsIsDetachedOrRefused: the delete of a virtual repository a second one lists answers
// 409 naming it, and with detach takes the repository out of its member list and pin rules in the transaction that removes the row
// (R-REPO-013). Its members leave the outer repository with it, their claims too, so a name one of them kept from another local member
// is asked about first, as a save of the outer member list asks (R-REPO-048). Seven rows and two one-version names.
func TestR_REPO_013_AVirtualRepositoryThatAnotherListsIsDetachedOrRefused(t *testing.T) {
	e := newEnv(t)
	rec := &shadowEvents{}
	a := e.newReplica("virt-nest", replicaOpts{grants: standardGrants(), remote: vt.NewRemote(), recorder: rec})
	a.create("owner", "local", `"local":{"autoClaim":false}`)
	a.create("team", "local", `"local":{"autoClaim":false}`)
	a.create("inner", "virtual", `"virtual":{"members":["owner"]}`)
	a.create("plain", "virtual", `"virtual":{"members":["owner"]}`)
	a.create("outer", "virtual", `"virtual":{"members":["inner","plain","team"],"pinning":{"rules":[{"packages":["pinned"],"members":["plain","team"]}]}}`)
	a.create("top", "virtual", `"virtual":{"members":["outer"]}`)
	a.publish("team", "lodash", "1.0.0")
	if err := a.putClaims("owner", "", repository.ClaimEntry{Pattern: "lodash"}); err != nil {
		t.Fatal(err)
	}
	rec.take()
	ctx := context.Background()

	t.Run("R-REPO-013 without detach the delete answers 409 and names the repository that lists it", func(t *testing.T) {
		_, err := a.svc.Delete(ctx, caller, qr("plain"), false)
		if ee, ok := errs.As(err); !ok || ee.Status() != 409 || ee.Code != errs.CodeRepositoryReferenced || !strings.Contains(ee.Detail, "outer") ||
			strings.Contains(ee.Detail, "top") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-REPO-013 with detach the row goes at once and the list, the pin rule and the version of the outer repository follow", func(t *testing.T) {
		before, err := a.svc.Get(ctx, qr("outer"))
		if err != nil {
			t.Fatal(err)
		}
		// inner still brings owner's claim into outer, so nothing falls to another member.
		if res, err := a.svc.Delete(ctx, caller, qr("plain"), true); err != nil || !res.Done {
			t.Fatalf("delete = %+v, %v", res, err)
		}
		after, err := a.svc.Get(ctx, qr("outer"))
		if err != nil {
			t.Fatal(err)
		}
		vs := after.Document.Virtual
		if !slices.Equal(vs.Members, []string{"inner", "team"}) || len(vs.Pinning.Rules) != 1 || !slices.Equal(vs.Pinning.Rules[0].Members, []string{"team"}) ||
			after.Repository.Version != before.Repository.Version+1 {
			t.Fatalf("outer = %+v at version %d, before %d", vs, after.Repository.Version, before.Repository.Version)
		}
		if _, err := a.svc.Get(ctx, qr("plain")); err == nil {
			t.Fatal("the deleted repository is still there")
		}
	})
	t.Run("R-REPO-048 a name a claim of its members kept from the outer repository's others is asked about first", func(t *testing.T) {
		a := a.at(t)
		err := a.deleteRepo("inner", "")
		if shadowed, unchecked := unconfirmed(t, err); !slices.Equal(shadowed, []string{"lodash"}) || len(unchecked) != 0 {
			t.Fatalf("shadowed %v unchecked %v", shadowed, unchecked)
		}
		if d := detailOf(err); !strings.HasPrefix(d, "Deleting the virtual repository would let the other members") {
			t.Fatalf("detail %q", d)
		}
		if !slices.Contains(membersOf(t, a, "outer"), "inner") || len(rec.take()) != 0 {
			t.Fatal("the refused delete detached the repository, or audited")
		}
		refusedOnce(t, a, "inner")
		if err := a.deleteRepo("inner", errToken(t, err)); err != nil {
			t.Fatal(err)
		}
		if got := membersOf(t, a, "outer"); !slices.Equal(got, []string{"team"}) {
			t.Fatalf("members = %v", got)
		}
		var in []string
		for _, ev := range rec.take() {
			if ev["package"] != "lodash" || ev["repository"] != "it/team" || ev["change"] != "it/inner" {
				t.Fatalf("event %v", ev)
			}
			by, _ := ev["claimedBy"].([]any)
			for _, p := range by {
				in = append(in, p.(map[string]any)["virtual"].(string))
			}
		}
		if slices.Sort(in); !slices.Equal(in, []string{"it/outer", "it/top"}) {
			t.Fatalf("audited in %v", in)
		}
	})
}

// TestR_REPO_013_AGlobalClaimIsDeletedWithTheRightThatRemovesIt: a repository with a claim of scope global is deleted by who may remove the
// claim (R-REPO-023, Q-AUTHZ-15370). A caller whose right ends at the project (Caller.Restricted) is refused before a
// reference or a name is told: with the patterns, without a name of another repository or a reference. The other caller is asked as for
// every claim. Seven rows, two one-version names.
func TestR_REPO_013_AGlobalClaimIsDeletedWithTheRightThatRemovesIt(t *testing.T) {
	e := newEnv(t)
	remote := vt.NewRemote()
	a := e.newReplica("virt-global", replicaOpts{grants: standardGrants(), remote: remote})
	a.create("upstream", "remote", "")
	remote.Register(a.repo("upstream"))
	for _, k := range []string{"reserve", "owner", "team", "plain"} {
		a.create(k, "local", `"local":{"autoClaim":false}`)
	}
	a.create("all", "virtual", `"virtual":{"members":["owner","team","plain","upstream"]}`)
	a.publish("team", "acme-b", "1.0.0")
	a.publish("team", "lodash", "1.0.0")
	global := func(patterns ...string) (out []repository.ClaimEntry) {
		for _, p := range patterns {
			out = append(out, repository.ClaimEntry{Pattern: p, Scope: repository.ScopeGlobal})
		}
		return out
	}
	for k, claims := range map[string][]repository.ClaimEntry{
		"reserve": global("corp-1", "corp-2", "corp-3", "corp-4", "corp-5", "corp-6", "corp-7"),
		"owner":   append(global("acme-*"), repository.ClaimEntry{Pattern: "lodash"}),
		"plain":   {{Pattern: "lodash"}},
	} {
		if err := a.putClaims(k, "", claims...); err != nil {
			t.Fatal(k, err)
		}
	}
	restricted := caller
	restricted.Restricted = true
	refused := func(t *testing.T, err error, key, patterns string) {
		t.Helper()
		a := a.at(t)
		ee, ok := errs.As(err)
		if !ok || ee.Status() != 403 || ee.Code != errs.CodeForbidden || len(ee.Extensions) != 0 {
			t.Fatalf("err = %v, want 403 forbidden", err)
		}
		if !strings.Contains(ee.Detail, patterns) || strings.Contains(ee.Detail, "acme-b") || strings.Contains(ee.Detail, "it/") {
			t.Fatalf("detail %q, want %s and no name of another repository", ee.Detail, patterns)
		}
		if got := a.lifecycle(key); got != string(repository.Active) || len(a.claimPatterns(key)) == 0 {
			t.Fatalf("%s is %s with the claims %v", key, got, a.claimPatterns(key))
		}
	}
	ctx := context.Background()

	t.Run("a claim nobody else holds a name of", func(t *testing.T) {
		_, err := a.at(t).svc.Delete(ctx, restricted, qr("reserve"), false)
		refused(t, err, "reserve", "(corp-1, corp-2, corp-3, corp-4, corp-5 and 2 more)")
	})
	t.Run("the refusal comes before a reference and before the names that would move", func(t *testing.T) {
		for _, detach := range []bool{false, true} {
			_, err := a.at(t).svc.Delete(ctx, restricted, qr("owner"), detach)
			refused(t, err, "owner", "(acme-*)")
		}
	})
	t.Run("claims of scope members ask that caller as every other", func(t *testing.T) {
		a := a.at(t)
		_, err := a.svc.Delete(ctx, restricted, qr("plain"), true)
		// owner's claim of the name stays in effect, so nothing moves.
		if err != nil || a.lifecycle("plain") != string(repository.Deleting) {
			t.Fatalf("err %v, lifecycle %s", err, a.lifecycle("plain"))
		}
	})
	t.Run("in a batch the key has its own refusal and the others go on", func(t *testing.T) {
		a := a.at(t)
		a.create("more", "local", "")
		var out []repository.BatchDeleted
		if err := a.db.InTx(ctx, func(tx meta.Tx) error {
			var err error
			out, err = a.svc.BatchDeleteTx(ctx, tx, restricted, "it", []string{"reserve", "more"}, false, nil)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if out[0].Err == nil {
			t.Fatal("the key with a global claim is deleted")
		}
		refused(t, out[0].Err, "reserve", "corp-1")
		if out[1].Err != nil || a.lifecycle("more") != string(repository.Deleting) {
			t.Fatalf("the other key: %v, lifecycle %s", out[1].Err, a.lifecycle("more"))
		}
	})
	t.Run("a caller who may remove the claim is shown the names and confirms them", func(t *testing.T) {
		a := a.at(t)
		err := a.deleteRepo("owner", "")
		if shadowed, _ := unconfirmed(t, err); !slices.Equal(shadowed, []string{"acme-b", "lodash"}) {
			t.Fatalf("shadowed %v", shadowed)
		}
		if err := a.deleteRepo("owner", errToken(t, err)); err != nil || a.lifecycle("owner") != string(repository.Deleting) {
			t.Fatalf("err %v, lifecycle %s", err, a.lifecycle("owner"))
		}
		if err := a.deleteRepo("reserve", ""); err != nil {
			t.Fatal(err)
		}
	})
}

// toldNothing is a caller who is told no name, and the changes its refusals hand over to be recorded (repository.Caller.Refused).
func toldNothing() (repository.Caller, *[]audit.RefusedChange) {
	c, got := caller, &[]audit.RefusedChange{}
	c.Told = func(context.Context, qname.Repo, string) bool { return false }
	c.Learn = func(context.Context, []qname.Repo) {}
	c.Refused = func(_ context.Context, change audit.RefusedChange) { *got = append(*got, change) }
	return c, got
}

// refusedOnce asserts that the delete of key by a caller who is told no name is refused and handed over once, with key alone (Q-AUTHZ-15550).
func refusedOnce(t *testing.T, a *replica, key string) {
	t.Helper()
	c, got := toldNothing()
	_, err := a.svc.Delete(context.Background(), c, qr(key), true)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeShadowingWithheld {
		t.Fatalf("err = %v, want shadowing_withheld", err)
	}
	if len(*got) != 1 || !slices.Equal((*got)[0].Of, []audit.Changed{audit.OfRepository(qr(key))}) || (*got)[0].Permission != "" {
		t.Fatalf("recorded %+v, want %s once", *got, key)
	}
}
