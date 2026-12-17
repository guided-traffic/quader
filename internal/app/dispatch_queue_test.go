package app

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cleanup"
	"github.com/guided-traffic/quader/internal/config"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// TestR_ARCH_016_TheDispatchersHaveAQueueOfTheirOwn: the replica's registry puts the five tasks that queue other queues' work every
// minute, and nothing else, in the queue dispatch, whose slots are jobs.workers.dispatch (1 by default), so an hours-long task of the
// queue maintenance never holds back the mirror passes, the download queues, the cleanup runs and the Debian and RPM index builds that are due
// (Q-ARCH-1106); the orphan sweep, gc-full and the scrub stay in maintenance. Every role registers the same kinds (jobRegistry), so
// the role all stands for each. Unit, about 10 ms, no data.
func TestR_ARCH_016_TheDispatchersHaveAQueueOfTheirOwn(t *testing.T) {
	cfg := defaultConfig(t)
	sub, err := SubsystemsFor(config.RoleAll)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := (&App{cfg: cfg, sub: sub}).jobRegistry()
	if err != nil {
		t.Fatal(err)
	}
	var inDispatch []string
	for _, k := range reg.Kinds() {
		spec, _ := reg.Kind(k)
		if spec.Queue == "dispatch" {
			inDispatch = append(inDispatch, k)
		}
	}
	slices.Sort(inDispatch)
	want := []string{cleanup.TaskDispatch, debdata.RefreshTaskName, rpmdata.RefreshTaskName, mirror.KindDispatch, remotecuration.TaskDispatch}
	slices.Sort(want)
	if !slices.Equal(inDispatch, want) {
		t.Errorf("the queue dispatch holds %v, want %v", inDispatch, want)
	}
	for _, k := range []string{blob.SweepTask, "gc-full", TaskScrub} {
		if spec, _ := reg.Kind(k); spec.Queue != "maintenance" {
			t.Errorf("%s is in the queue %q, want maintenance", k, spec.Queue)
		}
	}
	if n, ok := cfg.Jobs.Workers.Count("dispatch"); !ok || n != 1 {
		t.Errorf("jobs.workers.dispatch = %d, %v; want 1", n, ok)
	}
}
