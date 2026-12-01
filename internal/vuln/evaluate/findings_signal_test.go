package evaluate

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

// txFake is a transaction that only the hook sees; the evaluation's statements are not run here.
type txFake struct{ meta.Tx }

// TestR_VULN_054_AWriteOfFindingsTellsTheHookOncePerRepository: every write helper of a run tells the hook of the repository it wrote in,
// so that vuln_findings is published after the commit; a run that writes many findings of one repository tells it once, a second
// repository once more, and a service without the hook tells nobody. Milliseconds, no data.
func TestR_VULN_054_AWriteOfFindingsTellsTheHookOncePerRepository(t *testing.T) {
	var told []int64
	tx := txFake{}
	s := &Service{o: Options{FindingsChanged: func(got meta.Tx, repoID int64) {
		if got != tx {
			t.Errorf("the hook was told of another transaction")
		}
		told = append(told, repoID)
	}}}
	r := &run{s: s, tx: tx}
	for _, repo := range []int64{12, 12, 13, 12, 13} {
		r.wrote(repo)
	}
	if !slices.Equal(told, []int64{12, 13}) {
		t.Errorf("told %v, want [12 13]", told)
	}
	s.changed(tx, 0)
	if told[len(told)-1] != 0 {
		t.Errorf("a write that names no repository told %v", told)
	}
	quiet := &run{s: &Service{}, tx: tx}
	quiet.wrote(12) // no hook: nothing to tell, and no panic
}
