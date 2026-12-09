package app

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
)

// TestR_HA_054_TheShipperHasAQueueOfItsOwn: the replica's registry puts the revocation journal's shipper, and nothing else, in the
// queue journal, whose slots are jobs.workers.journal (1 by default), so an access removal reaches object storage within the ship
// interval and never waits behind an hours-long task of the queue maintenance (the orphan sweep, gc-full, the scrub) or a dispatcher
// (Q-HA-544, H-37). The queue is claimed wherever maintenance is: by a process of the default configuration, and by the chart's main
// worker when a pool takes maintenance (its exclude list, R-HA-062). Every role registers the same kinds (jobRegistry), so the role
// all stands for each. Unit, about 10 ms, no data.
func TestR_HA_054_TheShipperHasAQueueOfItsOwn(t *testing.T) {
	cfg := defaultConfig(t)
	sub, err := SubsystemsFor(config.RoleAll)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := (&App{cfg: cfg, sub: sub}).jobRegistry()
	if err != nil {
		t.Fatal(err)
	}
	var inJournal []string
	for _, k := range reg.Kinds() {
		if spec, _ := reg.Kind(k); spec.Queue == jobs.QueueJournal {
			inJournal = append(inJournal, k)
		}
	}
	if want := []string{jobs.KindRevocationJournalShip}; !slices.Equal(inJournal, want) {
		t.Errorf("the queue %s holds %v, want %v", jobs.QueueJournal, inJournal, want)
	}
	if n, ok := cfg.Jobs.Workers.Count(jobs.QueueJournal); !ok || n != 1 {
		t.Errorf("jobs.workers.%s = %d, %v; want 1", jobs.QueueJournal, n, ok)
	}
	if !cfg.Jobs.Claims("maintenance") || !cfg.Jobs.Claims(jobs.QueueJournal) {
		t.Errorf("a process of the default configuration claims %v, want maintenance and %s", cfg.Jobs.ClaimedQueues(), jobs.QueueJournal)
	}
	mainWorker := config.Jobs{ExcludeQueues: []string{"maintenance"}}
	if !mainWorker.Claims(jobs.QueueJournal) {
		t.Errorf("the main worker beside a pool of maintenance claims %v, want %s among them", mainWorker.ClaimedQueues(), jobs.QueueJournal)
	}
}
