package app

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/signing/job"
)

// TestR_SIG_049_OnlyTheRolesThatRunJobsBuildASigner: the area signing is on every role with the database, and its key holder, watcher and
// job are built where the role runs jobs (wireSigning keys them on Subsystems.JobLoops): worker and all, never api, packages or web; the
// role scanner builds no area of the infrastructure at all. Without a database the step builds nothing.
func TestR_SIG_049_OnlyTheRolesThatRunJobsBuildASigner(t *testing.T) {
	for role, signer := range map[string]bool{
		config.RoleAPI: false, config.RolePackages: false, config.RoleWeb: false, config.RoleWorker: true, config.RoleAll: true, config.RoleScanner: false,
	} {
		sub, err := SubsystemsFor(role)
		if err != nil {
			t.Fatal(err)
		}
		if sub.JobLoops != signer {
			t.Errorf("%s: JobLoops %v, want a signer %v", role, sub.JobLoops, signer)
		}
		if has := sub.Has(AreaSigning); has != (role != config.RoleScanner) {
			t.Errorf("%s: the area signing is built %v", role, has)
		}
	}
	a := &App{cfg: &config.Config{}}
	out, err := a.wireSigning(context.Background(), infra{})
	if err != nil || out.store != nil || out.keys != nil || out.job != nil {
		t.Errorf("without a database: %+v %v", out, err)
	}
}

// TestR_SIG_049_TheJobIsRegisteredWithTheSpecItsWakeUpsWrite: the kind signing is registered with job.KindSpec() and its handler, so a job
// that a commit or an identity's change wakes through jobs.EnqueueTx carries the task's three attempts, not the default ten, whose
// back-off reaches minutes. Unit, milliseconds.
func TestR_SIG_049_TheJobIsRegisteredWithTheSpecItsWakeUpsWrite(t *testing.T) {
	a := &App{cfg: &config.Config{}}
	r := jobs.NewRegistry()
	a.registerSigningJobs(r)
	spec, ok := r.Kind(job.KindSigning)
	want := job.KindSpec()
	if !ok || spec.Queue != want.Queue || spec.DedupMode != want.DedupMode || spec.MaxAttempts != want.MaxAttempts || want.MaxAttempts != 3 {
		t.Errorf("registered queue %s, mode %s, %d attempts; the wake-ups write queue %s, mode %s, %d attempts",
			spec.Queue, spec.DedupMode, spec.MaxAttempts, want.Queue, want.DedupMode, want.MaxAttempts)
	}
}
