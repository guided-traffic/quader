package items

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_STOR_019_AFoldersFilesLandBelowTheTargetPathAsUnitsOfTheirOwn: a copy into a generic repository cuts one unit per file and
// explicit folder, each at the target path plus its path below the source path (never nested: the path itself lands at the target
// path), and skips a file Quader generates. Microseconds, no data.
func TestR_STOR_019_AFoldersFilesLandBelowTheTargetPathAsUnitsOfTheirOwn(t *testing.T) {
	rows := []q.ListCopyItemsRow{
		{ID: 1, Path: "tools/widget/2.3", Kind: KindFolder},
		{ID: 2, Path: "tools/widget/2.3/a.bin", Kind: KindFile, Size: 3},
		{ID: 3, Path: "tools/widget/2.3/index.json", Kind: KindFile, Generated: true},
		{ID: 4, Path: "tools/widget/2.3/sub/b.bin", Kind: KindFile, Size: 4, VersionID: 9},
	}
	p := planFiles(PlanSpec{Path: "tools/widget/2.3", TargetPath: "release/2.3"}, rows)
	if p.Items != 3 || len(p.Units) != 3 || len(p.Messages) != 1 || p.Messages[0].Code != errs.CodeGeneratedItem {
		t.Fatalf("plan: %+v", p)
	}
	if got := p.Units[0].Folders; len(got) != 1 || got[0] != "release/2.3" {
		t.Errorf("the folder itself lands at the target path: %v", got)
	}
	if f := p.Units[1].Files[0]; f.Target != "release/2.3/a.bin" || f.ID != 2 {
		t.Errorf("a file below: %+v", f)
	}
	if f := p.Units[2].Files[0]; f.Target != "release/2.3/sub/b.bin" || f.Version != 9 {
		t.Errorf("a file two levels below: %+v", f)
	}
	if got := TargetOf("a", "x", "a"); got != "x" {
		t.Errorf("TargetOf of the path itself: %q", got)
	}
}

// closureHooks answers a closure for every version, or none.
type closureHooks struct {
	NoHooks
	named bool
}

func (h closureHooks) VersionClosure(context.Context, RepoRef, CopyVersionKey) ([]ClosurePath, bool, error) {
	return []ClosurePath{{Source: "a", Target: "b"}}, h.named, nil
}

func (closureHooks) OnItemsCopied(context.Context, meta.Tx, CopiedEvent) error { return nil }

// TestR_STOR_119_OnlyAFormatThatNamesAClosureRenamesAVersion: a version is copied under another name or version only when its format
// names a closure (VersionCopier); otherwise 422 rename_not_supported, before a row is read. Microseconds, no data.
func TestR_STOR_119_OnlyAFormatThatNamesAClosureRenamesAVersion(t *testing.T) {
	s := &Store{hooks: closureHooks{named: false}}
	_, err := s.versionUnit(t.Context(), RepoRef{ID: 1}, CopyVersion{ID: 7, Package: "app", Version: "1.0", TargetPackage: "app", TargetVersion: "2.0"})
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeRenameNotSupported {
		t.Fatalf("a rename without a closure: %v", err)
	}
}
