package items

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// passHooks logs the calls of the lock pass; err refuses the pass.
type passHooks struct {
	NoHooks
	log *[]string
	err error
}

func (h passHooks) LockPackages(_ context.Context, _ meta.Tx, repo RepoRef, paths []string) (func(context.Context) error, error) {
	*h.log = append(*h.log, fmt.Sprintf("lock %d %s", repo.ID, strings.Join(paths, ",")))
	if h.err != nil {
		return nil, h.err
	}
	if repo.Name.Key == "made-none" {
		return nil, nil
	}
	return func(context.Context) error { *h.log = append(*h.log, fmt.Sprintf("settle %d", repo.ID)); return nil }, nil
}

// statementLog is a database that holds nothing and logs the names of the savepoints' statements.
type statementLog struct{ log *[]string }

func (d statementLog) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if name := strings.Fields(sql)[2]; strings.HasSuffix(name, "CopyUnit") {
		*d.log = append(*d.log, strings.TrimSuffix(name, "CopyUnit"))
	}
	return pgconn.CommandTag{}, nil
}

func (statementLog) Query(context.Context, string, ...any) (pgx.Rows, error) { return emptyRows{}, nil }
func (statementLog) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }

type emptyRows struct{ pgx.Rows }

func (emptyRows) Close()     {}
func (emptyRows) Err() error { return nil }
func (emptyRows) Next() bool { return false }

// TestR_STOR_019_AnActsLockPassComesBeforeItsUnitsAndSettlesAfterThem: a copy, a move and a restore hand the format the paths of the whole
// act, per repository and by its id, before the first unit's savepoint, and settle after the last unit's: a copy its target paths, a move
// its source paths too whichever repository has the lower id, a restore the paths of its units in both repositories. It holds for a dry
// run, whose rollback comes after, and for a copy that ends at its first refused unit. No unit finds its row here, so each is refused.
// Microseconds, no data.
func TestR_STOR_019_AnActsLockPassComesBeforeItsUnitsAndSettlesAfterThem(t *testing.T) {
	repo := func(id int64) RepoRef { return RepoRef{ID: id, Name: qname.Repo{Project: "web", Key: "r"}} }
	units := []CopyUnit{
		{Key: "v1", Files: []CopyFile{{ID: 1, Source: "s/a", Target: "t/a"}, {ID: 2, Source: "s/a.sig", Target: "t/a.sig"}}},
		{Key: "v2", Files: []CopyFile{{ID: 3, Source: "s/b", Target: "t/b"}}},
	}
	both := []string{"Savepoint", "Rollback", "Savepoint", "Rollback"}
	copies := func(spec CopySpec) func(*Store, *q.Queries) error {
		return func(s *Store, qs *q.Queries) error {
			return s.inPackageOrder(t.Context(), &hookTx{}, copyPaths(spec), func() error {
				return s.copyUnits(t.Context(), &hookTx{}, qs, spec, &CopyResult{})
			})
		}
	}
	for _, c := range []struct {
		name string
		act  func(*Store, *q.Queries) error
		want []string
	}{
		{"a copy", copies(CopySpec{From: repo(1), To: repo(2), Units: units}), slices.Concat([]string{"lock 2 t/a,t/a.sig,t/b"}, both, []string{"settle 2"})},
		{
			"a dry run", copies(CopySpec{From: repo(1), To: repo(2), Units: units, DryRun: true}),
			slices.Concat([]string{"lock 2 t/a,t/a.sig,t/b"}, both, []string{"settle 2"}),
		},
		{
			"a copy that stops", copies(CopySpec{From: repo(1), To: repo(2), Units: units, StopOnError: true}),
			[]string{"lock 2 t/a,t/a.sig,t/b", "Savepoint", "Rollback", "settle 2"},
		},
		{
			"a move to the higher id", copies(CopySpec{From: repo(1), To: repo(2), Units: units, Move: true}),
			slices.Concat([]string{"lock 1 s/a,s/a.sig,s/b", "lock 2 t/a,t/a.sig,t/b"}, both, []string{"settle 1", "settle 2"}),
		},
		{
			"a move to the lower id", copies(CopySpec{From: repo(2), To: repo(1), Units: units, Move: true}),
			slices.Concat([]string{"lock 1 t/a,t/a.sig,t/b", "lock 2 s/a,s/a.sig,s/b"}, both, []string{"settle 1", "settle 2"}),
		},
		{"a restore of two repositories", func(s *Store, qs *q.Queries) error {
			spec := RestoreSpec{Units: []TrashUnit{
				{Key: "x", Repo: repo(4), Files: []TrashFile{{ID: 7, Path: "b"}}},
				{Key: "y", Repo: repo(3), Files: []TrashFile{{ID: 8, Path: "a"}}},
				{Key: "z", Repo: repo(4), Files: []TrashFile{{ID: 9, Path: "a"}}},
			}}
			return s.inPackageOrder(t.Context(), &hookTx{}, trashPaths(spec.Units), func() error {
				return s.restoreUnits(t.Context(), &hookTx{}, qs, spec, nil, &RestoreResult{}, map[int64]bool{})
			})
		}, slices.Concat([]string{"lock 3 a", "lock 4 b,a"}, both, both[:2], []string{"settle 3", "settle 4"})},
	} {
		var log []string
		if err := c.act(&Store{hooks: passHooks{log: &log}}, q.New(statementLog{&log})); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if !slices.Equal(log, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, log, c.want)
		}
	}
}

