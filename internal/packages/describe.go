package packages

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Describe writes what was learned of a package's versions after their files were stored (the jobs that describe a cached version, a
// remote's document that came again): it locks the package's row, runs write, and raises the package's revision when write says that it
// changed something. What is rendered from the revision, a Bastion's catalogue above all (bastion.md R-BAS-105), is then rendered again,
// and is not for a run that found everything as it was. raised gets the signal of the raise ([WithRaised]); nil sends none.
//
// The package's row comes before the rows of its versions, as every other writer takes them. A write that touches a file's item locks the
// item before it calls Describe. A name without a package's row is written alike and raises nothing: nobody renders it.
func Describe(ctx context.Context, tx meta.Tx, raised Raised, repoID int64, name string, write func() (changed bool, err error)) error {
	w, err := NewWriter(tx, "", WithRaised(raised))
	if err != nil {
		return err
	}
	rows, err := w.qs.LockPackage(ctx, q.LockPackageParams{RepoID: repoID, Name: name})
	if err != nil {
		return err
	}
	changed, err := write()
	if err != nil || !changed || len(rows) == 0 {
		return err
	}
	ref := Ref{ID: rows[0].ID, RepoID: rows[0].RepoID, Name: rows[0].Name, RevSeq: rows[0].RevSeq}
	w.known(ref)
	_, _, err = w.BumpRevision(ctx, ref)
	return err
}

// Raise raises the revision of the package a version belongs to, after a write that changed what is shown of it; 0, or a version that is
// gone, raises nothing.
func Raise(ctx context.Context, tx meta.Tx, raised Raised, version int64) error {
	w, err := NewWriter(tx, "", WithRaised(raised))
	if err != nil {
		return err
	}
	ref, ok, err := w.LockPackageOf(ctx, version)
	if err != nil || !ok {
		return err
	}
	_, _, err = w.BumpRevision(ctx, ref)
	return err
}
