package virtual_test

import (
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// TestR_REPO_048_ConfigurationChangeReadsStoredStateFirstAndBoundsItsProbes holds the bounds of the shadowing check of a
// configuration change (Q-REPO-502): a name the remote member stores is answered without a probe, at most ConfigShadowProbes names
// are probed, and every name beyond the bound is unchecked, never "not served".
func TestR_REPO_048_ConfigurationChangeReadsStoredStateFirstAndBoundsItsProbes(t *testing.T) {
	rem := vt.NewRemote()
	rem.Register(remote)
	rem.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
	rem.SetPathState("npm-remote", "stored", virtual.EntryState{Stored: true})
	r, err := virtual.New(virtual.Options{
		Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: rem,
		Documents: func(_, name string) (string, bool) { return name, true },
	})
	if err != nil {
		t.Fatal(err)
	}
	v := vt.VirtualRepo(5, "npm-all", 7200, nil, local, remote)
	extra := 10
	cands := []repository.ShadowCandidate{{Virtual: v, Local: local, Name: "stored", Remotes: []repository.Repository{remote}}}
	for i := range virtual.ConfigShadowProbes + extra {
		cands = append(cands, repository.ShadowCandidate{Virtual: v, Local: local, Name: fmt.Sprintf("n-%03d", i), Remotes: []repository.Repository{remote}})
	}
	answers, err := r.ShadowAnswers(t.Context(), cands)
	if err != nil {
		t.Fatal(err)
	}
	count := map[repository.ShadowAnswer]int{}
	for _, a := range answers {
		count[a]++
	}
	if probes := rem.Count("probe:"); probes != virtual.ConfigShadowProbes {
		t.Fatalf("%d probes, want %d", probes, virtual.ConfigShadowProbes)
	}
	if count[repository.ShadowServed] != virtual.ConfigShadowProbes+1 || count[repository.ShadowUnchecked] != extra || len(answers) != len(cands) {
		t.Fatalf("answers %v", count)
	}
	if a := answers[repository.ShadowKey{Virtual: v.Name, Remote: idRemote, Name: "stored"}]; a != repository.ShadowServed {
		t.Fatalf("the stored name answered %v", a)
	}
	if rem.MaxInflight > 8 {
		t.Fatalf("%d probes ran at once", rem.MaxInflight)
	}
}