// TestR_STOR_019_AnActWithoutALockPassRunsItsUnits: hooks without a PackagesLocker, and a pass that made no row, leave the units as they
// are; a pass that fails runs no unit, and units that fail settle nothing, since their transaction is rolled back. Microseconds, no data.
func TestR_STOR_019_AnActWithoutALockPassRunsItsUnits(t *testing.T) {
	broken := errors.New("broken")
	act := func(key string) actPaths {
		a := actPaths{}
		a.add(RepoRef{ID: 1, Name: qname.Repo{Project: "web", Key: key}}, "a")
		return a
	}
	for _, c := range []struct {
		name, key   string
		lock, units error
		want        []string
	}{
		{"a pass that made no row", "made-none", nil, nil, []string{"lock 1 a", "units"}},
		{"a pass that fails", "r", broken, nil, []string{"lock 1 a"}},
		{"units that fail", "r", nil, broken, []string{"lock 1 a", "units"}},
	} {
		var log []string
		s := &Store{hooks: passHooks{log: &log, err: c.lock}}
		err := s.inPackageOrder(t.Context(), nil, act(c.key), func() error { log = append(log, "units"); return c.units })
		if fails := c.lock != nil || c.units != nil; !slices.Equal(log, c.want) || errors.Is(err, broken) != fails {
			t.Errorf("%s: %q, %v; want %q", c.name, log, err, c.want)
		}
	}
	ran := false
	if err := (&Store{hooks: NoHooks{}}).inPackageOrder(t.Context(), nil, act("r"), func() error { ran = true; return nil }); err != nil || !ran {
		t.Errorf("hooks without a lock pass: %v, the units ran: %v", err, ran)
	}
}

// TestR_AUTHZ_018_ARestoreAsksForThePackagesOwnersBeforeItsUnits: a restore asks once per repository, by its id, after the package rows are
// locked and before the first unit; a unit with a refused file stays whole with the refusal's code and opens no savepoint, the others run,
// and the rows the questions made are settled after the last one. A question that fails runs no unit. Unit tier, microseconds, no data.
func TestR_AUTHZ_018_ARestoreAsksForThePackagesOwnersBeforeItsUnits(t *testing.T) {
	repo := func(id int64) RepoRef { return RepoRef{ID: id, Name: qname.Repo{Project: "web", Key: "r"}} }
	units := []TrashUnit{
		{Key: "x", Repo: repo(4), Files: []TrashFile{{ID: 7, Path: "mine"}}},
		{Key: "y", Repo: repo(3), Files: []TrashFile{{ID: 8, Path: "a"}, {ID: 9, Path: "theirs"}}},
		{Key: "z", Repo: repo(4), Files: []TrashFile{{ID: 10, Path: "a"}}},
	}
	broken := errors.New("broken")
	run := func(fails error) ([]string, RestoreResult, error) {
		var log []string
		s, qs := &Store{hooks: passHooks{log: &log}}, q.New(statementLog{&log})
		spec := RestoreSpec{Units: units, Owners: func(_ context.Context, _ meta.Tx, r RepoRef, paths []string) (CheckedOwners, error) {
			log = append(log, fmt.Sprintf("ask %d %s", r.ID, strings.Join(paths, ",")))
			if r.ID != 3 {
				return CheckedOwners{}, fails
			}
			return CheckedOwners{
				Refused: map[string]*errs.Error{"theirs": errs.E(errs.Forbidden, errs.CodePackageOwnedByOtherOwner, "owned")},
				Settle:  func(context.Context) error { log = append(log, "settle owners 3"); return nil },
			}, nil
		}}
		var res RestoreResult
		act := trashPaths(spec.Units)
		err := s.inPackageOrder(t.Context(), &hookTx{}, act, func() error {
			return askOwners(t.Context(), &hookTx{}, spec.Owners, act, func(refused refusedFiles) error {
				return s.restoreUnits(t.Context(), &hookTx{}, qs, spec, refused, &res, map[int64]bool{})
			})
		})
		return log, res, err
	}
	asked := []string{"lock 3 a,theirs", "lock 4 mine,a", "ask 3 a,theirs", "ask 4 mine,a"}
	log, res, err := run(nil)
	// The two units of repository 4 run into a database that holds nothing and are refused there.
	want := slices.Concat(asked, []string{"Savepoint", "Rollback", "Savepoint", "Rollback", "settle owners 3", "settle 3", "settle 4"})
	if err != nil || !slices.Equal(log, want) {
		t.Errorf("%v\n got %q\nwant %q", err, log, want)
	}
	var owned []string
	for _, m := range res.Messages {
		if m.Code == errs.CodePackageOwnedByOtherOwner {
			owned = append(owned, m.Path+": "+m.Text)
		}
	}
	if want := []string{"theirs: owned", "a: Not restored: theirs of the same unit was skipped."}; !slices.Equal(owned, want) || res.Restored != 0 || res.Skipped != 4 {
		t.Errorf("the restore says %q and %+v, want %q", owned, res, want)
	}
	if log, _, err := run(broken); !errors.Is(err, broken) || !slices.Equal(log, asked) {
		t.Errorf("a question that fails: %v, %q", err, log)
	}
}

