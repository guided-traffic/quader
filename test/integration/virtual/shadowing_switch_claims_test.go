//go:build integration

package virtual

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// preset declares a preset repository of the test format in the project upstream, switched off, as the reconcile does.
func (r *replica) preset(key string) repository.Repository {
	r.t.Helper()
	decl := wellknown.Declaration{
		Key: key, Format: catalog.ID(vt.Format), Class: catalog.Remote, Kind: wellknown.KindPreset, DisplayName: key,
		URL: "https://" + key + ".example.test/", Level: wellknown.PresetLevel,
	}
	if err := r.db.InTx(context.Background(), func(tx meta.Tx) error {
		return r.svc.UpstreamStore(tx).Create(context.Background(), decl)
	}); err != nil {
		r.t.Fatalf("preset %s: %v", key, err)
	}
	rep, err := r.reader.ByName(context.Background(), qname.Repo{Project: wellknown.ProjectKey, Key: key})
	if err != nil {
		r.t.Fatal(err)
	}
	return rep
}

func (r *replica) upstreamState(key string) wellknown.State {
	r.t.Helper()
	it, err := r.svc.UpstreamItem(context.Background(), key)
	if err != nil {
		r.t.Fatal(err)
	}
	return it.State
}

// detailOf is the sentence of a refusal.
func detailOf(err error) string {
	e, _ := errs.As(err)
	if e == nil {
		return ""
	}
	return e.Detail
}

// switchOn switches a well-known repository on with the confirmation token of a refusal or none.
func (r *replica) switchOn(key, token string) error {
	c := caller
	c.ConfirmShadowing = token
	_, err := r.svc.SetUpstreamState(context.Background(), c, key, true)
	return err
}

// switchAllOn runs Switch all on with the confirmation token of a refusal or none, under the shadowing check as the API runs it.
func (r *replica) switchAllOn(token string) error {
	c := caller
	c.ConfirmShadowing = token
	return r.svc.WithShadowing(context.Background(), c, func(c repository.Caller) error {
		return r.db.InTx(context.Background(), func(tx meta.Tx) error {
			_, _, err := r.svc.SwitchOnAllUpstreamTx(context.Background(), tx, c)
			return err
		})
	})
}

