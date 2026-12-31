package app

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	condadata "github.com/guided-traffic/quader/internal/formatdata/conda"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
)

// TestR_ARCH_016_TheContentsReadsHaveAQueueOfTheirOwn: the replica's registry puts the reads of a stored package's contents, and
// nothing else, in the queue contents, whose slots are jobs.workers.contents (4 by default), so uploads delay only other contents
// reads, never the catalogue or the badges in the queue default (Q-ARCH-1079). Every role registers the same kinds (jobRegistry), so
// the role all stands for each. Unit, about 10 ms, no data.
func TestR_ARCH_016_TheContentsReadsHaveAQueueOfTheirOwn(t *testing.T) {
	cfg := defaultConfig(t)
	sub, err := SubsystemsFor(config.RoleAll)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := (&App{cfg: cfg, sub: sub}).jobRegistry()
	if err != nil {
		t.Fatal(err)
	}
	var inContents []string
	for _, k := range reg.Kinds() {
		spec, _ := reg.Kind(k)
		if spec.Queue == "contents" {
			inContents = append(inContents, k)
		}
	}
	slices.Sort(inContents)
	if want := []string{condadata.LinkScriptsJobKind, debdata.ContentsJobKind}; !slices.Equal(inContents, want) {
		t.Errorf("the queue contents holds %v, want %v", inContents, want)
	}
	for _, k := range []string{KindBastionCatalogue, KindStatusBadges} {
		if spec, _ := reg.Kind(k); spec.Queue != "default" {
			t.Errorf("%s is in the queue %q, want default", k, spec.Queue)
		}
	}
	if n, ok := cfg.Jobs.Workers.Count("contents"); !ok || n != 4 {
		t.Errorf("jobs.workers.contents = %d, %v; want 4", n, ok)
	}
}
