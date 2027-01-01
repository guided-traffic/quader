package items

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_STOR_019_AFoldersFilesLandBelowTheTargetPathAsUnitsOfTheirOwn: a copy into a generic repository cuts one unit per file and
// explicit folder, each at the target path plus its path below the source path (never nested: the path itself lands at the target
// path), and skips a file Quader generates. Microseconds, no data.
func TestR_STOR_019_AFoldersFilesLandBelowTheTargetPathAsUnitsOfTheirOwn(t *testing.T) {
	rows := []sourceRow{
		{q.ListCopyItemsRow{ID: 1, Path: "tools/widget/2.3", Kind: KindFolder}, false},
		{q.ListCopyItemsRow{ID: 2, Path: "tools/widget/2.3/a.bin", Kind: KindFile, Size: 3}, false},
		{q.ListCopyItemsRow{ID: 3, Path: "tools/widget/2.3/index.json", Kind: KindFile, Generated: true}, false},
		{q.ListCopyItemsRow{ID: 4, Path: "tools/widget/2.3/sub/b.bin", Kind: KindFile, Size: 4, VersionID: 9}, false},
	}
	p, err := planFiles(PlanSpec{Path: "tools/widget/2.3", TargetPath: "release/2.3"}, rows)
	if err != nil || p.Items != 3 || len(p.Units) != 3 || len(p.Messages) != 1 || p.Messages[0].Code != errs.CodeGeneratedItem {
		t.Fatalf("plan: %+v, %v", p, err)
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

// TestR_STOR_019_ThePlanNamesNothingTheCallerMayNotKnow: a row the source keeps from the caller is planned as if it were not there; one
// the caller may not read is named by no message, a file of its own stays a unit that the generic layer counts, and a version of which
// the caller may read no row is cut from its rows without asking its format for a closure (R-STOR-019). Microseconds, no data.
func TestR_STOR_019_ThePlanNamesNothingTheCallerMayNotKnow(t *testing.T) {
	rows := []q.ListCopyItemsRow{
		{ID: 1, Path: "a/kept.bin", Kind: KindFile},
		{ID: 2, Path: "a/unread.bin", Kind: KindFile},
		{ID: 3, Path: "a/unread.json", Kind: KindFile, Generated: true},
		{ID: 4, Path: "a/unread-1.tgz", Kind: KindFile, VersionID: 9, Package: "a", Version: "1"},
		{ID: 5, Path: "a/unread-1.sig", Kind: KindFile, VersionID: 9, Package: "a", Version: "1"},
		{ID: 6, Path: "a/kept-2.tgz", Kind: KindFile, VersionID: 10, Package: "a", Version: "2"},
	}
	spec := PlanSpec{Path: "a", TargetPath: "b", See: func(_ context.Context, rows []Child) ([]Sight, error) {
		out := make([]Sight, len(rows))
		for i, r := range rows {
			if out[i] = SightUnread; strings.HasPrefix(r.Abs, "a/kept") {
				out[i] = SightKept
			}
		}
		return out, nil
	}}
	seen, err := sighted(t.Context(), spec, rows)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := planFiles(spec, seen); err != nil || len(p.Messages) != 0 || len(p.Units) != 3 || p.Units[0].Key != "a/unread.bin" {
		t.Errorf("a plan of files: %+v, %v", p, err)
	}
	s := &Store{hooks: closureHooks{named: true, closure: []ClosurePath{{Source: "a/unread-1.tgz", Refusal: errs.E(errs.Conflict, errs.CodeConflict, "x")}}}}
	p, err := s.planVersions(t.Context(), spec, seen)
	if err != nil || len(p.Messages) != 0 || len(p.Refused) != 0 || len(p.Units) != 1 || !p.Units[0].Unread || len(p.Units[0].Files) != 2 {
		t.Errorf("a plan of versions: %+v, %v", p, err)
	}
}

// TestR_STOR_019_ACopyRunsItsVersionsByPackageName: the units of a plan stand by the name of their package, and the versions of a name, or of
// a format without names, in the order of their first files. Microseconds, no data.
func TestR_STOR_019_ACopyRunsItsVersionsByPackageName(t *testing.T) {
	order := func(names ...string) (got []int64) {
		var rows []sourceRow
		for i, n := range names {
			rows = append(rows, sourceRow{q.ListCopyItemsRow{ID: int64(i), Path: "p/" + strconv.Itoa(i), Kind: KindFile, VersionID: int64(i + 1), Package: n}, true})
		}
		p, err := (&Store{}).planVersions(t.Context(), PlanSpec{Path: "p"}, rows)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range p.Units {
			got = append(got, u.Version.ID)
		}
		return got
	}
	if got := order("b", "a", "B", "b", "a"); !slices.Equal(got, []int64{3, 2, 5, 1, 4}) {
		t.Errorf("the versions run in the order %v", got)
	}
	if got := order("", "", ""); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("the versions without a name run in the order %v", got)
	}
}

// TestR_STOR_019_AnItemACopiedVersionTakesIsNotReportedAsNotInAVersion: a folder's copy by version reports not_in_a_version only for an
// item no planned unit takes; an item of no version that a version's closure names (a PyPI wheel's core metadata) is copied with it and
// not reported. Microseconds, no data.
func TestR_STOR_019_AnItemACopiedVersionTakesIsNotReportedAsNotInAVersion(t *testing.T) {
	const wheel = "packages/six/six-1.17.0-py3-none-any.whl"
	msgs := []CopyMessage{
		{Level: "info", Path: wheel + ".metadata", Code: CopyNotInAVersion},
		{Level: "info", Path: "packages/six/notes.txt", Code: CopyNotInAVersion},
		{Level: "info", Path: "packages/six/index.json", Code: errs.CodeGeneratedItem},
	}
	units := []CopyUnit{{Key: "v7", Files: []CopyFile{{Source: wheel}, {Source: wheel + ".metadata"}}}}
	got := takenDropped(msgs, units)
	if len(got) != 2 || got[0].Path != "packages/six/notes.txt" || got[1].Code != errs.CodeGeneratedItem {
		t.Fatalf("the messages: %+v", got)
	}
}

// TestR_STOR_019_ACopyWhoseTargetIsTooLongIsRefusedWhole: one source whose target would be longer than a path may be refuses the plan
// with 400 invalid_path: a file or an explicit folder by its name, a version by its own name, since whether the caller may read a file
// of its closure is not decided yet. A target of exactly the bound is planned, a source the caller may not read is not named. Units
// that reach the transaction all the same are refused there. Microseconds, a few KB.
func TestR_STOR_019_ACopyWhoseTargetIsTooLongIsRefusedWhole(t *testing.T) {
	const from, file = "tools", "tools/sub/widget.bin"
	rest := len(file) - len(from)
	to := func(n int) string { return strings.Repeat("a/", n/2)[:n-1] + "b" }
	refused := func(what string, err error, names, length string) {
		t.Helper()
		e, ok := errs.As(err)
		if !ok || e.Status() != 400 || e.Code != errs.CodeInvalidPath || !strings.Contains(e.Detail, names) || !strings.HasSuffix(e.Detail, "it has "+length) ||
			e.Extensions[repository.PathRuleMember] != string(repository.PathTooLong) {
			t.Errorf("%s: %v", what, err)
		}
	}
	plan := func(target string, rows ...sourceRow) (CopyPlan, error) {
		return planFiles(PlanSpec{Path: from, TargetPath: target}, rows)
	}
	short := sourceRow{q.ListCopyItemsRow{ID: 1, Path: "tools/a", Kind: KindFile}, false}
	long := sourceRow{q.ListCopyItemsRow{ID: 2, Path: file, Kind: KindFile}, false}

	exact := to(repository.MaxPathBytes - rest)
	p, err := plan(exact, short, long)
	if err != nil || len(p.Units) != 2 || len(p.Units[1].Files[0].Target) != repository.MaxPathBytes {
		t.Fatalf("a target of the bound: %d units, %v", len(p.Units), err)
	}
	over := to(repository.MaxPathBytes - rest + 1)
	_, err = plan(over, short, long)
	refused("a file", err, file, "2049")
	folder := long
	folder.Kind = KindFolder
	_, err = plan(over, short, folder)
	refused("an explicit folder", err, file, "2049")
	long.unread = true
	if p, err := plan(over, short, long); err != nil || len(p.Units) != 2 {
		t.Errorf("a source the caller may not read: %+v, %v", p, err)
	}

	target := to(repository.MaxPathBytes + 1)
	unit := CopyUnit{Files: []CopyFile{{Source: "app/1.0/app.bin", Target: target}}}
	refused("a version's closure", checkVersionTargets(CopyVersion{Package: "app", Version: "1.0"}, unit.Files), "version 1.0 of app", "2049")
	for what, u := range map[string]CopyUnit{"a file": unit, "a folder": {Key: "app", Folders: []string{target}}} {
		var r *unitRefusal
		if err := checkUnitTargets(u); !errors.As(err, &r) || r.code != errs.CodeInvalidPath {
			t.Errorf("a unit of the transaction, %s: %v", what, err)
		}
	}
}

// closureHooks answers a closure for every version, or none.
type closureHooks struct {
	NoHooks
	named   bool
	closure []ClosurePath
}

func (h closureHooks) VersionClosure(context.Context, RepoRef, CopyVersionKey) ([]ClosurePath, bool, error) {
	if h.closure != nil {
		return h.closure, h.named, nil
	}
	return []ClosurePath{{Source: "a", Target: "b"}}, h.named, nil
}

func (closureHooks) OnItemsCopied(context.Context, meta.Tx, CopiedEvent) error { return nil }

func (closureHooks) KeptByMove(context.Context, meta.Tx, RepoRef, []string) ([]string, error) {
	return nil, nil
}

// TestR_STOR_119_OnlyAFormatThatNamesAClosureRenamesAVersion: a version is copied under another name or version only when its format
// names a closure (VersionCopier); otherwise 422 rename_not_supported, before a row is read. Microseconds, no data.
func TestR_STOR_119_OnlyAFormatThatNamesAClosureRenamesAVersion(t *testing.T) {
	s := &Store{hooks: closureHooks{named: false}}
	_, _, err := s.versionUnit(t.Context(), RepoRef{ID: 1}, CopyVersion{ID: 7, Package: "app", Version: "1.0", TargetPackage: "app", TargetVersion: "2.0"}, false)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeRenameNotSupported {
		t.Fatalf("a rename without a closure: %v", err)
	}
	// A version the source keeps no row of is found only by a format's closure (an OCI remote's tag): without one it is a 404.
	_, _, err = s.versionUnit(t.Context(), RepoRef{ID: 1}, CopyVersion{Package: "app", Version: "1.0", TargetPackage: "app", TargetVersion: "1.0"}, false)
	if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound {
		t.Fatalf("a version without a row and without a closure: %v", err)
	}
}

// TestR_OCI_059_AClosureItemTheSourceCannotGiveRefusesTheVersionPerItem: a format's refusal of a closure item (a remote's layer it has
// not cached, oci_not_cached) comes back as the plan's messages, before a row is read: the refused item with its code and text, every
// other item once as not copied with the same code, a source the closure names twice once. The failed request behind a refusal stands on
// the refused item's message alone and on the version's result (R-STOR-019). Microseconds, no data.
func TestR_OCI_059_AClosureItemTheSourceCannotGiveRefusesTheVersionPerItem(t *testing.T) {
	notCached := errs.E(errs.Conflict, errs.CodeOCINotCached, "not cached")
	offline := &CopyFetchFailure{Code: errs.CodeNotCachedOffline}
	s := &Store{hooks: closureHooks{named: true, closure: []ClosurePath{
		{Source: "app/_manifests/sha256:m", Target: "app/_tags/1.0"},
		{Source: "app/_manifests/sha256:m", Target: "app/_manifests/sha256:m"},
		{Source: "app/_blobs/sha256:l", Target: "app/_blobs/sha256:l", Refusal: notCached, Fetch: offline},
	}}}
	u, msgs, err := s.versionUnit(t.Context(), RepoRef{ID: 1, Class: "remote"}, CopyVersion{Package: "app", Version: "1.0", TargetPackage: "app", TargetVersion: "1.0"}, false)
	if err != nil || len(u.Files) != 0 {
		t.Fatalf("a refused closure: unit %+v, err %v", u, err)
	}
	want := []CopyMessage{
		{Level: "error", Path: "app/_blobs/sha256:l", Code: errs.CodeOCINotCached, Text: "not cached", Fetch: offline},
		{Level: "error", Path: "app/_manifests/sha256:m", Code: errs.CodeOCINotCached, Text: "Not copied: app/_blobs/sha256:l of the same version was refused."},
	}
	if !slices.Equal(msgs, want) {
		t.Fatalf("messages %+v, want %+v", msgs, want)
	}
	if r := ClosureRefused(&CopyVersion{Package: "app", Version: "1.0"}, msgs); r.Fetch != offline || r.Code != errs.CodeOCINotCached {
		t.Errorf("the version's result: %+v", r)
	}
}

// hookTx is a transaction with hooks and values and no database, as internal/meta/postgres's carries them.
type hookTx struct{ meta.TxState }

// fakeSavepoint logs the statements of a unit's savepoint.
type fakeSavepoint struct{ log []string }

func (f *fakeSavepoint) Begin(context.Context) error {
	f.log = append(f.log, "savepoint")
	return nil
}

func (f *fakeSavepoint) Rollback(context.Context) error {
	f.log = append(f.log, "rollback")
	return nil
}

func (f *fakeSavepoint) Release(context.Context) error {
	f.log = append(f.log, "release")
	return nil
}

// TestR_STOR_019_ARefusedUnitSendsNothingAtTheCommit: the hooks a refused unit registered (an auto claim's pre-commit write, an audit
// record's signal) are dropped with its savepoint and the values it set are put back, while those of a unit that was released run at
// the commit. Microseconds, no data.
func TestR_STOR_019_ARefusedUnitSendsNothingAtTheCommit(t *testing.T) {
	type key string
	tx := &hookTx{}
	var ran []string
	register := func(name string) {
		tx.Before(func(context.Context, meta.Tx) error { ran = append(ran, name+" before"); return nil })
		tx.After(func() { ran = append(ran, name+" after") })
		tx.SetValue(key("pending"), name)
	}
	sp := &fakeSavepoint{}
	refusal, err := inUnit(t.Context(), tx, sp, func() error { register("kept"); return nil })
	if err != nil || refusal != nil {
		t.Fatalf("a unit that passes: %v %v", refusal, err)
	}
	refusal, err = inUnit(t.Context(), tx, sp, func() error {
		register("refused")
		tx.OnRollback(func() { ran = append(ran, "refused released") })
		return &unitRefusal{path: "a", code: errs.CodeConflict}
	})
	if err != nil || refusal == nil || refusal.code != errs.CodeConflict {
		t.Fatalf("a refused unit: %v %v", refusal, err)
	}
	if got := tx.Value(key("pending")); got != "kept" {
		t.Errorf("the refused unit's value stayed: %v", got)
	}
	if err := tx.RunBefore(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	tx.RunAfter()
	want := []string{"refused released", "kept before", "kept after"}
	if len(ran) != len(want) || ran[0] != want[0] || ran[1] != want[1] || ran[2] != want[2] {
		t.Errorf("hooks run: %v, want %v", ran, want)
	}
	if got := sp.log; len(got) != 4 || got[1] != "release" || got[3] != "rollback" {
		t.Errorf("savepoint statements: %v", got)
	}
	// Any other error is no refusal: it ends the copy, and the transaction with it.
	if _, err := inUnit(t.Context(), tx, sp, func() error { return errs.E(errs.Internal, errs.CodeInternal, "x") }); err == nil {
		t.Error("an internal error was taken for a refusal")
	}
}

// moveHooks keeps nothing in a move's source and answers the source's removal with lock.
type moveHooks struct {
	closureHooks
	asked *[]string
	lock  error
}

func (h moveHooks) KeptByMove(_ context.Context, _ meta.Tx, _ RepoRef, paths []string) ([]string, error) {
	*h.asked = append(*h.asked, paths...)
	return nil, nil
}

func (h moveHooks) LockRemoval(context.Context, meta.Tx, RepoRef, []string) error { return h.lock }

// TestR_STOR_019_AMovesSourceRemovalThatConflictsRefusesThatUnitOnly: a moved version whose source format keeps none of its sources
// (MoveKeeper) and whose removal there still answers a conflict (a concurrent write named a source after the format looked) is that
// unit's refusal: its savepoint is rolled back and every item of the unit is reported with the conflict's code, while the request goes
// on; any other error of the removal ends the request (Q-STOR-778). Microseconds, no data.
func TestR_STOR_019_AMovesSourceRemovalThatConflictsRefusesThatUnitOnly(t *testing.T) {
	const manifest, tag = "app/_manifests/sha256:m", "app/_tags/1.0"
	u := CopyUnit{
		Key: "v7", Version: &CopyVersion{ID: 7, Package: "app", Version: "1.0", TargetPackage: "app", TargetVersion: "1.0"},
		Files: []CopyFile{{ID: 1, Source: manifest, Target: manifest}, {ID: 2, Source: tag, Target: tag}},
	}
	sources := map[string]copySource{manifest: {ID: 1, Path: manifest, Size: 3}, tag: {ID: 2, Path: tag, Size: 3}}
	spec := CopySpec{From: RepoRef{ID: 1, Format: "oci"}, To: RepoRef{ID: 2, Format: "oci"}, Move: true}
	move := func(lock error) (*unitRefusal, []string, *fakeSavepoint, error) {
		var asked []string
		s := &Store{hooks: moveHooks{asked: &asked, lock: lock}}
		sp := &fakeSavepoint{}
		refusal, err := inUnit(t.Context(), &hookTx{}, sp, func() error {
			_, _, err := s.moveSources(t.Context(), nil, nil, spec, u, sources)
			return err
		})
		return refusal, asked, sp, err
	}

	refusal, asked, sp, err := move(errs.E(errs.Conflict, errs.CodeConflict, "a concurrent write names it"))
	if err != nil || refusal == nil {
		t.Fatalf("a removal that answers a conflict: refusal %v, err %v", refusal, err)
	}
	if !slices.Equal(asked, []string{manifest, tag}) {
		t.Errorf("the source format was asked to keep %v, want both sources", asked)
	}
	want := []CopyMessage{
		{Level: "error", Path: manifest, Code: errs.CodeConflict, Text: "a concurrent write names it"},
		{Level: "error", Path: tag, Code: errs.CodeConflict, Text: "Not copied: " + manifest + " of the same version was refused."},
	}
	if got := refusedUnit(u, refusal); !slices.Equal(got, want) {
		t.Errorf("the unit's report %+v, want %+v", got, want)
	}
	if !slices.Equal(sp.log, []string{"savepoint", "rollback"}) {
		t.Errorf("the unit's savepoint: %v, want it rolled back", sp.log)
	}

	if refusal, _, _, err := move(errs.E(errs.Internal, errs.CodeInternal, "broken")); err == nil || refusal != nil {
		t.Errorf("a removal that fails otherwise: refusal %v, err %v; want the request's error", refusal, err)
	}
}
