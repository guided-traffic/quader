package report

import (
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_UI_190_TheFindingsOfTheMainAreaLeaveOutARegistryThatIsOff: the snapshot a view of the main area builds its scope on leaves
// out the repositories it is told to (the registries of the project upstream that are off, api-and-ui.md Q-UI-2396), keeps the
// revision of the anonymous answers' cache, and an administrator still reads every repository it holds, so the advisory page answers
// it as before (Q-VULN-341). The snapshot itself is unchanged. Microseconds, no database.
func TestR_UI_190_TheFindingsOfTheMainAreaLeaveOutARegistryThatIsOff(t *testing.T) {
	on := repository.Repository{ID: "11", Name: qr("npm-on"), Class: repository.Remote, Format: "npm"}
	off := repository.Repository{ID: "12", Name: qr("npm-off"), Class: repository.Remote, Format: "npm", Disabled: true}
	sn := newSnapshot([]repository.Repository{on, off})
	sn.revision = "r1"
	part := sn.Without(func(r repository.Repository) bool { return r.Disabled })
	if got := part.Topo.Physical(); len(got) != 1 || got[0] != 11 {
		t.Errorf("physical %v, want only npm-on", got)
	}
	if part.revision != "r1" || len(sn.Repos) != 2 || len(sn.Topo.Physical()) != 2 {
		t.Errorf("revision %q, the snapshot's repositories %d: want r1 and the snapshot unchanged", part.revision, len(sn.Repos))
	}
	if same := sn.Without(func(repository.Repository) bool { return false }); same != sn {
		t.Error("a snapshot without nothing to leave out is not the snapshot itself")
	}
	sc, err := (&Service{cfg: Config{MaxScopeRows: 1000}}).build(part, Caller{Reads: readsAll{}}, nil, false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !sc.ReadsEveryRepository() || len(sc.Whole) != 1 || sc.Whole[0] != 11 {
		t.Errorf("reads every repository %v, whole %v: want true and npm-on", sc.ReadsEveryRepository(), sc.Whole)
	}
}
