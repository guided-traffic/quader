package items

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// copyDB is a database that answers the statements of a copy: each source is there with the one byte of its ID, every folder asked about
// exists, and taken is a target path that holds another file. log are the statements' names in their order.
type copyDB struct {
	taken string
	log   []string
}

func (d *copyDB) name(sql string) string {
	name := strings.Fields(sql)[2]
	d.log = append(d.log, name)
	return name
}

func (d *copyDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	d.name(sql)
	return pgconn.CommandTag{}, nil
}

func (*copyDB) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

func (d *copyDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows := &scriptedRows{}
	switch d.name(sql) {
	case "ShareCopySources", "LockMoveSources":
		for _, arg := range args {
			ids, _ := arg.([]int64)
			for _, id := range ids {
				rows.of = append(rows.of, []any{id, fmt.Sprintf("s/%d", id), []byte{byte(id)}, int64(1), int64(0), id == 3, false})
			}
		}
	case "ListItemKinds", "LockFoldersShared":
		for _, arg := range args {
			paths, _ := arg.([]string)
			for _, p := range paths {
				if d.log[len(d.log)-1] == "ListItemKinds" {
					rows.of = append(rows.of, []any{p, KindFolder})
				} else {
					rows.of = append(rows.of, []any{int64(9), p})
				}
			}
		}
	case "InsertCopiedFile":
		if !slices.Contains(args, any(d.taken)) {
			rows.of = append(rows.of, []any{int64(100 + len(d.log))})
		}
	case "LockLiveItem":
		rows.of = append(rows.of, []any{int64(50), KindFile, []byte("other"), nil, false, false})
	}
	return rows, nil
}

// scriptedRows are the rows a fake answers; nil leaves a column at its zero value.
type scriptedRows struct {
	pgx.Rows
	of [][]any
	at int
}

func (*scriptedRows) Close()       {}
func (*scriptedRows) Err() error   { return nil }
func (r *scriptedRows) Next() bool { r.at++; return r.at <= len(r.of) }

func (r *scriptedRows) Scan(dest ...any) error {
	for i, v := range r.of[r.at-1] {
		if v != nil {
			reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(v))
		}
	}
	return nil
}

// batchRecorder keeps the events of each call, by their type and path.
type batchRecorder struct {
	audit.Nop
	calls [][]string
}

func (r *batchRecorder) RecordAllTx(_ context.Context, _ meta.Tx, evs []audit.Event) error {
	var of []string
	for _, ev := range evs {
		of = append(of, ev.Type+" "+ev.Path)
	}
	r.calls = append(r.calls, of)
	return nil
}

