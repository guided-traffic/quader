//go:build integration

package virtual

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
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
