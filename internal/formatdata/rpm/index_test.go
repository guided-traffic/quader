package rpm

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_RPM_021_AReindexOfAVirtualRepositoryMergesItsRootsAgain: a local and a virtual rpm repository keep an index of their own, which
// the reindex rebuilds, and a remote does not (R-REPO-016, Q-REPO-681); the reindex's arguments make the build of a virtual root whose
// inputs did not change merge and publish again, where an automatic build only records its check (Q-RPM-68). Unit, microseconds, no data.
func TestR_RPM_021_AReindexOfAVirtualRepositoryMergesItsRootsAgain(t *testing.T) {
	st := &Store{}
	for class, want := range map[repository.Class]bool{repository.Local: true, repository.Virtual: true, repository.Remote: false} {
		if got := st.KeepsIndex(&repository.Repository{Class: class, Format: "rpm"}); got != want {
			t.Errorf("KeepsIndex(%s) = %v, want %v", class, got, want)
		}
	}

	const fp = "inputs-1"
	long := strings.Repeat("f", inputsPart)
	built := q.RpmRootRow{Root: "el10/BaseOS/x86_64/os", ChangeSeq: 4, BuiltSeq: 4, Generation: 3, Inputs: fp}
	reindex, automatic := indexjob.Args{Reindex: true}.Normalized(), indexjob.Args{}.Normalized()
	for _, c := range []struct {
		name string
		row  q.RpmRootRow
		fp   string
		args indexjob.Args
		want bool // the build only records its check
	}{
		{"an automatic build of unchanged inputs", built, fp, automatic, true},
		{"a reindex of unchanged inputs", built, fp, reindex, false},
		{"an automatic build of changed inputs", built, "inputs-2", automatic, false},
		{"an automatic build whose members' generations were recorded before a member published", q.RpmRootRow{Root: built.Root, ChangeSeq: 4, BuiltSeq: 4, Generation: 3, Inputs: long + "earlier"}, long + "later", automatic, true},
		{"an automatic build of a root marked since", q.RpmRootRow{Root: built.Root, ChangeSeq: 5, BuiltSeq: 4, Generation: 3, Inputs: fp}, fp, automatic, false},
		{"an automatic build after one that failed", q.RpmRootRow{Root: built.Root, ChangeSeq: 4, BuiltSeq: 4, Generation: 3, State: indexjob.StateFailed, Inputs: fp}, fp, automatic, false},
		{"the first build", q.RpmRootRow{Root: built.Root, Inputs: fp}, fp, automatic, false},
	} {
		if got := inputsUnchanged(c.row, c.fp, c.args.Full); got != c.want {
			t.Errorf("%s: inputsUnchanged = %v, want %v", c.name, got, c.want)
		}
	}
}