// TestR_STOR_019_ACopyAsksOnceWhatItsFilesShare: a copy of files into one folder holds the sources of all units before the first savepoint,
// asks about the target's folders with the first file below them and again after the refusal of the unit that held them, reads a target
// only where its path is taken, copies properties only of a source that has some, and records the events of the released units in one call,
// in their order; a dry run records none. A move and a copy within one repository read each unit's sources in its savepoint. Unit tier, a
// scripted database, microseconds.
func TestR_STOR_019_ACopyAsksOnceWhatItsFilesShare(t *testing.T) {
	repo := func(id int64) RepoRef {
		return RepoRef{ID: id, Name: qname.Repo{Project: "web", Key: fmt.Sprint("r", id)}}
	}
	unit := func(id int64, pkg string) CopyUnit {
		u := CopyUnit{Key: fmt.Sprint(id), Files: []CopyFile{{ID: id, Source: fmt.Sprintf("s/%d", id), Target: fmt.Sprintf("t/%d", id), SHA256: []byte{byte(id)}}}}
		if pkg != "" {
			u.Shadow = ShadowNote{Package: pkg, Shadowed: []ShadowPair{{Virtual: "v", Remote: "r"}}}
		}
		return u
	}
	units := []CopyUnit{unit(1, "left"), unit(2, ""), unit(3, "left")}
	folders := []string{"InsertImplicitFolders", "ListItemKinds", "LockFoldersShared"}
	run := func(spec CopySpec, taken string) ([]string, [][]string, CopyResult) {
		t.Helper()
		db, rec := &copyDB{taken: taken}, &batchRecorder{}
		var res CopyResult
		if err := (&Store{rec: rec, hooks: NoHooks{}}).copyUnits(t.Context(), &hookTx{}, q.New(db), spec, &res); err != nil {
			t.Fatal(err)
		}
		return db.log, rec.calls, res
	}
	spec := CopySpec{From: repo(1), To: repo(2), Units: units, CopyProperties: true}
	log, events, res := run(spec, "t/1")
	want := slices.Concat(
		[]string{"ShareCopySources", "SavepointCopyUnit"}, folders, []string{"InsertCopiedFile", "LockLiveItem", "RollbackCopyUnit"},
		[]string{"SavepointCopyUnit"}, folders, []string{"InsertCopiedFile", "ReleaseCopyUnit"},
		[]string{"SavepointCopyUnit", "InsertCopiedFile", "CopyItemProperties", "ReleaseCopyUnit"},
	)
	if !slices.Equal(log, want) {
		t.Errorf("the statements\n%v, want\n%v", log, want)
	}
	if res.Files != 2 || len(res.Messages) != 1 || res.Messages[0].Code != CopyExists {
		t.Errorf("the result %+v, want two files and one path that is taken", res)
	}
	shadowed, copied := audit.EventRepositoryRemotePackageShadowed+" left", audit.EventArtifactCopied+" s/"
	if len(events) != 1 || !slices.Equal(events[0], []string{copied + "2", shadowed, copied + "3"}) {
		t.Errorf("the events %v, want those of the units that ran, in one call", events)
	}
	if _, events, _ := run(spec, "none"); len(events) != 1 || !slices.Equal(events[0], []string{shadowed, copied + "1", copied + "2", copied + "3"}) {
		t.Errorf("the events %v, want the package's once", events)
	}
	spec.DryRun = true
	if _, events, res := run(spec, "none"); len(events) != 0 || res.Files != 3 {
		t.Errorf("a dry run recorded %v and reports %d files, want none and 3", events, res.Files)
	}
	within := CopySpec{From: repo(1), To: repo(1), Units: units}
	if log, _, _ := run(within, "none"); len(log) < 2 || !slices.Equal(log[:2], []string{"SavepointCopyUnit", "ShareCopySources"}) {
		t.Errorf("a copy within a repository runs %v, want each unit's sources read in its savepoint", log)
	}
	from, err := shareSources(t.Context(), q.New(&copyDB{}), CopySpec{From: repo(1), To: repo(2), Units: units, Move: true})
	if err != nil || from != nil {
		t.Errorf("a move shares the sources %v, %v; want each unit to read its own", from, err)
	}
}

// TestR_STOR_019_ACopyForgetsAFolderItNoLongerHolds: the folders a copy's transaction holds are taken out again when the unit that held
// them is refused, or when the transaction removes one, and a refusal after a removal brings back what the unit found. Unit tier,
// microseconds, no data.
func TestR_STOR_019_ACopyForgetsAFolderItNoLongerHolds(t *testing.T) {
	tx, refused := &hookTx{}, &unitRefusal{path: "x", code: CopyExists}
	unit := func(out error, fn func()) {
		t.Helper()
		if _, err := inUnit(t.Context(), tx, &fakeSavepoint{}, func() error { fn(); return out }); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(path string, want bool) {
		t.Helper()
		if got := sharedFoldersOf(tx, 1).holds(path); got != want {
			t.Errorf("the folders of %s are held: %v, want %v", path, got, want)
		}
	}
	unit(refused, func() { sharedFoldersOf(tx, 1).hold("a/b/f") })
	holds("a/f", false)
	unit(nil, func() { sharedFoldersOf(tx, 1).hold("a/b/f") })
	holds("a/b/g", true)
	unit(refused, func() { sharedFoldersOf(tx, 1).hold("a/c/f") })
	holds("a/c/f", false)
	unit(refused, func() {
		dropShared(tx, 1, "a/b")
		holds("a/b/f", false)
		sharedFoldersOf(tx, 1).hold("a/d/f")
	})
	holds("a/b/f", true)
	holds("a/d/f", false)
	unit(nil, func() { dropShared(tx, 1, "a/b") })
	holds("a/b/f", false)
	holds("a/f", true)
	if sharedFoldersOf(tx, 2).holds("a/f") {
		t.Error("the folders of one repository stand for another's")
	}
}
