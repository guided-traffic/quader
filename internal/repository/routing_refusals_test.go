package repository

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
)

// noClaims is a transaction runner that reads no claim.
type noClaims struct{ meta.Runner }

func (noClaims) InTx(context.Context, func(meta.Tx) error) error { return nil }

// TestR_ARCH_019_TheRefusalsOfARemoteReadTheClaimsOnce: RemoteRefusals reads the claims before it returns; its function answers from them
// also after they changed, without a second read. Unit, one claim.
func TestR_ARCH_019_TheRefusalsOfARemoteReadTheClaimsOnce(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("local", Local, "npmlike")
	remote := f.repo("remote", Remote, "npmlike")
	f.claim("local", "@acme/*", ScopeGlobal)
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	reads, on := 0, true
	rt := &Routing{
		run: noClaims{}, cat: f.cat, refusal: func() bool { return on }, log: slog.New(slog.DiscardHandler), loadHook: func() { reads++ },
	}
	rt.claims = cache.Register(reg, CacheClaims, cache.Options[struct{}, *claimIndex]{MaxEntries: 1, SafetyTTL: time.Hour, Areas: []string{cluster.AreaClaims}})
	rt.claims.Set(struct{}{}, buildClaimIndex(f.rows, rt.log))

	refused, err := rt.RemoteRefusals(t.Context(), remote, nil)
	if err != nil {
		t.Fatal(err)
	}
	rt.claims.Flush("changed")
	for name, want := range map[string]bool{"@acme/ui": true, "left-pad": false, "": false} {
		if got := refused(name); got != want {
			t.Errorf("refused(%q) = %v, want %v", name, got, want)
		}
	}
	if reads != 0 {
		t.Errorf("the function read the claims %d times", reads)
	}
	if again, err := rt.RemoteRefusals(t.Context(), remote, nil); err != nil || reads != 1 || again("@acme/ui") {
		t.Errorf("after the claims changed: %d reads, %v; want one and the claim gone", reads, err)
	}

	// The switch off, and a repository that is no remote, read no claim.
	rt.claims.Flush("changed")
	on = false
	if off, err := rt.RemoteRefusals(t.Context(), remote, nil); err != nil || off("@acme/ui") || reads != 1 {
		t.Errorf("with the refusal off: %d reads, %v", reads, err)
	}
	on = true
	if none, err := rt.RemoteRefusals(t.Context(), f.repos["local"], nil); err != nil || none("@acme/ui") || reads != 1 {
		t.Errorf("a local repository: %d reads, %v", reads, err)
	}
}
