package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/malware"
	sigjob "github.com/guided-traffic/quader/internal/signatures/job"
	signjob "github.com/guided-traffic/quader/internal/signing/job"
)

// TestR_ARCH_016_EveryDeclaredKindIsRegisteredWithItsDeclaration: every kind a package declares, because a wake-up, a replay or a fix-up
// writes it with jobs.EnqueueTx outside the registry, is in the replica's registry with the declared queue, mode, attempts, priority and
// timeout, so the jobs those paths write and the ones Enqueue and the scheduler write are the same row (Q-ARCH-1392); a registration that
// differs panics while the registry is built, which this test reports. The malware scan, the two signature jobs and the signing job,
// whose wake-ups wrote ten attempts where the registration said three, have three. Every role builds the same registry (jobRegistry),
// so the role all stands for each. Unit, about 10 ms, no data.
func TestR_ARCH_016_EveryDeclaredKindIsRegisteredWithItsDeclaration(t *testing.T) {
	cfg := defaultConfig(t)
	sub, err := SubsystemsFor(config.RoleAll)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := func() (r *jobs.Registry, err error) {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("the registry is not built: %v", p)
			}
		}()
		return (&App{cfg: cfg, sub: sub}).jobRegistry()
	}()
	if err != nil {
		t.Fatal(err)
	}
	declared := jobs.Declared()
	if len(declared) == 0 {
		t.Fatal("no kind is declared")
	}
	for _, k := range declared {
		got, ok := reg.Kind(k.Name())
		want := k.Spec()
		switch {
		case !ok:
			t.Errorf("%s is declared and not registered: the jobs written without the registry would wait for no worker", k.Name())
		case got.Queue != want.Queue || got.DedupMode != want.DedupMode || got.MaxAttempts != want.MaxAttempts ||
			got.Priority != want.Priority || got.Timeout != want.Timeout || (got.Waits == nil) != (want.Waits == nil):
			t.Errorf("%s is registered with queue %s, mode %q, %d attempts, priority %d, timeout %s; declared with %s, %q, %d, %d, %s",
				k.Name(), got.Queue, got.DedupMode, got.MaxAttempts, got.Priority, got.Timeout,
				want.Queue, want.DedupMode, want.MaxAttempts, want.Priority, want.Timeout)
		}
	}
	for _, k := range []jobs.Kind{malware.ScanKind, sigjob.VerifyKind, sigjob.TrustKind, signjob.SigningKind} {
		if spec, _ := reg.Kind(k.Name()); spec.MaxAttempts != 3 {
			t.Errorf("%s has %d attempts, want 3 (R-MAL-004, R-SIG-011, R-SIG-012, R-SIG-049)", k.Name(), spec.MaxAttempts)
		}
	}
	// The kinds that wait for the object store are those nothing starts again once their attempts are used up (Q-STOR-15330).
	var waits []string
	for _, name := range reg.Kinds() {
		if spec, _ := reg.Kind(name); spec.Waits != nil {
			waits = append(waits, name)
		}
	}
	if want := []string{"apk-index", "conda-index", "deb-index", "nuget-nuspec-extract", "rpm-index", "rpm-remote-parse", "rubygems-index"}; !slices.Equal(waits, want) {
		t.Errorf("the kinds that wait for the object store are %v, want %v", waits, want)
	}
}
