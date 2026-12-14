package items

import (
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_022_OnlyALocalRepositorysRemovalThatAskedGoesToTheTrash: the decision of Q-STOR-745: the caller asked (a person's
// delete or overwrite, a cleanup rule), the repository is local and the trash can is on.
func TestR_STOR_022_OnlyALocalRepositorysRemovalThatAskedGoesToTheTrash(t *testing.T) {
	for _, c := range []struct {
		asked   bool
		class   string
		enabled bool
		want    bool
	}{
		{true, "local", true, true},
		{false, "local", true, false},
		{true, "local", false, false},
		{true, "remote", true, false},
		{true, "virtual", true, false},
	} {
		if got := trashes(c.asked, c.class, c.enabled); got != c.want {
			t.Errorf("trashes(%v, %q, %v) = %v, want %v", c.asked, c.class, c.enabled, got, c.want)
		}
	}
}

// TestR_STOR_022_TheRetentionIsZeroTo365Days: Q-STOR-749: a retention outside 0 to 365 days is a 422 naming /trash/retentionDays.
func TestR_STOR_022_TheRetentionIsZeroTo365Days(t *testing.T) {
	for _, days := range []int{0, 1, DefaultTrashRetentionDays, MaxTrashRetentionDays} {
		if err := ValidateTrash(TrashSettings{Enabled: true, RetentionDays: days}); err != nil {
			t.Errorf("%d days: %v", days, err)
		}
	}
	for _, days := range []int{-1, MaxTrashRetentionDays + 1} {
		err := ValidateTrash(TrashSettings{RetentionDays: days})
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.Invalid || len(e.Fields) != 1 || e.Fields[0].Pointer != "/trash/retentionDays" {
			t.Errorf("%d days: %v, want a 422 at /trash/retentionDays", days, err)
		}
	}
}

// TestR_STOR_022_ADeletionWritesItsOperationWithItsFirstTrashedFile: a new operation is inserted once, with the first file it trashes,
// so a removal that finds nothing leaves no row (Q-STOR-748); a cascade joins an operation that exists; the zero value removes for good.
func TestR_STOR_022_ADeletionWritesItsOperationWithItsFirstTrashedFile(t *testing.T) {
	actor := audit.Actor{Kind: "user", ID: "6f2d0c1a-8b0e-4a77-9d43-1c5e2b7a9f30", Name: "alice"}
	op := newTrashOp(RepoRef{ID: 9}, "app/1.0", "", actor)
	if !op.on() || op.pending == nil || op.pending.ID != op.id || op.pending.RepoID != 9 || op.pending.Path != "app/1.0" || op.pending.Cause != CauseDelete {
		t.Fatalf("new operation = %+v %+v", op, op.pending)
	}
	if op.pending.Actor != actor.ID {
		t.Error("the operation names no actor")
	}
	if other := newTrashOp(RepoRef{ID: 9}, "app/1.0", CauseCleanup, actor); other.id == op.id || other.pending.Cause != CauseCleanup {
		t.Errorf("a second operation = %+v", other.pending)
	}
	joined := joinTrashOp(op.id)
	if !joined.on() || joined.pending != nil {
		t.Errorf("a joined operation = %+v", joined)
	}
	if err := joined.ensure(t.Context(), nil); err != nil {
		t.Errorf("a joined operation inserted a row: %v", err)
	}
	var none *trashOp
	if none.on() || (&trashOp{}).on() {
		t.Error("the zero operation trashes")
	}
}

// TestR_STOR_022_AnOperationNamesTheOneVersionItsFilesBelongTo: Q-STOR-748: the package and version of a deletion are kept only
// while every trashed file is the same package's and names no other version; a file of the package that names none (an image's manifest)
// takes the version its siblings name (Q-API-540), so an image's deletion is named by its tag.
func TestR_STOR_022_AnOperationNamesTheOneVersionItsFilesBelongTo(t *testing.T) {
	s := &Store{units: func(_, p string) DownloadUnit {
		switch p {
		case "app/1.0/app-1.0.jar", "app/1.0/app-1.0.pom":
			return DownloadUnit{Package: "app", Version: "1.0"}
		case "app/2.0/app-2.0.jar":
			return DownloadUnit{Package: "app", Version: "2.0"}
		case "app/_manifests/sha256:ab":
			return DownloadUnit{Package: "app"}
		case "app/_tags/latest":
			return DownloadUnit{Package: "app", Version: "latest"}
		case "app/_tags/1.4":
			return DownloadUnit{Package: "app", Version: "1.4"}
		}
		return DownloadUnit{}
	}}
	for _, c := range []struct {
		paths    []string
		pkg, ver string
	}{
		{[]string{"app/1.0/app-1.0.jar", "app/1.0/app-1.0.pom"}, "app", "1.0"},
		{[]string{"app/1.0/app-1.0.jar", "app/2.0/app-2.0.jar"}, "", ""},
		{[]string{"app/1.0/app-1.0.jar", "readme.txt"}, "", ""},
		{[]string{"app/_manifests/sha256:ab", "app/_tags/latest"}, "app", "latest"},
		{[]string{"app/_manifests/sha256:ab"}, "app", ""},
		{[]string{"app/_manifests/sha256:ab", "app/_tags/latest", "app/_tags/1.4"}, "", ""},
		{[]string{"app/_manifests/sha256:ab", "app/1.0/app-1.0.jar"}, "app", "1.0"},
		{nil, "", ""},
	} {
		if pkg, ver := s.unitOf("maven", c.paths); pkg != c.pkg || ver != c.ver {
			t.Errorf("unitOf(%v) = %q %q, want %q %q", c.paths, pkg, ver, c.pkg, c.ver)
		}
	}
	if pkg, ver := (&Store{}).unitOf("maven", []string{"app/1.0/app-1.0.jar"}); pkg != "" || ver != "" {
		t.Errorf("a store without units named %q %q", pkg, ver)
	}
}
