package items

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// removalHooks logs the format's own locks of a removal.
type removalHooks struct {
	NoHooks
	log *[]string
}

func (h removalHooks) LockRemoval(context.Context, meta.Tx, RepoRef, []string) error {
	*h.log = append(*h.log, "LockRemoval")
	return nil
}

// removalLog is a database whose removed files belong to versions; it logs the names of the statements a removal runs, and the versions
// whose packages it locks.
type removalLog struct {
	log      *[]string
	versions []int64
	locked   *[]int64
}

func (d removalLog) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	*d.log = append(*d.log, strings.Fields(sql)[2])
	return pgconn.CommandTag{}, nil
}

func (d removalLog) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	name := strings.Fields(sql)[2]
	*d.log = append(*d.log, name)
	switch name {
	case "LockRemovedItems":
		return &numberRows{numbers: d.versions}, nil
	case "LockPackagesOfVersions":
		*d.locked = args[0].([]int64)
	}
	return emptyRows{}, nil
}

func (removalLog) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

// numberRows are rows of one number each.
type numberRows struct {
	pgx.Rows
	numbers []int64
	at      int
}

func (*numberRows) Close()     {}
func (*numberRows) Err() error { return nil }
func (r *numberRows) Next() bool {
	r.at++
	return r.at <= len(r.numbers)
}

func (r *numberRows) Scan(dest ...any) error {
	*dest[0].(*int64) = r.numbers[r.at-1]
	return nil
}

// TestR_STOR_018_APermanentRemovalHoldsThePackageBeforeItsFilesGo: a removal for good holds the files, then the packages of their versions,
// and only then deletes the files, whatever the format and the class: a publish and a fill hold their file and then the package before they
// write the version, and the delete of a version's lead file writes the version too. The format's own locks come first, and a removal from the
// trash can holds the live files at its paths before the packages. Files of no version lock no package, and a move to the trash can, which
// writes no version, takes the format's locks alone. Microseconds, no data.
func TestR_STOR_018_APermanentRemovalHoldsThePackageBeforeItsFilesGo(t *testing.T) {
	remove := func(class string, w who) func(*Store, *q.Queries) error {
		return func(s *Store, qs *q.Queries) error {
			rows := []subtreeRow{{ID: 1, Path: "a", Kind: KindFile}, {ID: 2, Path: "b", Kind: KindFile}}
			return s.removeRows(t.Context(), &hookTx{}, qs, w, RepoRef{ID: 1, Class: class}, rows, nil)
		}
	}
	purge := func(s *Store, qs *q.Queries) error {
		_, err := s.purgeRows(t.Context(), &hookTx{}, qs, RepoRef{ID: 1, Class: "local"}, "op", []trashedRow{{ID: 1, Path: "a", Kind: KindFile}}, nil)
		return err
	}
	deleted := []string{"LockRemoval", "LockRemovedItems", "LockPackagesOfVersions", "DeleteItemsByID"}
	for _, c := range []struct {
		name     string
		act      func(*Store, *q.Queries) error
		versions []int64 // of the files as their rows say
		want     []string
		locked   []int64
	}{
		{"from a remote's cache", remove("remote", who{}), []int64{7, 0, 7, 8}, deleted, []int64{7, 8}},
		{"from a local repository", remove("local", who{}), []int64{8, 7}, deleted, []int64{7, 8}},
		{"files of no version", remove("remote", who{}), []int64{0}, []string{"LockRemoval", "LockRemovedItems", "DeleteItemsByID"}, nil},
		{"to the trash can", remove("local", who{trash: joinTrashOp("op")}), []int64{7}, []string{"LockRemoval", "TrashItemsByID"}, nil},
		{
			"from the trash can", purge,
			[]int64{7},
			[]string{"LockRemoval", "LockLivePaths", "LockRemovedItems", "LockPackagesOfVersions", "PurgeTrashedItems"},
			[]int64{7},
		},
	} {
		var log []string
		var locked []int64
		s := &Store{hooks: removalHooks{log: &log}}
		if err := c.act(s, q.New(removalLog{log: &log, versions: c.versions, locked: &locked})); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if !slices.Equal(log, c.want) || !slices.Equal(locked, c.locked) {
			t.Errorf("%s: %q over the versions %v, want %q over %v", c.name, log, locked, c.want, c.locked)
		}
	}
}

// TestR_STOR_023_ARestoreHoldsThePackageBeforeItWritesTheVersion: a restore takes the package rows of its versions before it makes the
// versions live again, the order of a removal for good. Microseconds, no data.
func TestR_STOR_023_ARestoreHoldsThePackageBeforeItWritesTheVersion(t *testing.T) {
	var log []string
	var locked []int64
	if err := (&Store{}).untrashVersions(t.Context(), q.New(removalLog{log: &log, locked: &locked}), []int64{8, 7}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"LockPackagesOfVersions", "UntrashVersions"}; !slices.Equal(log, want) || !slices.Equal(locked, []int64{8, 7}) {
		t.Errorf("%q over the versions %v, want %q over [8 7]", log, locked, want)
	}
}
