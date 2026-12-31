package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/vuln"
)

// R-VULN-011, Q-VULN-64190: an attempt of the evaluation and of a rescan has a limit in the replica's registry, so that one that hangs gives
// its slot of the queue default back. Unit, about 10 ms, no data.
func TestR_VULN_011_AnAttemptOfTheEvaluationHasALimit(t *testing.T) {
	sub, err := SubsystemsFor(config.RoleAll)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := (&App{cfg: defaultConfig(t), sub: sub}).jobRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{vuln.KindEvaluate, vuln.KindRescan} {
		if spec, ok := reg.Kind(kind); !ok || spec.Timeout <= 0 {
			t.Errorf("%s: registered %v, limit %s; want a limit", kind, ok, spec.Timeout)
		}
	}
	// The evaluation's requests stand in tables, so a waiting job can tell whether a checkpoint holds; a rescan waits for what the running
	// one may have passed.
	if e, r := vuln.EvaluateKind.Spec(), vuln.RescanKind.Spec(); !e.HandsOver || r.HandsOver {
		t.Errorf("the evaluation hands its checkpoint over: %v, a rescan %v; want the evaluation alone", e.HandsOver, r.HandsOver)
	}
}