// TestR_REPO_048_SwitchingOnAWellKnownRepositoryAsksFirst is the shadowing check of the switch of a well-known repository
// (Q-REPO-502): switching on a preset repository that a virtual repository lists beside a local member answers 409 with the names
// and leaves it off, a stale confirmation is asked again, the confirmed switch audits each name, and Switch all on asks once over
// the names of every repository it switches on. Two or three one-version names; the remote members are the fake engine.
func TestR_REPO_048_SwitchingOnAWellKnownRepositoryAsksFirst(t *testing.T) {
	e := newEnv(t)
	remote := vt.NewRemote()
	rec := &shadowEvents{}
	a := e.newReplica("virt-a", replicaOpts{grants: standardGrants(), remote: remote, recorder: rec, presets: []catalog.UpstreamPreset{
		{ID: "pubreg", DisplayName: "pubreg", URL: "https://pubreg.example.test/", Default: true}, // what preset declares
	}})
	a.create("team-local", "local", `"local":{"autoClaim":false}`)
	for _, n := range []string{"lodash", "left-pad", "internal-x"} {
		a.publish("team-local", n, "1.0.0")
	}
	remote.Register(a.preset("pubreg"), a.preset("otherreg"))
	remote.SetPathState("pubreg", "lodash", virtual.EntryState{Stored: true})
	remote.SetPathProbe("pubreg", "left-pad", virtual.ProbeResult{Outcome: virtual.Served})
	remote.SetPathProbe("otherreg", "internal-x", virtual.ProbeResult{Outcome: virtual.Served})
	// A member that is off is a placeholder: the virtual repositories are created without a question.
	a.create("all", "virtual", `"virtual":{"members":["team-local","upstream/pubreg"]}`)
	a.create("other", "virtual", `"virtual":{"members":["team-local","upstream/otherreg"]}`)

	t.Run("R-REPO-048 switching on a well-known repository a virtual repository lists beside a local member asks first", func(t *testing.T) {
		a := a.at(t)
		err := a.switchOn("pubreg", "")
		shadowed, unchecked := unconfirmed(t, err)
		if !slices.Equal(shadowed, []string{"left-pad", "lodash"}) || len(unchecked) != 0 {
			t.Fatalf("shadowed %v unchecked %v", shadowed, unchecked)
		}
		// The refusal says what answers for the names: the registry, beside the local packages.
		if d := detailOf(err); !strings.HasPrefix(d, "Switching on upstream/pubreg would let it answer for those names") {
			t.Fatalf("detail %q", d)
		}
		if st := a.upstreamState("pubreg"); st != wellknown.StateNotSwitchedOn || len(rec.take()) != 0 {
			t.Fatalf("the refused switch left %s or audited", st)
		}
		// The confirmation covers the names shown: once the registry serves internal-x as well, it confirms nothing.
		token := errToken(t, err)
		remote.SetPathProbe("pubreg", "internal-x", virtual.ProbeResult{Outcome: virtual.Served})
		again := a.switchOn("pubreg", token)
		if shadowed, _ := unconfirmed(t, again); !slices.Equal(shadowed, []string{"internal-x", "left-pad", "lodash"}) || errToken(t, again) == token {
			t.Fatalf("a stale confirmation: shadowed %v", shadowed)
		}
		if st := a.upstreamState("pubreg"); st != wellknown.StateNotSwitchedOn || len(rec.take()) != 0 {
			t.Fatalf("a stale confirmation switched it %s or audited", st)
		}
		remote.SetPathProbe("pubreg", "internal-x", virtual.ProbeResult{Outcome: virtual.NotServed})
		if err := a.switchOn("pubreg", ""); err != nil {
			if err = a.switchOn("pubreg", errToken(t, err)); err != nil {
				t.Fatal(err)
			}
		}
		if st := a.upstreamState("pubreg"); st != wellknown.StateActive {
			t.Fatalf("the confirmed switch left %s", st)
		}
		evs := rec.take()
		if len(evs) != 2 || evs[0]["package"] != "left-pad" || evs[1]["package"] != "lodash" || evs[0]["change"] != "upstream/pubreg" ||
			evs[0]["repository"] != "it/team-local" {
			t.Fatalf("events %v", evs)
		}
		exp, _ := evs[1]["exposure"].([]any)
		if len(exp) != 1 || exp[0].(map[string]any)["remote"] != "upstream/pubreg" || exp[0].(map[string]any)["virtual"] != "it/all" {
			t.Fatalf("exposure %v", evs[1]["exposure"])
		}
	})

	t.Run("R-REPO-048 switching off asks nothing, and Switch all on asks once over the names of every repository it switches on", func(t *testing.T) {
		a := a.at(t)
		if _, err := a.svc.SetUpstreamState(context.Background(), caller, "pubreg", false); err != nil {
			t.Fatalf("switching off: %v", err)
		}
		err := a.switchAllOn("")
		if shadowed, _ := unconfirmed(t, err); !slices.Equal(shadowed, []string{"internal-x", "left-pad", "lodash"}) {
			t.Fatalf("shadowed %v", shadowed)
		}
		if d := detailOf(err); !strings.HasPrefix(d, "Switching on upstream/otherreg, upstream/pubreg would let them answer") {
			t.Fatalf("detail %q", d)
		}
		if a.upstreamState("pubreg") == wellknown.StateActive || a.upstreamState("otherreg") == wellknown.StateActive {
			t.Fatal("the refused switch of all switched one on")
		}
		if err := a.switchAllOn(errToken(t, err)); err != nil {
			t.Fatal(err)
		}
		evs := rec.take()
		changes := map[string]string{}
		for _, ev := range evs {
			changes[ev["package"].(string)] = ev["change"].(string)
		}
		if len(evs) != 3 || changes["internal-x"] != "upstream/otherreg" || changes["lodash"] != "upstream/pubreg" {
			t.Fatalf("events %v", evs)
		}
	})

	t.Run("R-REPO-048 another address of a switched-on registry asks for every name behind a local package, and so does the reset", func(t *testing.T) {
		a := a.at(t)
		held := []string{"internal-x", "left-pad", "lodash"}
		stored := func() string {
			t.Helper()
			it, err := a.svc.UpstreamItem(context.Background(), "pubreg")
			if err != nil {
				t.Fatal(err)
			}
			return it.Address.URL
		}
		set := func(url, token string) error {
			c := caller
			c.ConfirmShadowing = token
			_, err := a.svc.SetUpstreamAddress(context.Background(), c, "pubreg", repository.MatchAny(), repository.UpstreamAddressInput{URL: &url})
			return err
		}
		reset := func(token string) error {
			c := caller
			c.ConfirmShadowing = token
			_, err := a.svc.ResetUpstreamAddress(context.Background(), c, "pubreg", repository.MatchAny(), false)
			return err
		}
		asks := func(err error, was string) string {
			t.Helper()
			shadowed, unchecked := unconfirmed(t, err)
			if len(shadowed) != 0 || !slices.Equal(unchecked, held) || stored() != was || len(rec.take()) != 0 {
				t.Fatalf("shadowed %v unchecked %v, %s stored or audited", shadowed, unchecked, stored())
			}
			if d := detailOf(err); !strings.HasPrefix(d, "The change gives upstream/pubreg another upstream address.") {
				t.Fatalf("detail %q", d)
			}
			return errToken(t, err)
		}
		stores := func(err error, want string) {
			t.Helper()
			if err != nil || stored() != want {
				t.Fatalf("%v, %s stored; want %s", err, stored(), want)
			}
			var names []string
			for _, ev := range rec.take() {
				if ev["change"] != "upstream/pubreg" {
					t.Fatalf("event %v", ev)
				}
				names = append(names, ev["package"].(string))
			}
			slices.Sort(names)
			if !slices.Equal(names, held) {
				t.Fatalf("audited %v", names)
			}
		}
		const own, mirror, third = "https://pubreg.example.test/", "https://mirror.example.test/", "https://third.example.test/"
		toMirror := asks(set(mirror, ""), own)
		stores(set(mirror, toMirror), mirror)
		// A confirmation counts for the address it was made for.
		toOwn := asks(reset(toMirror), mirror)
		asks(set(third, toOwn), mirror)
		stores(reset(toOwn), own)

		// The address a release brings asks nothing, and neither does one of a registry that is off.
		decl := wellknown.Declaration{Key: "pubreg", Format: catalog.ID(vt.Format), URL: third}
		if err := a.db.InTx(context.Background(), func(tx meta.Tx) error {
			return a.svc.UpstreamStore(tx).Write(context.Background(), decl, wellknown.Write{Address: true})
		}); err != nil || stored() != third {
			t.Fatalf("the reconcile's address: %v, %s stored", err, stored())
		}
		if _, err := a.svc.SetUpstreamState(context.Background(), caller, "pubreg", false); err != nil {
			t.Fatal(err)
		}
		if err := set(mirror, ""); err != nil || stored() != mirror || len(rec.take()) != 0 {
			t.Fatalf("an address of a registry that is off: %v, %s stored, or audited", err, stored())
		}
	})
}

