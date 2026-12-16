package ci

import (
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/ci/claims"
)

// R-CI-017, Q-CI-70: the end of one mapping's contribution revokes a token only when no other contribution is
// live; otherwise the contribution leaves the bundle, and the owner's end passes the token to the longest remaining
// contribution with the expiry capped at its window.
func TestR_CI_017_AMappingsEndRevokesOnlyATokenWithoutAnotherLiveContribution(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	exp := now.Add(30 * time.Minute)
	at := func(d time.Duration) *time.Time { t := now.Add(d); return &t }
	contribution := func(name, tier string, end *time.Time) claims.FrozenMapping {
		m := claims.FrozenMapping{Ref: "ci:gitlab/" + name, ID: "id-" + name, Tier: tier, ExpiresAt: end, GrantVersion: 1}
		if tier != "system" {
			m.Project = &claims.FrozenProject{Key: tier[len("project:"):], ID: "p-" + name}
		}
		return m
	}
	web := contribution("web", "project:web", nil)
	shop := contribution("shop", "project:shop", nil)
	data := contribution("data", "project:data", at(20*time.Minute))
	shortShop := contribution("shop", "project:shop", at(10*time.Minute))
	sys := contribution("release", "system", nil)
	bundle := func(ms ...claims.FrozenMapping) claims.Frozen {
		f := claims.Frozen{Version: claims.FrozenVersion, Issuer: "gitlab", IssuerID: "issuer", RepositoryID: "1234"}
		for _, m := range ms {
			f.Add(m)
		}
		if err := f.Check(); err != nil {
			t.Fatal(err)
		}
		return f
	}
	allLive := map[string]liveMapping{}
	for _, n := range []string{"web", "shop", "data", "release"} {
		allLive["id-"+n] = liveMapping{principalID: "pr-" + n, grantVersion: 1}
	}
	without := func(id string, v liveMapping) map[string]liveMapping {
		out := map[string]liveMapping{}
		for k, l := range allLive {
			out[k] = l
		}
		if v.principalID == "" {
			delete(out, id)
		} else {
			out[id] = v
		}
		return out
	}
	for _, tc := range []struct {
		name      string
		f         claims.Frozen
		ended     string
		owner     string
		live      map[string]liveMapping
		revoke    bool
		changed   bool
		kept      []string
		newOwner  string
		expiresAt time.Time
	}{
		{
			name: "R-CI-017 the owner's end passes a two-project token to the other project", f: bundle(web, shop), ended: "id-web", owner: "pr-web",
			live: allLive, changed: true, kept: []string{"id-shop"}, newOwner: "pr-shop", expiresAt: exp,
		},
		{
			name: "R-CI-017 ownership passes to the longest remaining contribution, the expiry capped at its window", f: bundle(web, shortShop, data),
			ended: "id-web", owner: "pr-web", live: allLive, changed: true, kept: []string{"id-shop", "id-data"}, newOwner: "pr-data", expiresAt: *data.ExpiresAt,
		},
		{
			name: "R-CI-017 a tie goes to the first in evaluation order", f: bundle(web, shop, contribution("data", "project:data", nil)),
			ended: "id-web", owner: "pr-web", live: allLive, changed: true, kept: []string{"id-shop", "id-data"}, newOwner: "pr-shop", expiresAt: exp,
		},
		{
			name: "R-CI-017 a contribution beside the owner's leaves the bundle, owner and expiry stay", f: bundle(sys, web, shop),
			ended: "id-web", owner: "pr-release", live: allLive, changed: true, kept: []string{"id-release", "id-shop"}, newOwner: "pr-release", expiresAt: exp,
		},
		{
			name: "the system mapping's end passes the token to the project's contribution", f: bundle(sys, shortShop),
			ended: "id-release", owner: "pr-release", live: allLive, changed: true, kept: []string{"id-shop"}, newOwner: "pr-shop", expiresAt: *shortShop.ExpiresAt,
		},
		{name: "a token whose only contribution ends is revoked", f: bundle(web), ended: "id-web", owner: "pr-web", live: allLive, revoke: true},
		{
			name: "a contribution past its window is not live", f: bundle(web, contribution("shop", "project:shop", at(-time.Second))),
			ended: "id-web", owner: "pr-web", live: allLive, revoke: true,
		},
		{
			name: "a contribution whose mapping is disabled is not live", f: bundle(web, shop), ended: "id-web", owner: "pr-web",
			live: without("id-shop", liveMapping{}), revoke: true,
		},
		{
			name: "a contribution at an older grant version is not live", f: bundle(web, shop), ended: "id-web", owner: "pr-web",
			live: without("id-shop", liveMapping{principalID: "pr-shop", grantVersion: 2}), revoke: true,
		},
		{name: "a token that no longer carries the contribution is left as it is", f: bundle(sys, shop), ended: "id-web", owner: "pr-release", live: allLive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := endContribution(tc.f, tc.ended, tc.owner, exp, now, tc.live)
			if got.revoke != tc.revoke || got.changed != tc.changed {
				t.Fatalf("revoke %v changed %v, want %v %v", got.revoke, got.changed, tc.revoke, tc.changed)
			}
			if !tc.changed {
				return
			}
			if err := got.bundle.Check(); err != nil {
				t.Fatalf("the bundle written back fails its check: %v", err)
			}
			if !slices.Equal(got.bundle.MappingIDs, tc.kept) || got.owner != tc.newOwner || !got.expiresAt.Equal(tc.expiresAt) {
				t.Fatalf("kept %v owner %s expires %s, want %v %s %s", got.bundle.MappingIDs, got.owner, got.expiresAt, tc.kept, tc.newOwner, tc.expiresAt)
			}
		})
	}
}
