package evaluate

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

// countingRunner counts the transactions it is asked for and runs none.
type countingRunner struct {
	meta.Runner
	n int
}

func (c *countingRunner) InTx(context.Context, func(meta.Tx) error) error { c.n++; return nil }

// TestR_VULN_011_AJobLooksAgainOncePerRepository: the findings a job inserted or opened again are looked at in one transaction per repository; a
// run that wrote none, and one that collects none (the commit hook's, an image's) whatever it wrote, ask for none.
func TestR_VULN_011_AJobLooksAgainOncePerRepository(t *testing.T) {
	type wrote struct {
		repo     int64
		name, id string
	}
	for why, c := range map[string]struct {
		collects bool
		wrote    []wrote
		want     int
	}{
		"a job that wrote no such finding":                           {collects: true, want: 0},
		"a job, three packages of one repository and one of another": {collects: true, wrote: []wrote{{1, "a", "1"}, {1, "b", "2"}, {1, "a", "3"}, {1, "c", "4"}, {2, "a", "5"}}, want: 2},
		"the commit hook or an image":                                {wrote: []wrote{{1, "a", "1"}}, want: 0},
	} {
		var opened []openedFinding
		r := &run{}
		if c.collects {
			r.opened = &opened
		}
		for _, w := range c.wrote {
			r.open(w.repo, w.name, w.id)
		}
		runner := &countingRunner{}
		s := &Service{o: Options{Runner: runner}}
		if err := s.lookAgain(t.Context(), opened); err != nil || runner.n != c.want {
			t.Errorf("%s: %d transactions, %v, want %d", why, runner.n, err, c.want)
		}
	}
}