// putClaims replaces the manual claims of a repository with the confirmation token of a refusal or none.
func (r *replica) putClaims(key, token string, claims ...repository.ClaimEntry) error {
	c := caller
	c.ConfirmShadowing = token
	_, err := r.svc.PutClaims(context.Background(), c, qr(key), repository.MatchAny(), repository.ClaimInput{Claims: claims}, allowGlobal)
	return err
}

func (r *replica) claimPatterns(key string) []string {
	r.t.Helper()
	set, err := r.svc.Claims(context.Background(), qr(key), true)
	if err != nil {
		r.t.Fatal(err)
	}
	var out []string
	for _, c := range set.Claims {
		out = append(out, c.Pattern+"/"+c.Scope)
	}
	slices.Sort(out)
	return out
}

// TestR_REPO_048_RemovingAClaimAsksFirst is the shadowing check of a write of claims (Q-REPO-502): removing a claim that kept a
// held name from a virtual repository's remote member answers 409 with the name and keeps the claim, a stale confirmation is asked
// again, the confirmed write audits each name; narrowing a global claim asks for the names a local repository of another virtual
// repository then serves; a removal that frees no held name asks nothing. One-version names; the remote member is the fake engine.
func TestR_REPO_048_RemovingAClaimAsksFirst(t *testing.T) {
	e := newEnv(t)
	remote := vt.NewRemote()
	rec := &shadowEvents{}
	a := e.newReplica("virt-a", replicaOpts{grants: standardGrants(), remote: remote, recorder: rec})
	a.create("upstream", "remote", "")
	remote.Register(a.repo("upstream"))
	a.create("team-local", "local", `"local":{"autoClaim":false}`)
	a.create("sandbox", "local", `"local":{"autoClaim":false}`)
	// Created empty, so neither create asks.
	a.create("all", "virtual", `"virtual":{"members":["team-local","upstream"]}`)
	a.create("all2", "virtual", `"virtual":{"members":["sandbox","upstream"]}`)
	for _, n := range []string{"lodash", "left-pad"} {
		a.publish("team-local", n, "1.0.0")
	}
	a.publish("sandbox", "acme-b", "1.0.0")
	all := []repository.ClaimEntry{{Pattern: "lodash"}, {Pattern: "left-pad"}, {Pattern: "acme-*", Scope: repository.ScopeGlobal}, {Pattern: "unused-*"}}
	if err := a.putClaims("team-local", "", all...); err != nil {
		t.Fatalf("adding claims asks nothing: %v", err)
	}
	rec.take()
	remote.SetPathState("upstream", "lodash", virtual.EntryState{Stored: true})
	remote.SetPathProbe("upstream", "left-pad", virtual.ProbeResult{Outcome: virtual.NotServed})
	remote.SetPathProbe("upstream", "acme-b", virtual.ProbeResult{Outcome: virtual.NotServed})
	kept := []repository.ClaimEntry{{Pattern: "acme-*", Scope: repository.ScopeGlobal}, {Pattern: "unused-*"}}
	before := a.claimPatterns("team-local")

	t.Run("R-REPO-048 a removal that frees no held name asks nothing", func(t *testing.T) {
		a := a.at(t)
		if err := a.putClaims("team-local", "", all[:3]...); err != nil {
			t.Fatalf("removing unused-*: %v", err)
		}
		if err := a.putClaims("team-local", "", all...); err != nil {
			t.Fatal(err)
		}
		before = a.claimPatterns("team-local")
		rec.take()
	})

	t.Run("R-REPO-048 removing a claim that kept a held name from a remote member asks first", func(t *testing.T) {
		a := a.at(t)
		err := a.putClaims("team-local", "", kept...)
		shadowed, unchecked := unconfirmed(t, err)
		if !slices.Equal(shadowed, []string{"lodash"}) || len(unchecked) != 0 {
			t.Fatalf("shadowed %v unchecked %v", shadowed, unchecked)
		}
		if d := detailOf(err); !strings.HasPrefix(d, "Removing or narrowing the claim would let the other members") {
			t.Fatalf("detail %q", d)
		}
		if got := a.claimPatterns("team-local"); !slices.Equal(got, before) || len(rec.take()) != 0 {
			t.Fatalf("the refused write stored claims %v or audited", got)
		}
		// The confirmation covers the names shown: once the upstream serves left-pad as well, it confirms nothing.
		token := errToken(t, err)
		remote.SetPathProbe("upstream", "left-pad", virtual.ProbeResult{Outcome: virtual.Served})
		again := a.putClaims("team-local", token, kept...)
		if shadowed, _ := unconfirmed(t, again); !slices.Equal(shadowed, []string{"left-pad", "lodash"}) || errToken(t, again) == token {
			t.Fatalf("a stale confirmation: shadowed %v", shadowed)
		}
		if got := a.claimPatterns("team-local"); !slices.Equal(got, before) || len(rec.take()) != 0 {
			t.Fatalf("a stale confirmation stored claims %v or audited", got)
		}
		if err := a.putClaims("team-local", errToken(t, again), kept...); err != nil {
			t.Fatal(err)
		}
		evs := rec.take()
		if len(evs) != 2 || evs[0]["package"] != "left-pad" || evs[1]["package"] != "lodash" || evs[0]["change"] != "it/team-local" ||
			evs[0]["repository"] != "it/team-local" {
			t.Fatalf("events %v", evs)
		}
		exp, _ := evs[1]["exposure"].([]any)
		if len(exp) != 1 || exp[0].(map[string]any)["remote"] != "it/upstream" || exp[0].(map[string]any)["virtual"] != "it/all" {
			t.Fatalf("exposure %v", evs[1]["exposure"])
		}
	})

	t.Run("R-REPO-048 narrowing a global claim asks for what a local member of another virtual repository then serves", func(t *testing.T) {
		narrowed := []repository.ClaimEntry{{Pattern: "acme-*", Scope: repository.ScopeMembers}, {Pattern: "unused-*"}}
		err := a.putClaims("team-local", "", narrowed...)
		if shadowed, _ := unconfirmed(t, err); !slices.Equal(shadowed, []string{"acme-b"}) {
			t.Fatalf("shadowed %v", shadowed)
		}
		if err := a.putClaims("team-local", errToken(t, err), narrowed...); err != nil {
			t.Fatal(err)
		}
		evs := rec.take()
		if len(evs) != 1 || evs[0]["repository"] != "it/sandbox" || evs[0]["change"] != "it/team-local" {
			t.Fatalf("events %v", evs)
		}
		by, _ := evs[0]["claimedBy"].([]any)
		if len(by) != 1 || by[0].(map[string]any)["repository"] != "it/team-local" || by[0].(map[string]any)["virtual"] != "it/all2" {
			t.Fatalf("claimedBy %v", evs[0])
		}
	})
}