// TestR_AUTHZ_018_APermanentRemovalAsksForAllItsFilesFirst: the first transaction of a permanent removal asks for every file of the request,
// so that a refusal leaves all of them, and each later one again for its own, both by the repositories' ids; the first refusal ends the
// questions. A refusal in a later transaction ends the removal, which answers it with the files the earlier ones removed. Unit tier, microseconds, no data.
func TestR_AUTHZ_018_APermanentRemovalAsksForAllItsFilesFirst(t *testing.T) {
	unit := func(repo int64, path string) TrashUnit {
		return TrashUnit{Repo: RepoRef{ID: repo}, Files: []TrashFile{{Path: path}}}
	}
	refusal := errs.E(errs.Forbidden, errs.CodePackageOwnedByOtherOwner, "owned")
	var asked []string
	spec := PurgeSpec{Units: []TrashUnit{unit(4, "a"), unit(4, "b"), unit(3, "c")}, Check: func(_ context.Context, _ meta.Tx, r RepoRef, paths []string) error {
		asked = append(asked, fmt.Sprintf("%d %s", r.ID, strings.Join(paths, ",")))
		if slices.Contains(paths, "theirs") {
			return refusal
		}
		return nil
	}}
	for _, c := range []struct {
		first bool
		want  []string
	}{{true, []string{"3 c", "4 a,b"}}, {false, []string{"4 b"}}} {
		asked = nil
		if err := spec.check(t.Context(), nil, spec.act(spec.Units[1:2], c.first)); err != nil || !slices.Equal(asked, c.want) {
			t.Errorf("first %t: %v, asked %q, want %q", c.first, err, asked, c.want)
		}
	}
	spec.Units, asked = append(spec.Units, unit(3, "theirs")), nil
	if err := spec.check(t.Context(), nil, spec.act(spec.Units[:1], true)); !errors.Is(err, refusal) || len(asked) != 1 {
		t.Errorf("a refused package: %v after %q", err, asked)
	}

	spec.Units, asked = []TrashUnit{unit(4, "a"), unit(4, "b"), unit(3, "c")}, nil
	always := spec.Check
	spec.Check = func(ctx context.Context, tx meta.Tx, r RepoRef, paths []string) error {
		if err := always(ctx, tx, r, paths); err != nil || len(asked) < 3 {
			return err
		}
		return refusal
	}
	n, err := spec.inBatches(1, func(part []TrashUnit, act actPaths) (int, error) { return len(part), spec.check(t.Context(), nil, act) })
	if want := []string{"3 c", "4 a,b", "4 b"}; n != 1 || !errors.Is(err, refusal) || !slices.Equal(asked, want) {
		t.Errorf("owners that change after the first transaction: %d removed, %v after %q, want 1, the refusal and %q", n, err, asked, want)
	}
}
