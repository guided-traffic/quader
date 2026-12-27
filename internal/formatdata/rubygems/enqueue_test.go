package rubygems

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_GEMS_020_ARefusedCopyAsksForNoBuild: a copy's unit runs in a savepoint (Q-STOR-763): the build a refused one asked for goes with
// it, the one of the unit before it stays.
func TestR_GEMS_020_ARefusedCopyAsksForNoBuild(t *testing.T) {
	s := &Store{b: Builds{Jobs: jobs.DeclaredQueue{}}}
	tx := &meta.TxState{}
	s.listChanged(tx, 7)
	mark := tx.Mark()
	s.listChanged(tx, 8)
	tx.Discard(mark)
	c, _ := tx.Value(changedListsKey{}).(*changedLists)
	if c == nil || !slices.Equal(slices.Sorted(maps.Keys(c.repos)), []int64{7}) {
		t.Fatalf("the lists that ask for builds: %+v, want those of 7", c)
	}
}

// TestR_GEMS_020_AReadsBuildKeepsTheInterval: a read that finds the members moved on asks for the build after the rest of the interval
// since the last one; while one runs, after a whole interval, since the running one stores a build.
func TestR_GEMS_020_AReadsBuildKeepsTheInterval(t *testing.T) {
	for _, c := range []struct {
		rest    time.Duration
		running bool
		want    time.Duration
	}{{0, false, 0}, {40 * time.Second, false, 40 * time.Second}, {0, true, time.Minute}, {40 * time.Second, true, time.Minute}} {
		if got := requestDelay(c.rest, time.Minute, c.running); got != c.want {
			t.Errorf("rest %s, running %t: %s, want %s", c.rest, c.running, got, c.want)
		}
	}
}
